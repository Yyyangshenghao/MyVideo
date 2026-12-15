package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"myvideo/internal/vod"
)

// The comments, after Threads': each thread its own block, a hairline
// between threads. A comment is an avatar with, beside it, the name in
// bold and when and where faint on the same line, the words under it, and
// under them the row of likes and reply. Replies run on under it, their
// avatars level with its words, and a thin line runs down from its avatar
// to curve into the last of them, or into 展开 N 条回复 under them.
//
// Three steps of ink keep what matters first: names and words in text,
// the actions and links muted, time and place faint.

// The one scale of the comments.
const (
	cmAvatar      = 36
	cmReplyAvatar = 28
	cmName        = 14
	cmText        = 15
	cmReplyText   = 15
	cmSmall       = 13 // when and where from, like counts
	cmLink        = 13 // 展开 N 条回复, 展开更多
	cmLineHeight  = 1.5
	cmPadX        = 16
	cmPadY        = 16 // above and below a thread
	cmReplyPadY   = 12 // above a reply
	cmGap         = 12
	cmReplyIndent = cmPadX + cmAvatar + cmGap
)

// cmFieldH is how tall the field of a comment stands (commentField).
const cmFieldH = 40

// colThread is the line down a thread, colReplyLink the line from the
// one answered to the field of a reply, and colRule the hairline between.
var (
	// Opaque, as white 14% and 32% show on the side panel's #181818:
	// lines that meet, where one branches off another, show no brighter.
	colThread    = ui.Hex("#383838")
	colReplyLink = ui.Hex("#626262")
	colRule      = ui.RGBA(255, 255, 255, 0.07)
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
	// verified: a check was passed for its last read (autoVerify).
	verified bool
	limit    int // how many show once more than the first batch was asked
}

// Replies open in batches, as MyDouyin 0.3.14's (#708): the first
// replyBatch, then replyBatch more each 展开, from what was read before
// reading on, till none are left; never all at once.
const replyBatch = 5

// visible is how many of th's replies to the comment show, each with the
// talk under it: the batches count those alone, not the replies among
// others under them (as Threads, behind 查看 N 条回复).
func (th *replyThread) visible() int {
	return min(countTops(th.items), max(replyBatch, th.limit))
}

// nextBatch is what the link under th's replies offers, of total in all
// (the comment's count), and how many show once it is clicked; "" when
// all show.
func (th *replyThread) nextBatch(total int64) (string, int) {
	loaded, shown := countTops(th.items), th.visible()
	switch {
	case shown < loaded:
		return "展开", min(shown+replyBatch, loaded)
	case th.started && th.next == "", len(th.items) >= int(total):
		return "", 0 // all read, and all of them show
	}
	return "展开", shown + replyBatch
}

func (vw *videoWindow) commentsView(c *ui.Context) {
	cl := &vw.comments
	if tg := vw.target(); tg != cl.target {
		*cl = commentList{newest: cl.newest, gen: cl.gen + 1, target: tg}
	}
	if vw.st.page != nil && vw.signedIn() {
		// Its replies, and reads held back, go through the platform's page:
		// made now, and kept while the comments show (commentsNeedPage).
		vw.st.page.Warm()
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
			cl.items, cl.next, cl.started, cl.loading, cl.err, cl.threads, cl.branches, cl.lineAt = nil, "", false, false, nil, nil, nil, nil
			cl.pos = ui.ScrollState{}
		}
	})
	vw.dropStaleReply()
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

// dropStaleReply sends the field of a reply back to the foot of the
// comments when the comment it answers is gone from the list, reread or
// reordered: under none, it would show nowhere.
func (vw *videoWindow) dropStaleReply() {
	ix := &vw.ix
	if ix.replyTo != nil && !slices.ContainsFunc(vw.comments.items, func(cm vod.Comment) bool { return cm.ID == ix.replyRoot }) {
		ix.replyTo, ix.replyRoot = nil, ""
	}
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
			ui.Row(c).Padding(cmPadY, cmPadX).Gap(cmGap).AlignItems(ui.Start).Children(func() {
				ui.Box(c).Size(cmAvatar, cmAvatar).Radius(cmAvatar / 2).Shrink(0).Background(t.Surface)
				ui.Column(c).Grow(1).Gap(10).PaddingTop(3).Children(func() {
					ui.Box(c).Height(11).Width(96).Radius(4).Background(t.Surface)
					ui.Box(c).Height(13).WidthPercent(w).Radius(4).Background(t.Surface)
					ui.Box(c).Height(12).Width(72).Radius(4).Background(t.Surface)
				})
			})
			ui.Box(c).Height(1).Background(colRule)
		}
	})
}

