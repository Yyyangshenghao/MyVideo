package app

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"myvideo/internal/vod"
)

// The comments, after MyDouyin's: a flat list with no cards, no blocks and
// no dividers. Each comment is an avatar with its name beside it at the
// top, the words under the name, then one faint line of when and where,
// reply and likes at its end. Replies run on under it, indented to its
// words, with a smaller avatar; 展开 N 条回复 is a quiet link under them.
//
// Four steps of ink keep what matters first: the words in text, the names
// muted, time and counts faint, the tags fainter still.

// The one scale of the comments.
const (
	cmAvatar      = 36
	cmReplyAvatar = 24
	cmText        = 15
	cmReplyText   = 14
	cmSmall       = 12   // when and where from, like counts
	cmLink        = 12.5 // 展开 N 条回复, 展开更多
	cmLineHeight  = 1.55
	cmPadX        = 16
	cmGap         = 12
	cmReplyIndent = cmPadX + cmAvatar + cmGap
)

// colFaint is the ink under the muted one: time, place, counts.
var colFaint = ui.RGBA(255, 255, 255, 0.4)

var (
	iconReply        = svgIcon(`<path d="M12 4.5c4.4 0 8 3 8 6.8s-3.6 6.7-8 6.7c-.9 0-1.8-.1-2.6-.4L5 19.5l1-3.3C4.7 15 4 13.2 4 11.3c0-3.8 3.6-6.8 8-6.8z"/>`)
	iconHeart        = svgIcon(`<path d="M12 19.5l-1.2-1.1C6.4 14.4 3.5 11.8 3.5 8.6 3.5 6 5.5 4 8 4c1.5 0 2.9.7 4 1.8C13.1 4.7 14.5 4 16 4c2.5 0 4.5 2 4.5 4.6 0 3.2-2.9 5.8-7.3 9.8z"/>`)
	iconCollapse     = svgIcon(`<path d="M7 14l5-5 5 5"/>`)
	iconEmptyComment = svgIcon(`<path d="M12 4c4.7 0 8.5 3.1 8.5 7s-3.8 7-8.5 7c-1 0-2-.1-2.9-.4L5 19.5l1-3.4C4.5 14.8 3.5 13 3.5 11c0-3.9 3.8-7 8.5-7z"/>`)
)

// replyThread is a comment's replies read in full, opened under it.
type replyThread struct {
	items   []vod.Comment
	next    string
	started bool
	loading bool
	open    bool
	err     error
}

func (vw *videoWindow) commentsView(c *ui.Context) {
	cl := &vw.comments
	if tg := vw.target(); tg != cl.target {
		*cl = commentList{newest: cl.newest, gen: cl.gen + 1, target: tg}
	}
	// The tab says how many: the head has the word the platform suggests
	// searching (Douyin's 大家都在搜), and the order.
	vw.loadCommentSearch()
	ui.Row(c).Shrink(0).Padding(2, cmPadX-6, 0, 8).Gap(8).AlignItems(ui.Center).Children(func() {
		if cl.searchWord != "" {
			vw.searchPromptBar(c, cl.searchHint, cl.searchWord)
		} else {
			ui.Spacer(c)
		}
		order := 0
		if cl.newest {
			order = 1
		}
		if sortSwitch(c, "corder", &order, "最热", "最新") {
			cl.newest = order == 1
			cl.gen++
			cl.items, cl.next, cl.started, cl.loading, cl.err, cl.threads = nil, "", false, false, nil, nil
			cl.pos = ui.ScrollState{}
		}
	})
	if cl.started && cl.err == nil && cl.next != "" && cl.pos.MaxY-cl.pos.Y < 480 {
		vw.loadComments() // read on as the list nears its end
	}
	switch {
	case !cl.started && cl.err == nil:
		vw.loadComments()
		commentSkeleton(c)
	case cl.err != nil && len(cl.items) == 0:
		emptyState(c, "c-err", iconEmptyError, humanErr(cl.err), func() { vw.commentRetry(c, cl) })
	case len(cl.items) == 0:
		emptyState(c, "c-empty", iconEmptyComment, "还没有评论")
	default:
		ui.Scroll(c.Key("comments")).TrackScroll(&cl.pos).Grow(1).Children(func() {
			for _, cm := range cl.items {
				vw.commentView(c, cm)
			}
			ui.Row(c.Key("c-foot")).Padding(12, cmPadX, 20).Center().Children(func() {
				switch {
				case cl.err != nil:
					vw.commentRetry(c, cl)
				case cl.loading || cl.next != "":
					ui.Text(c, "载入中…").FontSize(cmSmall).TextColor(colFaint)
				case cl.limited:
					ui.Text(c, "未登录只能看到部分评论").FontSize(cmSmall).TextColor(colFaint)
				default:
					ui.Text(c, "没有更多了").FontSize(cmSmall).TextColor(colFaint)
				}
			})
		})
	}
	vw.composer(c)
}