// The talk under a reply stands, as Threads', in the reply's own column,
// avatar under avatar, a line linking each to the one above.
const (
	cmReplyWords = cmReplyIndent + cmReplyAvatar + 10 // the replies' words
	cmChainX     = cmReplyIndent + cmReplyAvatar/2    // the line down a talk
	// subBatch is how many more of the talk under a reply each click
	// shows: none till asked, and never all at once, so the replies after
	// it are not pushed far away.
	subBatch = 3
)

// replyItem is a row of a thread's replies as they show: a reply to the
// comment (step 1), one of the talk under it (step 2), or the way to the
// rest of that talk (fold).
type replyItem struct {
	cm    vod.Comment
	sub   bool   // in the talk under a reply
	group string // that reply, for one in its talk
	// fold, on the way to the rest of the talk under group, is how many
	// they are, and who.
	fold  bool
	n     int
	faces []vod.Author
	shown int // how many of the talk show above it
}

// arrangeReplies orders replies, as the platform gives them by time, as
// Threads shows a talk: those to the comment in their order, each with,
// under it, every reply that answers it or a reply under it, in the order
// of the talk (each after what it answers, by ParentID, else by whom it
// names), as many of them as shown has for the reply (none by default).
func arrangeReplies(replies []vod.Comment, shown map[string]int) []replyItem {
	parent := replyParents(replies)
	kids := make([][]int, len(replies))
	var tops []int
	for i := range replies {
		if parent[i] >= 0 {
			kids[parent[i]] = append(kids[parent[i]], i)
		} else {
			tops = append(tops, i)
		}
	}
	var talk func(i int, out []int) []int
	talk = func(i int, out []int) []int {
		for _, k := range kids[i] {
			out = talk(k, append(out, k))
		}
		return out
	}
	var out []replyItem
	for _, t := range tops {
		top := replies[t]
		out = append(out, replyItem{cm: top})
		under := talk(t, nil)
		show := under[:min(len(under), shown[top.ID])]
		prev := t
		for _, i := range show {
			r := replies[i]
			if parent[i] == prev {
				r.ReplyTo = "" // answering the one linked just above, as its place says
			}
			prev = i
			out = append(out, replyItem{cm: r, sub: true, group: top.ID})
		}
		if rest := under[len(show):]; len(rest) > 0 {
			f := replyItem{sub: true, group: top.ID, fold: true, n: len(rest), shown: len(show)}
			for _, i := range rest {
				if len(f.faces) < 3 {
					f.faces = append(f.faces, replies[i].Author)
				}
			}
			out = append(out, f)
		}
	}
	return out
}

// firstTops is items up to their nth reply to the comment, with the talk
// under each.
func firstTops(items []replyItem, n int) []replyItem {
	for i, it := range items {
		if !it.sub {
			if n == 0 {
				return items[:i]
			}
			n--
		}
	}
	return items
}

// replyParents is, for each of replies, the one before it that it
// answers (by ParentID, else the latest by whom it names), or -1 for one
// answering the comment.
func replyParents(replies []vod.Comment) []int {
	at := make(map[string]int, len(replies))
	parent := make([]int, len(replies))
	for i, r := range replies {
		parent[i] = -1
		if j, ok := at[r.ParentID]; ok && r.ParentID != "" {
			parent[i] = j
		} else if r.ReplyTo != "" {
			for j := i - 1; j >= 0; j-- {
				if replies[j].Author.Name == r.ReplyTo {
					parent[i] = j
					break
				}
			}
		}
		at[r.ID] = i
	}
	return parent
}

// countTops is how many of replies answer the comment itself.
func countTops(replies []vod.Comment) int {
	n := 0
	for _, p := range replyParents(replies) {
		if p < 0 {
			n++
		}
	}
	return n
}

// topOf is the reply to the comment whose talk id is in, among replies;
// id itself when it is one, or not there.
func topOf(replies []vod.Comment, id string) string {
	parent := replyParents(replies)
	for i, r := range replies {
		if r.ID != id {
			continue
		}
		for parent[i] >= 0 {
			i = parent[i]
		}
		return replies[i].ID
	}
	return id
}

// lineState is what a line of a thread does on a row: nothing, run on
// through it, or end on it, curving into what it shows.
type lineState int

const (
	lineNone lineState = iota
	linePass
	lineBranch // running on through it, and curving into it too
	lineEnd
)

// threadRow is a row under a comment: a replyItem, or the field of a
// reply (field); with what the comment's line (mainLine) and the line of
// the reply it is in the talk of (subLine) do on it.
type threadRow struct {
	replyItem
	field     bool
	fieldLeft float32 // the field's left, by what it answers
	mainLine  lineState
	// The line down the talk under a reply: from the top of the row to
	// its avatar (chainUp), from its avatar to its bottom (chainDown), or
	// through it, beside the field of a reply (chainPass).
	chainUp, chainDown, chainPass bool
}

// threadRows lays items out with the field of a reply after row at (-1:
// before them all; -2: none), and where the lines run: the comment's down
// to its last reply, or past them all to the line of 展开 (links), curving
// into each reply to it; each reply's, avatar to avatar, down the talk
// under it.
func threadRows(items []replyItem, at int, links bool) []threadRow {
	var rows []threadRow
	// Under the comment, the field stands level with the replies'
	// avatars; under a reply, with its words.
	if at == -1 {
		rows = append(rows, threadRow{field: true, fieldLeft: cmReplyIndent})
	}
	for i, it := range items {
		rows = append(rows, threadRow{replyItem: it})
		if at == i {
			rows = append(rows, threadRow{field: true, fieldLeft: cmReplyWords})
		}
	}
	end := len(rows) // the main line runs past them all
	if !links {
		end = -1
		for i, r := range rows {
			if !r.field && !r.sub {
				end = i
			}
		}
	}
	for i := range rows {
		switch {
		case i < end && !rows[i].field && !rows[i].sub:
			rows[i].mainLine = lineBranch // each reply to the comment its own curve
		case i < end:
			rows[i].mainLine = linePass
		case i == end:
			rows[i].mainLine = lineEnd
		}
	}
	for i, r := range rows {
		if r.field || r.sub {
			continue
		}
		last := -1
		for j := i + 1; j < len(rows) && (rows[j].field || rows[j].sub); j++ {
			if !rows[j].field {
				last = j
			}
		}
		if last < 0 {
			continue
		}
		rows[i].chainDown = true
		for j := i + 1; j <= last; j++ {
			if rows[j].field {
				rows[j].chainPass = true
				continue
			}
			rows[j].chainUp, rows[j].chainDown = true, j < last
		}
	}
	return rows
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
	items := arrangeReplies(replies, cl.branches)
	if open && th.started {
		// The batches shown: so many replies to the comment, each with the
		// talk under it, read before or after.
		items = firstTops(items, th.visible())
	}
	more := cm.ReplyCount > int64(len(replies)) || open && th.next != ""
	links := more // the line of 展开 under the replies
	if open {
		// Opened, a thread stays open: the line goes once all show.
		note, _ := th.nextBatch(cm.ReplyCount)
		links = note != "" || th.loading || th.err != nil
	}
	// at is where the field of a reply to this thread goes: under the
	// comment (-1) or under the reply answered (its row), else -2.
	at := -2
	if r := vw.ix.replyTo; r != nil && vw.ix.replyRoot == cm.ID && vw.signedIn() {
		at = len(items) - 1 // a reply not showing: at the end
		if r.ID == cm.ID {
			at = -1
		}
		for i, it := range items {
			if !it.fold && it.cm.ID == r.ID {
				at = i
			}
		}
	}
	rows := threadRows(items, at, links)
	line := len(items) > 0 || links
	bottom := float32(cmPadY)
	if len(rows) > 0 || links {
		bottom = 0
	}
	ui.Column(c.Key("c-" + cm.ID)).Children(func() {
		row := ui.Row(c).Padding(cmPadY, cmPadX, bottom).Gap(cmGap).AlignItems(ui.Start)
		if line {
			row.Draw(func(p *ui.Painter, r ui.Rect) {
				x := r.X + cmPadX + cmAvatar/2
				p.Line(x, r.Y+cmPadY+cmAvatar+6, x, r.Y+r.H, 1.5, colThread)
			})
		}
		linkReply(row, at == -1, cmPadX+cmAvatar/2, cmPadY+cmAvatar, cmReplyIndent)
		row.Children(func() {
			vw.commentAvatar(c, cm.Author, cmAvatar)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
				vw.commentBody(c, cm, cmText, cm.ID)
			})
		})
		// The rows opened come in one after another, the line running
		// down to each in its turn (lineGrowth).
		k := 0
		for i, tr := range rows {
			pad := float32(0)
			if i == len(rows)-1 && !links {
				pad = cmPadY
			}
			// New where the replies were opened, or the talk under one was
			// asked: not the rows of a list just read, nor a folded talk's
			// way in it.
			fresh := !tr.field && (open || tr.sub && cl.branches[tr.group] > 0) && !vw.lineSeen(rowKey(tr))
			vw.threadRow(c, tr, cm.ID, k, pad, fresh)
			if fresh {
				k++
			}
		}
		if links {
			shown := len(rows)
			if at > -2 {
				shown-- // the field of a reply is not one of them
			}
			vw.threadActions(c, cm, th, more, shown, k)
		}
		ui.Box(c).Height(1).Shrink(0).Background(colRule)
	})
}