// loadCommentSearch asks, once a video, for the word to suggest searching
// atop its comments, where the platform has one.
func (vw *videoWindow) loadCommentSearch() {
	cl := &vw.comments
	in, ok := capability[vod.CommentSearcher](vw)
	if !ok || cl.searchAsked {
		return
	}
	cl.searchAsked = true
	target, ctx := cl.target, vw.context()
	go func() {
		hint, word, err := in.CommentSearch(ctx, target)
		vw.win.Update(func() {
			if err == nil && cl.target == target {
				cl.searchHint, cl.searchWord = strings.TrimRight(strings.TrimSpace(hint), "：: "), strings.TrimSpace(word)
			}
		})
	}()
}

// searchPromptBar is the word suggested searching atop the comments, after
// MyDouyin's: 🔍 大家都在搜：word, the word in the link ink; a click
// searches it in the browser.
func (vw *videoWindow) searchPromptBar(c *ui.Context, hint, word string) {
	if hint == "" {
		hint = "大家都在搜"
	}
	b := ui.ButtonBase(c.Key("search-prompt")).Row().Grow(1).Shrink(1).MinWidth(0).Padding(6, 8).Gap(6).Radius(8).
		AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Cursor(ui.CursorPointer).Label(hint + "：" + word).Tooltip("搜索“" + word + "”")
	ink := vw.linkInk(c)
	if b.Hovered() {
		b.Background(ui.RGBA(255, 255, 255, 0.06))
		ink = c.Theme().Text
	}
	b.Children(func() {
		ui.Icon(c, iconSearch).Size(13, 13).Shrink(0).TextColor(colFaint)
		ui.Text(c, hint+"：").FontSize(13).TextColor(colFaint).SingleLine().Shrink(0)
		ui.Text(c, word).FontSize(13).TextColor(ink).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
	})
	if b.Clicked() {
		vw.searchWord(word)
	}
}

func (vw *videoWindow) commentRetry(c *ui.Context, cl *commentList) {
	vw.app.retryButton(c, vw.st, "comments", cl.err, func() {
		vw.win.Update(func() { // the check ends over the browser: redraw this window
			if len(cl.items) == 0 {
				*cl = commentList{newest: cl.newest, gen: cl.gen + 1, target: cl.target}
				return
			}
			cl.err = nil
			vw.loadComments()
		})
	}, "重试")
}

// commentSkeleton stands for the first comments while they come: still
// charcoal shapes where the avatars, names and words will be.
func commentSkeleton(c *ui.Context) {
	t := c.Theme()
	ui.Column(c.Key("c-skel")).Grow(1).IgnoreInput(true).Label("正在加载").Children(func() {
		for _, w := range []float32{86, 62, 74, 50, 68} {
			ui.Row(c).Padding(14, cmPadX).Gap(cmGap).AlignItems(ui.Start).Children(func() {
				ui.Box(c).Size(cmAvatar, cmAvatar).Radius(cmAvatar / 2).Shrink(0).Background(t.Surface)
				ui.Column(c).Grow(1).Gap(9).PaddingTop(3).Children(func() {
					ui.Box(c).Height(10).Width(64).Radius(4).Background(t.Surface)
					ui.Box(c).Height(12).WidthPercent(w).Radius(4).Background(t.Surface)
					ui.Box(c).Height(9).Width(88).Radius(4).Background(t.Surface)
				})
			})
		}
	})
}