// rowKey is the key of tr's row: the way to a folded talk keyed by how much
// of it shows, so that, more shown, it comes in anew under them.
func rowKey(tr threadRow) string {
	switch {
	case tr.field:
		return "reply-at"
	case tr.fold:
		return fmt.Sprint("fold-", tr.group, "-", tr.shown)
	}
	return "r-" + tr.cm.ID
}

// threadRow draws tr, a row under comment root, pad tall below it; fresh:
// new where the replies are opened, coming in, its lines drawn down to it,
// the kth of those.
func (vw *videoWindow) threadRow(c *ui.Context, tr threadRow, root string, k int, pad float32, fresh bool) {
	// Where it stands: its left, and the middle of what the lines curve into.
	left, avatar := float32(cmReplyIndent), float32(cmReplyAvatar)
	top := float32(cmReplyPadY)
	var row ui.Element
	switch {
	case tr.field:
		left = tr.fieldLeft
		// Keyed by whom it answers: chosen anew in the same thread, the
		// field is a new one, which takes the focus as it appears.
		row = ui.Row(c.Key("reply-at-"+vw.ix.replyTo.ID)).Padding(top, cmPadX, pad, left)
	case tr.fold:
		// Its faces under the line down the talk, centred on it.
		left = cmChainX - foldFace/2
		row = ui.Row(c.Key(rowKey(tr))).Padding(top, cmPadX, pad, left).AlignItems(ui.Center)
	default:
		row = ui.Row(c.Key(rowKey(tr))).Padding(top, cmPadX, pad, left).AlignItems(ui.Start)
	}
	var grow, shown float32 = 1, 1
	var tail [2]float32
	if !tr.field {
		grow, tail, shown = vw.lineGrowth(c, row, rowKey(tr), fresh, k, [2]bool{tr.mainLine == lineBranch, tr.chainDown})
	}
	if !tr.field && !tr.fold {
		linkReply(row, vw.answering(tr.cm.ID, root), cmChainX, top+cmReplyAvatar, cmReplyWords)
	}
	row.Draw(func(p *ui.Painter, r ui.Rect) {
		mid, face := r.Y+top+avatar/2, avatar
		if tr.fold || tr.field {
			mid, face = r.Y+top+(r.H-top-pad)/2, foldFace
		}
		head, rest := linePaths(r, cmPadX+cmAvatar/2, r.Y, tr.mainLine, mid, cmReplyIndent)
		strokeGrown(p, head, rest, grow, tail[0])
		// Down the talk, avatar to avatar, a little apart from each.
		x := r.X + cmChainX
		head, rest = nil, nil
		switch {
		case tr.chainUp:
			head = straight(x, r.Y, mid-face/2-4)
		case tr.chainPass:
			head = straight(x, r.Y, r.Y+r.H)
		}
		if tr.chainDown {
			rest = straight(x, mid+face/2+4, r.Y+r.H)
		}
		strokeGrown(p, head, rest, grow, tail[1])
	})
	row.Children(func() {
		if tr.field {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Children(func() { vw.replyComposer(c) })
			return
		}
		// What it shows comes in apart from its lines, which do not move
		// but grow: opened, the replies come in one after another, as the
		// line comes down to each; those that showed already stay as they
		// are.
		in := ui.Row(c.Key("in")).Grow(1).Shrink(1).MinWidth(0).Gap(10).AlignItems(ui.Start)
		if tr.fold {
			in.AlignItems(ui.Center)
		}
		if shown < 1 {
			in.Opacity(shown).Translate(0, 6*(1-shown))
		}
		in.Children(func() {
			if tr.fold {
				vw.replyFold(c, tr.replyItem)
				return
			}
			vw.commentAvatar(c, tr.cm.Author, cmReplyAvatar)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
				vw.commentBody(c, tr.cm, cmReplyText, root)
			})
		})
	})
}