// commentView is one comment, then its replies and the way to more.
func (vw *videoWindow) commentView(c *ui.Context, cm vod.Comment) {
	cl := &vw.comments
	th := cl.threads[cm.ID]
	open := th != nil && th.open
	replies := cm.Replies
	if open && th.started {
		replies = th.items
	}
	more := cm.ReplyCount > int64(len(replies)) || open && th.next != ""
	bottom := float32(14)
	if len(replies) > 0 || more || open {
		bottom = 4
	}
	ui.Column(c.Key("c-" + cm.ID)).Children(func() {
		ui.Row(c).Padding(14, cmPadX, bottom).Gap(cmGap).AlignItems(ui.Start).Children(func() {
			vw.commentAvatar(c, cm.Author, cmAvatar)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(6).Children(func() {
				vw.commentBody(c, cm, cmText, cm.ID)
			})
		})
		for _, r := range replies {
			ui.Row(c.Key("r-"+r.ID)).Padding(8, cmPadX, 0, cmReplyIndent).Gap(10).AlignItems(ui.Start).Children(func() {
				vw.commentAvatar(c, r.Author, cmReplyAvatar)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
					vw.commentBody(c, r, cmReplyText, cm.ID)
				})
			})
		}
		if more || open {
			vw.threadActions(c, cm, th, more)
		}
	})
}

// commentAvatar is a's round avatar, or the first of their name, opening
// their page.
func (vw *videoWindow) commentAvatar(c *ui.Context, a vod.Author, size float32) {
	t := c.Theme()
	b := ui.ButtonBase(c.Key("avatar")).Size(size, size).Radius(size / 2).Shrink(0).Clip().Cursor(ui.CursorPointer).FocusRing(false).
		Background(t.Surface).Center().Label("查看 " + a.Name + " 的主页")
	b.Children(func() {
		if !avatarImage(c, a.Avatar, size) {
			ui.Text(c, firstRune(a.Name)).FontSize(size * 0.42).FontWeight(700).TextColor(t.TextMuted)
		}
	})
	if b.Clicked() {
		vw.app.showAuthor(vw.st, a)
	}
}

// commentBody is what stands beside an avatar: the name (and whom a reply
// answers) level with its top, the words, the pictures, then the faint
// line. Root is the comment a reply to cm goes under.
func (vw *videoWindow) commentBody(c *ui.Context, cm vod.Comment, size float32, root string) {
	t := c.Theme()
	ui.Row(c.Key("who")).Gap(4).AlignItems(ui.Center).MinHeight(18).Children(func() {
		vw.nameLink(c, "name", cm.Author, size-2)
		if cm.ReplyTo != "" {
			ui.Text(c, "▸").FontSize(size - 2).TextColor(colFaint).Shrink(0)
			ui.Text(c, cm.ReplyTo).FontSize(size - 2).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
		}
		if d := vw.detail; d != nil && cm.Author.ID != "" && cm.Author.ID == d.Author.ID {
			commentTag(c, "作者")
		}
		if cm.Pinned {
			commentTag(c, "置顶")
		}
	})
	vw.commentWords(c, cm, size)
	vw.commentPictures(c, cm.Pictures)
	vw.commentMeta(c, cm, root)
}

// nameLink is a commenter's name, muted, brighter under the pointer,
// opening their page.
func (vw *videoWindow) nameLink(c *ui.Context, key string, a vod.Author, size float32) {
	t := c.Theme()
	b := ui.ButtonBase(c.Key(key)).Shrink(1).MinWidth(0).Cursor(ui.CursorPointer).FocusRing(false).Label(a.Name)
	b.Children(func() {
		col := t.TextMuted
		if b.Hovered() {
			col = t.Text
		}
		ui.Text(c, a.Name).FontSize(size).TextColor(col).SingleLine().Ellipsis("…")
	})
	if b.Clicked() {
		vw.app.showAuthor(vw.st, a)
	}
}

// commentTag is a small tag after a name, 作者 or 置顶: faint on charcoal,
// never louder than the name.
func commentTag(c *ui.Context, s string) {
	t := c.Theme()
	ui.Text(c, s).FontSize(10).FontWeight(700).TextColor(t.TextMuted).Padding(1, 5).Radius(4).Background(t.Surface).Shrink(0)
}

// commentPictures are a comment's pictures and sticker, each fitted into
// a square of 120 at most (88 for several), keeping its shape; a click
// opens them in the viewer.
func (vw *videoWindow) commentPictures(c *ui.Context, pics []vod.Picture) {
	if len(pics) == 0 {
		return
	}
	t := c.Theme()
	edge := float32(120)
	if len(pics) > 1 {
		edge = 88
	}
	ui.Row(c.Key("pics")).Wrap().Gap(6).PaddingTop(2).Children(func() {
		for i, p := range pics {
			w, h := edge, edge
			src, _ := netimage.Load(c, p.Thumb, netimage.Options{MaxSide: 360})
			if b, ok := src.(*ui.Bitmap); ok && b != nil {
				if bw, bh := b.Size(); bw > 0 && bh > 0 {
					s := edge / float32(max(bw, bh))
					w, h = float32(bw)*s, float32(bh)*s
				}
			}
			b := ui.ButtonBase(c.Key(fmt.Sprint("pic-", i))).Size(w, h).Radius(8).Clip().Background(t.Surface).
				FocusRing(false).Cursor(ui.CursorZoomIn).Label("查看评论图片").Tooltip("查看图片")
			b.Children(func() {
				if src != nil {
					ui.Image(c, src).Size(w, h).Fit(ui.Cover)
				}
			})
			if b.Clicked() {
				vw.openPictures(pics, i)
			}
		}
	})
}

// commentMeta is the faint line under a comment: when and where, then
// reply and likes at its end.
func (vw *videoWindow) commentMeta(c *ui.Context, cm vod.Comment, root string) {
	ui.Row(c.Key("meta")).Gap(4).AlignItems(ui.Center).Children(func() {
		meta := commentTime(cm.Created)
		if cm.Location != "" {
			meta += " · " + cm.Location
		}
		ui.Text(c, meta).FontSize(cmSmall).FontFeatures("tnum").TextColor(colFaint).Grow(1).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")
		if _, ok := capability[vod.Commenter](vw); ok && vw.signedIn() {
			if metaButton(c, "reply", iconReply, "", "回复 "+cm.Author.Name).Clicked() {
				r := cm
				vw.ix.replyTo, vw.ix.replyRoot = &r, root
			}
		}
		likes := ""
		if cm.Likes > 0 {
			likes = count(cm.Likes)
		}
		metaButton(c, "likes", iconHeart, likes, fmt.Sprintf("%d 个赞", cm.Likes)).IgnoreInput(true)
	})
}

// metaButton is a faint icon on the line under a comment, with a count
// after it when n is not empty.
func metaButton(c *ui.Context, key string, icon *ui.SVG, n, label string) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key(key)).Row().Height(26).Padding(0, 6).Gap(4).Radius(6).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).FocusRing(false).Label(label).Tooltip(label)
	col := colFaint
	if b.Hovered() {
		col = t.Text
	}
	return b.TextColor(col).Children(func() {
		ui.Icon(c, icon).Size(14, 14)
		if n != "" {
			ui.Text(c, n).FontSize(cmSmall).FontFeatures("tnum").TextColor(col)
		}
	})
}