// foldFace is how large the faces are on the way to a folded talk.
const foldFace = 20

// answering tells whether the reply being written answers id, in the
// thread of comment root.
func (vw *videoWindow) answering(id, root string) bool {
	r := vw.ix.replyTo
	return r != nil && r.ID == id && vw.ix.replyRoot == root && vw.signedIn()
}

// replyFold is the way to the talk under a reply, as Threads' 显示回复:
// their faces overlapping and 查看 N 条回复, then 另有 N 条回复; each
// click shows subBatch more in their place.
func (vw *videoWindow) replyFold(c *ui.Context, it replyItem) {
	cl := &vw.comments
	const face = foldFace
	note := fmt.Sprintf("另有 %d 条回复", it.n)
	if it.shown == 0 {
		note = fmt.Sprintf("查看 %d 条回复", it.n) // none of the talk shows yet
	}
	b := ui.ButtonBase(c.Key("fold")).Row().Gap(10).Padding(4, 6, 4, 0).Radius(pillRadius).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).FocusRing(false).Label(note)
	t := c.Theme()
	col := t.TextMuted
	if b.Hovered() {
		col = t.Text
	}
	b.Children(func() {
		ui.Row(c).Shrink(0).Children(func() {
			for k, a := range it.faces {
				f := ui.Box(c.Key(fmt.Sprint("face-", k))).Size(face, face).Radius(face/2).Clip().Shrink(0).
					Background(t.Surface).Border(1.5, appTheme.Background).Center()
				if k > 0 {
					f.MarginLeft(-7) // each a little over the one before
				}
				f.Children(func() {
					if !avatarImage(c, a.Avatar, face) {
						ui.Text(c, firstRune(a.Name)).FontSize(face * 0.45).FontWeight(700).TextColor(t.TextMuted)
					}
				})
			}
		})
		ui.Text(c, note).FontSize(cmLink).FontWeight(600).FontFeatures("tnum").TextColor(col)
	})
	if b.Clicked() {
		if cl.branches == nil {
			cl.branches = map[string]int{}
		}
		cl.branches[it.group] = it.shown + subBatch
	}
}

// lineSeg adds a stretch of a line to a path.
type lineSeg func(p *ui.Path)

// linePaths is a thin line down a thread, x from the left of r, a row of
// the thread, from top down, as head and tail: through it to its bottom
// (linePass, all head), ending on it, curving into what stands at y,
// whose left is at to (lineEnd), or both, as Threads links each reply
// (lineBranch), the curve the head and the rest of the way down the tail.
func linePaths(r ui.Rect, x, top float32, st lineState, y, to float32) (head, tail lineSeg) {
	const bend = 10
	x += r.X
	switch st {
	case linePass:
		head = straight(x, top, r.Y+r.H)
	case lineBranch, lineEnd:
		head = func(p *ui.Path) {
			p.MoveTo(x, top).LineTo(x, y-bend).QuadTo(x, y, x+bend, y).LineTo(r.X+to-6, y)
		}
		if st == lineBranch {
			tail = straight(x, y-bend, r.Y+r.H)
		}
	}
	return head, tail
}

// straight is a line down from y0 to y1 at x.
func straight(x, y0, y1 float32) lineSeg {
	return func(p *ui.Path) { p.MoveTo(x, y0).LineTo(x, y1) }
}

// strokeGrown draws a line of a row, head then tail, as far as it has
// grown: a row come in draws it all from the top down as grow goes to 1;
// a row there before has its head, and its tail as far as tailGrow says,
// once the line comes to run on past it.
func strokeGrown(p *ui.Painter, head, tail lineSeg, grow, tailGrow float32) {
	path := func(segs ...lineSeg) *ui.Path {
		out := new(ui.Path)
		for _, s := range segs {
			if s != nil {
				s(out)
			}
		}
		return out
	}
	switch {
	case grow < 1:
		if grow > 0 && (head != nil || tail != nil) {
			p.StrokePath(path(head, tail).Trim(0, grow), 1.5, colThread)
		}
		return
	case head != nil:
		p.StrokePath(path(head), 1.5, colThread)
	}
	if tail != nil && tailGrow > 0 {
		p.StrokePath(path(tail).Trim(0, min(tailGrow, 1)), 1.5, colThread)
	}
}

// lineStep is how long the line down a thread takes over each row it comes
// down: the rows opened, it runs down them one after another, curving into
// each as it comes to it.
const lineStep = 45 * time.Millisecond

// lineTurns is the most turns the rows opened wait for: past it, they come
// in together, not one after another for seconds.
const lineTurns = 6

// lineGrowth is how far the lines of row, key under the comment, have
// grown: fresh, it is new, opened, and draws them in its turn, the kth
// of those (after what was there grows its tail, in the first turn); not,
// they show whole. tails says, of the comment's line and the talk's, which
// run on past it, growing as they come to.
func (vw *videoWindow) lineGrowth(c *ui.Context, row ui.Element, key string, fresh bool, k int, tails [2]bool) (grow float32, tail [2]float32, shown float32) {
	cl := &vw.comments
	if cl.lineAt == nil {
		cl.lineAt = map[string]time.Time{}
	}
	now := c.Now()
	at, seen := cl.lineAt[key]
	if !seen {
		if fresh {
			at = now.Add(lineStep * time.Duration(min(k, lineTurns)+1))
		}
		cl.lineAt[key] = at
	}
	grow, shown = 1, 1
	if !at.IsZero() {
		d := now.Sub(at)
		if d < lineStep {
			grow = max(0, float32(d)/float32(lineStep))
		}
		// What it shows comes in as the line reaches its avatar.
		if e := d - lineStep/3; e < contentIn {
			shown = smoothstep(max(0, float32(e)/float32(contentIn)))
		}
		if grow < 1 || shown < 1 {
			c.After(16 * time.Millisecond) // on, a frame at a time
		}
	}
	for i, on := range tails {
		v := float32(0)
		if on {
			v = 1
		}
		tail[i] = row.AnimateTo(fmt.Sprint("tail-", i), v, ui.Animation{Duration: lineStep, Ease: ui.Linear})
	}
	return grow, tail, shown
}

// contentIn is how long what a row opened shows takes to come in.
const contentIn = 150 * time.Millisecond

// lineSeen tells whether the row key under the comment has shown before.
func (vw *videoWindow) lineSeen(key string) bool {
	_, ok := vw.comments.lineAt[key]
	return ok
}