// threadActions is the quiet line under a comment's replies, MyDouyin's:
// 展开 N 条回复 or 展开更多, and, opened, a chevron to fold them.
func (vw *videoWindow) threadActions(c *ui.Context, cm vod.Comment, th *replyThread, more bool) {
	cl := &vw.comments
	ui.Row(c.Key("thread")).Padding(4, cmPadX, 12, cmReplyIndent).Gap(16).AlignItems(ui.Center).Children(func() {
		open := th != nil && th.open
		switch {
		case open && th.loading:
			ui.Text(c, "载入中…").FontSize(cmLink).TextColor(colFaint)
			return
		case open && th.err != nil:
			ui.Text(c, humanErr(th.err)).FontSize(cmLink).TextColor(colFaint).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")
			if k, ok := verifyKey(vw.st, th.err); ok {
				if threadLink(c, "verify", "", iconShield, "去验证").Clicked() {
					vw.app.openVerify(vw.st, k, func(err error) {
						if err == nil {
							th.err = nil
							vw.loadReplies(cm.ID)
						}
					})
				}
			} else if threadLink(c, "retry", "", iconReload, "重试").Clicked() {
				th.err = nil
				vw.loadReplies(cm.ID)
			}
		case more:
			note := "展开更多"
			if !open || !th.started {
				note = fmt.Sprintf("展开 %d 条回复", cm.ReplyCount-int64(len(cm.Replies)))
				if len(cm.Replies) == 0 {
					note = fmt.Sprintf("展开 %d 条回复", cm.ReplyCount)
				}
			}
			if threadLink(c, "more", note, nil, note).Clicked() {
				if th == nil {
					if cl.threads == nil {
						cl.threads = map[string]*replyThread{}
					}
					th = &replyThread{}
					cl.threads[cm.ID] = th
				}
				th.open = true
				vw.loadReplies(cm.ID)
			}
		}
		if open && threadLink(c, "fold", "", iconCollapse, "收起").Clicked() {
			th.open = false
		}
	})
}

// threadLink is a muted way on in a thread: its words 12.5/600, or an
// icon, brightening under the pointer.
func threadLink(c *ui.Context, key, note string, icon *ui.SVG, label string) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key(key)).Row().Padding(4, 6).Margin(0, 0, 0, -6).Gap(3).Radius(6).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).FocusRing(false).Label(label)
	if note == "" {
		b.Tooltip(label)
	}
	col := t.TextMuted
	if b.Hovered() {
		col = t.Text
	}
	return b.TextColor(col).Children(func() {
		if note != "" {
			ui.Text(c, note).FontSize(cmLink).FontWeight(600).FontFeatures("tnum").TextColor(col)
		}
		if icon != nil {
			ui.Icon(c, icon).Size(14, 14)
		}
	})
}

// commentWords are a comment's words, after MyDouyin's: @mentions in
// bold; the emoji it names drawn in them as pictures, Douyin's [赞] and
// Bilibili's [doge] alike, a click opening one in the viewer; and the
// words the platform links to its search in the link ink with a small 🔍,
// a click searching them in the browser.
func (vw *videoWindow) commentWords(c *ui.Context, cm vod.Comment, size float32) {
	t := c.Theme()
	toks := commentTokens(cm)
	if !slices.ContainsFunc(toks, func(tk token) bool { return tk.kind == tokEmote || tk.kind == tokSearch }) {
		commentText(c, cm.Content, size).LineHeight(cmLineHeight).TextColor(t.Text)
		return
	}
	link := vw.linkInk(c)
	pics := map[int]ui.ImageSource{} // the emoji, by their place in runes
	icons := map[int]ui.Color{}      // the 🔍 after a search word, and its ink
	offset := 0
	root := ui.RichText(c, ui.Span{Text: ""}).FontSize(size).LineHeight(cmLineHeight).TextColor(t.Text).Label(cm.Content).Selectable()
	root.DrawObjects(func(p *ui.Painter, at int, r ui.Rect) {
		if ink, ok := icons[at]; ok {
			p.Icon(iconSearch, r, ink)
			return
		}
		if src := pics[at]; src != nil {
			p.Image(src, r, ui.Contain)
		}
	})
	root.Children(func() {
		for i, tk := range toks {
			key := fmt.Sprint("w", i)
			switch tk.kind {
			case tokText, tokMention:
				w := 400
				if tk.kind == tokMention {
					w = 700
				}
				ui.RichText(c, ui.Span{Text: tk.text, Weight: w})
				offset += utf8.RuneCountInString(tk.text)
			case tokEmote:
				pics[offset], _ = netimage.Load(c, tk.target, netimage.Options{MaxSide: 96})
				offset++
				el := ui.Link(c.Key(key), "", "").Label(tk.text).Cursor(ui.CursorZoomIn)
				el.Children(func() {
					ui.RichText(c, ui.Span{Text: "\uFFFC", ObjectWidth: size * 1.3, ObjectHeight: size * 1.1, ObjectDescent: size * 0.2})
				})
				if el.Clicked() {
					vw.openPictures([]vod.Picture{{Thumb: tk.target}}, 0)
				}
			case tokSearch:
				el := ui.Link(c.Key(key), "", "").DecorationColor(ui.Color{}).Label("搜索 " + tk.target).Tooltip("搜索“" + tk.target + "”")
				ink := link
				if el.Hovered() {
					ink = t.Text
				}
				el.TextColor(ink)
				offset += utf8.RuneCountInString(tk.text)
				icons[offset] = ink
				offset++
				el.Children(func() {
					ui.RichText(c, ui.Span{Text: tk.text}, ui.Span{Text: "\uFFFC", ObjectWidth: size * 0.95, ObjectHeight: size * 0.85, ObjectDescent: size * 0.1})
				})
				if el.Clicked() {
					vw.searchWord(tk.target)
				}
			}
		}
	})
}