// linkReply draws, on row, while the reply being written answers it (on),
// a line from under its avatar, centred x from the row's left and ending
// bottom from its top, down into the field of the reply under the row,
// whose left is at field: it draws itself on as the field flies in, to
// show the reply going under the one it answers.
func linkReply(row ui.Element, on bool, x, bottom, field float32) {
	if !on {
		row.Jump("reply-link", 0)
		return
	}
	grow := row.AnimateTo("reply-link", 1, ui.Animation{Duration: 320 * time.Millisecond, Delay: 120 * time.Millisecond})
	row.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if grow <= 0 {
			return
		}
		const bend = 10
		ax, top := r.X+x, r.Y+bottom+4
		y := r.Y + r.H + cmReplyPadY + cmFieldH/2 // the field's middle, under the row
		path := new(ui.Path).MoveTo(ax, top).LineTo(ax, y-bend).QuadTo(ax, y, ax+bend, y).LineTo(r.X+field-6, y)
		p.StrokePath(path.Trim(0, grow), 1.5, colReplyLink)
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

// commentBody is what stands beside an avatar: the name, whom a reply
// answers, when and where, and its tags level with its top; the words, the
// pictures, then the row of likes and reply. Root is the comment a reply
// to cm goes under.
func (vw *videoWindow) commentBody(c *ui.Context, cm vod.Comment, size float32, root string) {
	t := c.Theme()
	ui.Row(c.Key("who")).Gap(6).AlignItems(ui.Center).MinHeight(20).Children(func() {
		vw.nameLink(c, "name", cm.Author, cmName)
		if cm.ReplyTo != "" {
			ui.Text(c, "▸").FontSize(cmName - 3).TextColor(colFaint).Shrink(0)
			ui.Text(c, cm.ReplyTo).FontSize(cmName).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
		}
		meta := commentTime(cm.Created)
		if cm.Location != "" {
			meta = strings.TrimPrefix(meta+" · "+cm.Location, " · ")
		}
		if meta != "" {
			ui.Text(c, meta).FontSize(cmSmall).FontFeatures("tnum").TextColor(colFaint).SingleLine().Ellipsis("…").Shrink(2).MinWidth(0)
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

// nameLink is a commenter's name in bold, opening their page.
func (vw *videoWindow) nameLink(c *ui.Context, key string, a vod.Author, size float32) {
	t := c.Theme()
	b := ui.ButtonBase(c.Key(key)).Shrink(1).MinWidth(0).Cursor(ui.CursorPointer).FocusRing(false).Label(a.Name)
	b.Children(func() {
		name := ui.Text(c, a.Name).FontSize(size).FontWeight(600).TextColor(t.Text).SingleLine().Ellipsis("…")
		if b.Hovered() {
			name.Underline()
		}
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
// a square of 160 at most (96 for several), keeping its shape; a click
// opens them in the viewer.
func (vw *videoWindow) commentPictures(c *ui.Context, pics []vod.Picture) {
	if len(pics) == 0 {
		return
	}
	t := c.Theme()
	edge := float32(160)
	if len(pics) > 1 {
		edge = 96
	}
	ui.Row(c.Key("pics")).Wrap().Gap(6).PaddingTop(6).Children(func() {
		for i, p := range pics {
			w, h := edge, edge
			src, _ := netPicLoad(c, p.Thumb, netimage.Options{MaxSide: 360})
			if b, ok := src.(*ui.Bitmap); ok && b != nil {
				if bw, bh := b.Size(); bw > 0 && bh > 0 {
					s := edge / float32(max(bw, bh))
					w, h = float32(bw)*s, float32(bh)*s
				}
			}
			b := ui.ButtonBase(c.Key(fmt.Sprint("pic-", i))).Size(w, h).Radius(12).Clip().Background(t.Surface).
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

// commentMeta is the row under a comment's words, Threads': likes, then
// reply, each its icon and count, from the words' left edge.
func (vw *videoWindow) commentMeta(c *ui.Context, cm vod.Comment, root string) {
	ui.Row(c.Key("meta")).Gap(14).MarginLeft(-6).AlignItems(ui.Center).Children(func() {
		likes := ""
		if cm.Likes > 0 {
			likes = count(cm.Likes)
		}
		commentAction(c, "likes", iconHeart, likes, fmt.Sprintf("%d 个赞", cm.Likes)).IgnoreInput(true)
		if _, ok := capability[vod.Commenter](vw); ok && vw.signedIn() {
			n := ""
			if cm.ReplyCount > 0 {
				n = count(cm.ReplyCount)
			}
			if commentAction(c, "reply", iconReply, n, "回复 "+cm.Author.Name).Clicked() {
				if old := vw.ix.replyTo; old == nil || old.ID != cm.ID {
					vw.ix.replyDraft = "" // a reply to another is begun anew
				}
				r := cm
				vw.ix.replyTo, vw.ix.replyRoot, vw.ix.replyJump = &r, root, true
			}
		}
	})
}

// commentAction is a muted icon in the row under a comment, with a count
// after it when n is not empty.
func commentAction(c *ui.Context, key string, icon *ui.SVG, n, label string) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key(key)).Row().Height(28).Padding(0, 6).Gap(5).Radius(pillRadius).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).FocusRing(false).Label(label).Tooltip(label)
	col := t.TextMuted
	if b.Hovered() {
		col = t.Text
		b.Background(ui.RGBA(255, 255, 255, 0.06))
	}
	return b.TextColor(col).Children(func() {
		ui.Icon(c, icon).Size(17, 17)
		if n != "" {
			ui.Text(c, n).FontSize(cmSmall).FontFeatures("tnum").TextColor(col)
		}
	})
}

// metaButton is a faint icon beside the reply being written, with a count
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
			ui.Text(c, n).FontSize(12).FontFeatures("tnum").TextColor(col)
		}
	})
}

// threadActions is the quiet line under a comment's replies, MyDouyin's:
// 展开 N 条回复 or 展开更多. Opened, a thread does not fold again.
func (vw *videoWindow) threadActions(c *ui.Context, cm vod.Comment, th *replyThread, more bool, rows, k int) {
	// Keyed by the rows above it: they grown, it comes in anew under them,
	// the line coming down to it last.
	key := fmt.Sprint("thread-", cm.ID, "-", rows)
	open := th != nil && th.open
	row := ui.Row(c.Key(key)).Padding(8, cmPadX, cmPadY-4, cmReplyIndent).Gap(16).AlignItems(ui.Center)
	// It comes in anew only after rows that did: the line comes down to it.
	grow, _, shown := vw.lineGrowth(c, row, key, open && k > 0 && !vw.lineSeen(key), k, [2]bool{})
	row.Draw(func(p *ui.Painter, r ui.Rect) {
		head, _ := linePaths(r, cmPadX+cmAvatar/2, r.Y, lineEnd, r.Y+8+(r.H-8-(cmPadY-4))/2, cmReplyIndent)
		strokeGrown(p, head, nil, grow, 0)
	}).Children(func() {
		// Its words come in as the line reaches them; the line grows.
		ui.Row(c.Key("in")).Gap(16).AlignItems(ui.Center).Opacity(shown).Children(func() { vw.threadLinks(c, cm, th, more) })
	})
}

// threadLinks are the ways on under a thread's replies: 展开, or what
// stops them, its reading or its check.
func (vw *videoWindow) threadLinks(c *ui.Context, cm vod.Comment, th *replyThread, more bool) {
	cl := &vw.comments
	func() {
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
		case open:
			if note, n := th.nextBatch(cm.ReplyCount); note != "" && threadLink(c, "more", note, nil, note).Clicked() {
				th.limit = n
				// n counts replies to the comment, not the replies among
				// others under them: read on while too few of those are in.
				if n > countTops(th.items) {
					vw.loadReplies(cm.ID)
				}
			}
		case more:
			note := fmt.Sprintf("展开 %d 条回复", cm.ReplyCount-int64(len(cm.Replies)))
			if len(cm.Replies) == 0 {
				note = fmt.Sprintf("展开 %d 条回复", cm.ReplyCount)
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
				if !th.started {
					vw.loadReplies(cm.ID)
				}
			}
		}
	}()
}

// threadLink is a muted way on in a thread: its words 13/600, or an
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
			// The check comes up only for replies still open where the
			// comments show: not for a video swiped past.
			if err != nil && th.open && vw.commentsShow() && vw.app.autoVerify(vw.st, err, th.verified, func(verr error) {
				vw.win.Update(func() { // the check ends over the browser
					if gen != cl.gen {
						return
					}
					th.loading = false
					if verr != nil {
						th.err = err
						return
					}
					th.verified = true
					vw.loadReplies(id)
				})
			}) {
				return // still loading meanwhile
			}
			th.loading = false
			if err != nil {
				th.err = err
				return
			}
			th.started, th.verified = true, false
			th.items = append(th.items, cp.Comments...)
			th.next = cp.Next
			if th.open && th.next != "" && (len(cp.Comments) == 0 || countTops(th.items) < th.limit) {
				vw.loadReplies(id) // the batch asked runs past what was read
			}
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
			if err != nil && vw.commentsShow() && vw.app.autoVerify(vw.st, err, cl.verified, func(verr error) {
				vw.win.Update(func() { // the check ends over the browser
					if gen != cl.gen {
						return
					}
					cl.loading = false
					if verr != nil {
						cl.started, cl.err, cl.next = true, err, ""
						return
					}
					cl.verified = true
					vw.loadComments()
				})
			}) {
				return // still loading meanwhile
			}
			cl.loading, cl.started = false, true
			if err != nil {
				cl.err, cl.next = err, ""
				return
			}
			cl.verified = false
			cl.items = append(cl.items, cp.Comments...)
			cl.next, cl.total, cl.limited = cp.Next, cp.Total, cp.Limited
		})
	}()
}

// commentsShow tells whether the window shows its comments now: its side
// panel open on 评论.
func (vw *videoWindow) commentsShow() bool {
	return vw.sidebar && vw.side == 2 && vw.author == nil && vw.video.LiveRoom == ""
}

// commentsNeedPage tells whether st's page is kept though idle: while its
// comments show to someone signed in, their replies and the reads Douyin
// holds back go through the page that passed its check. Let go, the next
// read would make one anew that has not, which Douyin holds back again,
// and asked so a few times it brings up its captcha (MyDouyin #645).
func (a *App) commentsNeedPage(st *vodState) bool {
	if st.auth == nil {
		return false
	}
	if _, ok := st.auth.Account(); !ok {
		return false
	}
	for _, vw := range a.videos {
		if vw.st == st && vw.commentsShow() {
			return true
		}
	}
	for _, sw := range []*swipePane{st.swipe, st.swipeWin} {
		if sw != nil && sw.vw != nil && sw.vw.commentsShow() {
			return true
		}
	}
	return false
}