// linkInk is the ink of what a comment links to: Douyin's yellow in a
// Douyin window, Bilibili's pink in a Bilibili one; elsewhere, as
// DESIGN.md has no color, the muted ink.
func (vw *videoWindow) linkInk(c *ui.Context) ui.Color {
	switch vw.st.p.ID() {
	case "douyin":
		return commentLinkInk
	case "bilibili":
		return colBiliPink
	}
	return c.Theme().TextMuted
}

var commentLinkInk = ui.Hex("#F9CC66")

var iconSearch = svgIcon(`<circle cx="11" cy="11" r="6.5"/><path d="M20 20l-4.2-4.2"/>`)

// searchWord searches q on the platform of the window in the browser,
// which comes to the front.
func (vw *videoWindow) searchWord(q string) {
	a, st := vw.app, vw.st
	show := func() {
		for _, p := range a.platforms {
			if p.vod == st {
				a.switchTo(p)
				a.showSearchOf(p, false, q)
				a.showMain()
				return
			}
		}
	}
	if a.win == nil {
		show()
		return
	}
	a.win.Update(show) // the browser's to build, whichever window this is
}

type tokKind uint8

const (
	tokText tokKind = iota
	tokMention
	tokEmote  // target is its picture
	tokSearch // target is what it searches
)

// token is a run of a comment's words.
type token struct {
	kind   tokKind
	text   string
	target string
}

// commentTokens are cm's words as runs: its search words (the first place
// each is found), the emoji it has pictures for, its @mentions, and the
// text between.
func commentTokens(cm vod.Comment) []token {
	s := cm.Content
	type span struct {
		from, to int
		tk       token
	}
	var marks []span
	taken := func(from, to int) bool {
		for _, m := range marks {
			if from < m.to && m.from < to {
				return true
			}
		}
		return false
	}
	for _, w := range cm.Searches {
		if w.Text == "" {
			continue
		}
		at, off := -1, 0
		for at < 0 {
			i := strings.Index(s[off:], w.Text)
			if i < 0 {
				break
			}
			if !taken(off+i, off+i+len(w.Text)) {
				at = off + i
			} else {
				off += i + len(w.Text)
			}
		}
		if at >= 0 {
			q := w.Query
			if q == "" {
				q = w.Text
			}
			marks = append(marks, span{at, at + len(w.Text), token{tokSearch, w.Text, q}})
		}
	}
	if len(cm.Emotes) > 0 {
		for _, m := range emojiName.FindAllStringIndex(s, -1) {
			if u := cm.Emotes[s[m[0]:m[1]]]; u != "" && !taken(m[0], m[1]) {
				marks = append(marks, span{m[0], m[1], token{tokEmote, s[m[0]:m[1]], u}})
			}
		}
	}
	for i := 0; i < len(s); i++ {
		if s[i] != '@' {
			continue
		}
		j := i + 1
		for j < len(s) {
			r, n := utf8.DecodeRuneInString(s[j:])
			if strings.ContainsRune(" \t\n:：，,@[", r) {
				break
			}
			j += n
		}
		if j > i+1 && !taken(i, j) {
			marks = append(marks, span{i, j, token{tokMention, s[i:j], ""}})
		}
		i = j - 1
	}
	sort.Slice(marks, func(i, j int) bool { return marks[i].from < marks[j].from })
	var out []token
	last := 0
	for _, m := range marks {
		if m.from > last {
			out = append(out, token{kind: tokText, text: s[last:m.from]})
		}
		out = append(out, m.tk)
		last = m.to
	}
	if last < len(s) || len(out) == 0 {
		out = append(out, token{kind: tokText, text: s[last:]})
	}
	return out
}

// commentText is words with no links nor emoji, the people they mention
// (@name) in bold.
func commentText(c *ui.Context, s string, size float32) ui.Element {
	t := c.Theme()
	var spans []ui.Span
	for _, tk := range commentTokens(vod.Comment{Content: s}) {
		w := 400
		if tk.kind == tokMention {
			w = 700
		}
		spans = append(spans, ui.Span{Text: tk.text, Size: size, Weight: w, Color: t.Text})
	}
	return ui.RichText(c, spans...).FontSize(size).Selectable()
}

// emojiName finds what may name an emoji in a comment, as [捂脸] or [doge].
var emojiName = regexp.MustCompile(`\[[^\[\]]{1,12}\]`)

// loadReplies reads the next page of the replies to comment id.
func (vw *videoWindow) loadReplies(id string) {
	cl := &vw.comments
	th := cl.threads[id]
	if th == nil || th.loading || th.started && th.next == "" {
		return
	}
	th.loading, th.err = true, nil
	gen, cursor, target, p, ctx := cl.gen, th.next, cl.target, vw.st.p, vw.context()
	go func() {
		cp, err := p.Replies(ctx, target, id, cursor)
		vw.win.Update(func() {
			if gen != cl.gen {
				return
			}
			th.loading = false
			if err != nil {
				th.err = err
				return
			}
			th.started = true
			th.items = append(th.items, cp.Comments...)
			th.next = cp.Next
		})
	}()
}

// commentTime is when a comment was written, as people say it: 刚刚,
// 5分钟前, 昨天 21:04, 3-12, 2023-3-12.
func commentTime(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	now := time.Now()
	d := now.Sub(at)
	y, m, dd := now.Date()
	today := time.Date(y, m, dd, 0, 0, 0, 0, now.Location())
	switch {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmt.Sprintf("%d分钟前", int(d.Minutes()))
	case !at.Before(today):
		return fmt.Sprintf("%d小时前", int(d.Hours()))
	case !at.Before(today.AddDate(0, 0, -1)):
		return "昨天 " + at.Format("15:04")
	case at.Year() == now.Year():
		return at.Format("1-2")
	}
	return at.Format("2006-1-2")
}

func (vw *videoWindow) loadComments() {
	cl := &vw.comments
	if cl.loading || cl.started && cl.next == "" {
		return
	}
	cl.loading, cl.err = true, nil
	gen, cursor, newest, target := cl.gen, cl.next, cl.newest, cl.target
	p, ctx := vw.st.p, vw.context()
	go func() {
		cp, err := p.Comments(ctx, target, cursor, newest)
		vw.win.Update(func() {
			if gen != cl.gen {
				return
			}
			cl.loading, cl.started = false, true
			if err != nil {
				cl.err, cl.next = err, ""
				return
			}
			cl.items = append(cl.items, cp.Comments...)
			cl.next, cl.total, cl.limited = cp.Next, cp.Total, cp.Limited
		})
	}()
}
