package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// What a signed-in account does to a video: like, coins, favorites,
// following its author, comments and danmaku. Each shows only for a
// platform whose Provider has that action (vod.Liker, vod.Coiner…).

type interactState struct {
	rel         *vod.Relation
	relTarget   vod.Target
	relBusy     bool
	folders     []vod.Folder
	foldersOpen bool
	draft       string // the comment being written at the foot
	replyDraft  string // the reply being written to replyTo, apart from draft
	replyTo     *vod.Comment
	sending     *struct{} // the comment on its way, till it is answered
	replyRoot   string    // the comment replyTo is in, which a reply goes under
	replyJump   bool      // replyTo was just chosen: its field scrolls into view
	dmDraft     string
	emoteOpen   bool       // the emoji picker by the comment field is open
	input       emoteInput // the comment field, its emoji as pictures
	notice      string
	held        string // the actionButton held till it gave its hold, till let go
	coin        coinSheet
	noticeAt    time.Time
}

// capability is the platform's Provider as T, if it has that action.
func capability[T any](vw *videoWindow) (T, bool) {
	x, ok := vw.st.p.(T)
	return x, ok
}

// hasActions says whether the platform has any action the 简介 lists.
func (vw *videoWindow) hasActions() bool {
	p := vw.st.p
	_, l := p.(vod.Liker)
	_, c := p.(vod.Coiner)
	_, f := p.(vod.Folderer)
	_, s := p.(vod.Saver)
	_, w := p.(vod.Follower)
	return l || c || f || s || w
}

func (vw *videoWindow) signedIn() bool {
	if vw.st.auth == nil {
		return false
	}
	_, ok := vw.st.auth.Account()
	return ok
}

// target is what the window plays: the video, and the part playing.
func (vw *videoWindow) target() vod.Target {
	return vod.Target{VideoID: vw.video.ID, PartID: vw.partID()}
}

// say shows a short message over the picture.
func (vw *videoWindow) say(s string) {
	vw.ix.notice, vw.ix.noticeAt = s, time.Now()
}

func (vw *videoWindow) sayErr(what string, err error) {
	if errors.Is(err, vod.ErrLoginRequired) {
		vw.say("请先在主窗口登录" + vw.st.p.Name())
		return
	}
	vw.say(what + "失败：" + humanErr(err))
}

// act runs fn off the main thread and then done on it.
func (vw *videoWindow) act(fn func(ctx context.Context) error, done func(err error)) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := fn(ctx)
		if vw.post != nil {
			vw.post(func() { done(err) })
			return
		}
		vw.win.Update(func() { done(err) })
	}()
}

// update runs f on the main thread.
func (vw *videoWindow) update(f func()) {
	if vw.post != nil {
		vw.post(f)
		return
	}
	vw.win.Update(f)
}

// loadRelation reads what the account did to the target, once per target.
func (vw *videoWindow) loadRelation() {
	ix := &vw.ix
	in, ok := capability[vod.Relator](vw)
	t := vw.target()
	if !ok {
		if ix.rel == nil || ix.relTarget != t { // nothing to read: the buttons start off
			ix.rel, ix.relTarget = &vod.Relation{}, t
		}
		return
	}
	if !vw.signedIn() || ix.relBusy || ix.rel != nil && ix.relTarget == t || t.PartID == "" {
		return
	}
	ix.relBusy = true
	var rel vod.Relation
	vw.act(func(ctx context.Context) (err error) {
		rel, err = in.Relation(ctx, t)
		return err
	}, func(err error) {
		ix.relBusy = false
		ix.relTarget = t
		if err == nil {
			ix.rel = &rel
		} else {
			ix.rel = &vod.Relation{}
		}
	})
}

// The icons of the row of actions; one done shows its pill in near white.
var (
	iconLike      = svgIcon(`<path d="M7.5 10.5v9H5a1.5 1.5 0 0 1-1.5-1.5v-6A1.5 1.5 0 0 1 5 10.5z"/><path d="M7.5 10.5l3.6-6.3a1.6 1.6 0 0 1 2.9 1.1l-.7 3.7h5a1.8 1.8 0 0 1 1.8 2.1l-1.2 6.6a2 2 0 0 1-2 1.8H7.5"/>`)
	iconFav       = svgIcon(`<path d="M12 3.6l2.6 5.3 5.8.8-4.2 4.1 1 5.8-5.2-2.7-5.2 2.7 1-5.8-4.2-4.1 5.8-.8z"/>`)
	iconFollow    = svgIcon(`<circle cx="10" cy="8.5" r="3.5"/><path d="M3.5 19.5a6.5 6.5 0 0 1 11-4.7"/><path d="M18.5 14v6M15.5 17h6"/>`)
	iconFollowing = svgIcon(`<circle cx="10" cy="8.5" r="3.5"/><path d="M3.5 19.5a6.5 6.5 0 0 1 11-4.7"/><path d="M15.5 17.5l2 2 4-4"/>`)
	iconCoin      = svgIcon(`<circle cx="12" cy="12" r="8.5"/><path d="M8.8 9.2h6.4M12 9.2v7M9.3 12.6h5.4"/>`)
	iconShare     = svgIcon(`<path d="M14 5.5l6 5.5-6 5.5"/><path d="M20 11h-9a6 6 0 0 0-6 6v1.5"/>`)
)

// actionBar is the row of 点赞 投币 收藏 分享, of what the platform has,
// after Bili.Copilot's: equal columns, each a round icon over its count.
// What the account did shows its circle in near white. Holding 点赞 a
// moment gives 一键三连, as Bilibili's own does; signed out, a press opens
// the sign-in.
func (vw *videoWindow) actionBar(c *ui.Context) {
	if !vw.hasActions() {
		return
	}
	ix := &vw.ix
	signed := vw.signedIn()
	if signed {
		vw.loadRelation()
	}
	ready := signed && ix.rel != nil && ix.relTarget == vw.target()
	rel := ix.rel
	if !ready {
		rel = &vod.Relation{} // the buttons show, off, till it is read
	}
	var s vod.Stats
	if vw.detail != nil {
		s = vw.detail.Stats
	}
	needLogin := func() bool {
		if signed {
			return false
		}
		if vw.st.auth != nil {
			vw.app.openLogin(vw.st)
			vw.app.win.Focus()
		}
		vw.say("登录" + vw.st.p.Name() + "后可以点赞、投币和收藏")
		return true
	}
	target := ix.relTarget
	ui.Row(c.Key("actions")).Children(func() {
		if _, ok := capability[vod.Liker](vw); ok {
			coiner, triple := capability[vod.Coiner](vw)
			tip := "点赞"
			switch {
			case rel.Liked:
				tip = "取消点赞"
			case triple:
				tip = "点赞（长按一键三连）"
			}
			clicked, held := vw.actionButton(c, "act-like", iconLike, tip, countOr(s.Likes, "点赞"), rel.Liked, triple)
			switch {
			case held && !needLogin() && ready:
				var r vod.Relation
				vw.act(func(ctx context.Context) (err error) {
					r, err = coiner.Triple(ctx, target)
					return err
				}, func(err error) {
					if err != nil {
						vw.sayErr("三连", err)
						return
					}
					r.Following = rel.Following
					*rel = r
					vw.say("三连成功")
				})
			case clicked && !needLogin() && ready:
				vw.toggleLike(rel)
			}
		}
		if _, ok := capability[vod.Coiner](vw); ok {
			tip := "投币"
			if rel.Coins > 0 {
				tip = fmt.Sprintf("已投 %d 币", rel.Coins)
			}
			if clicked, _ := vw.actionButton(c, "act-coin", iconCoin, tip, countOr(s.Coins, "投币"), rel.Coins > 0, false); clicked && !needLogin() && ready {
				if rel.Coins >= 2 {
					vw.say("这个视频已经投满 2 枚硬币了")
				} else {
					vw.openCoins(rel)
				}
			}
		}
		fav := "收藏"
		if rel.Favorited {
			fav = "已收藏"
		}
		if in, ok := capability[vod.Folderer](vw); ok {
			if clicked, _ := vw.actionButton(c, "act-fav", iconFav, fav, countOr(s.Favorites, "收藏"), rel.Favorited, false); clicked && !needLogin() && ready {
				ix.foldersOpen = !ix.foldersOpen
				if ix.foldersOpen {
					ix.folders = nil
					var fs []vod.Folder
					vw.act(func(ctx context.Context) (err error) {
						fs, err = in.Folders(ctx, target)
						return err
					}, func(err error) {
						if err != nil {
							vw.sayErr("读取收藏夹", err)
							ix.foldersOpen = false
							return
						}
						ix.folders = fs
					})
				}
			}
		} else if in, ok := capability[vod.Saver](vw); ok {
			if clicked, _ := vw.actionButton(c, "act-fav", iconFav, fav, countOr(s.Favorites, "收藏"), rel.Favorited, false); clicked && !needLogin() && ready {
				want := !rel.Favorited
				vw.act(func(ctx context.Context) error { return in.Save(ctx, target, want) }, func(err error) {
					if err != nil {
						vw.sayErr("收藏", err)
						return
					}
					rel.Favorited = want
					vw.bump(&vw.detail, func(s *vod.Stats) *int64 { return &s.Favorites }, want)
				})
			}
		}
		if u := shareURL(vw.st.p.ID(), vw.video.ID); u != "" {
			if clicked, _ := vw.actionButton(c, "act-share", iconShare, "分享：复制链接", countOr(s.Shares, "分享"), false, false); clicked {
				mygo.Clipboard.WriteText(u)
				vw.say("链接已复制")
			}
		}
	})
	if in, ok := capability[vod.Folderer](vw); ok && ix.foldersOpen && ready {
		vw.foldersView(c, in, target, rel)
	}
}

// holdTime is how long 点赞 is held for 一键三连.
const holdTime = 800 * time.Millisecond

// actionButton is one column of the actionBar: a round icon over under,
// its circle near white when done (Bilibili's pink in a Bilibili window). With hold, holding it fills its circle
// from the foot, and it reports held once full; the click its release
// then makes is not reported.
func (vw *videoWindow) actionButton(c *ui.Context, key string, icon *ui.SVG, label, under string, done, hold bool) (clicked, held bool) {
	t := c.Theme()
	b := playerButton(c.Key(key)).Column().Grow(1).Basis(0).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Label(label).Tooltip(label)
	pressed := b.Pressed()
	clicked = b.Clicked()
	fill := float32(0)
	if hold {
		want, d := float32(0), 160*time.Millisecond
		if pressed {
			want, d = 1, holdTime
		}
		fill = b.AnimateTo("hold", want, ui.Animation{Duration: d})
		switch {
		case pressed && fill >= 0.99 && vw.ix.held != key:
			vw.ix.held, held = key, true
		case !pressed && vw.ix.held == key:
			vw.ix.held, clicked = "", false // the release of a hold
		}
	}
	accent, onAccent := accentFill(t).rest, t.AccentText
	if vw.st != nil && vw.st.p.ID() == "bilibili" {
		accent, onAccent = accentFill(themeFor("bilibili")).rest, colOnMedia
	}
	bg, fg := t.Surface, t.Text
	switch {
	case done:
		bg, fg = accent, onAccent
	case pressed:
		bg = t.SurfacePressed
	case b.Hovered():
		bg = t.SurfaceHover
	}
	bg = b.AnimateColor("bg", bg, ui.Animation{Duration: 140 * time.Millisecond})
	b.Children(func() {
		const size = 44
		ui.Box(c).Size(size, size).Radius(size / 2).Clip().Background(bg).TextColor(fg).Center().Children(func() {
			if fill > 0.01 {
				ui.Box(c).Absolute().Left(0).Right(0).Bottom(0).Height(size * fill).Background(accent.Alpha(0.32)).IgnoreInput(true)
			}
			pressedIcon(c, b, icon, 20)
		})
		col, weight := t.TextMuted, 400
		if done {
			col, weight = t.Text, 700
		}
		ui.Text(c, under).FontSize(12).FontWeight(weight).FontFeatures("tnum").TextColor(col).SingleLine()
	})
	return clicked, held
}

// followButton follows author, or stops: a near white + till they are
// followed, then a charcoal check. Signed out it opens the sign-in.
func (vw *videoWindow) followButton(c *ui.Context, author vod.Author) {
	in, ok := capability[vod.Follower](vw)
	if !ok || author.ID == "" {
		return
	}
	ix := &vw.ix
	signed := vw.signedIn()
	ready := signed && ix.rel != nil && ix.relTarget == vw.target()
	following := ready && ix.rel.Following
	icon, label := iconFollow, "关注作者"
	if following {
		icon, label = iconFollowing, "已关注（点击取消）"
	}
	if !iconPill(c.Key("follow"), icon, label, !following).Clicked() {
		return
	}
	if !signed {
		if vw.st.auth != nil {
			vw.app.openLogin(vw.st)
			vw.app.win.Focus()
		}
		vw.say("登录" + vw.st.p.Name() + "后可以关注作者")
		return
	}
	if !ready {
		return
	}
	rel, want, id := ix.rel, !following, author.ID
	vw.act(func(ctx context.Context) error { return in.Follow(ctx, id, want) }, func(err error) {
		if err != nil {
			vw.sayErr("关注", err)
			return
		}
		rel.Following = want
		vw.followed(id, want)
		if want {
			vw.say("已关注")
		}
	})
}

// foldersView lists the account's folders, each checked if it holds the
// video; 确定 saves what changed.
func (vw *videoWindow) foldersView(c *ui.Context, in vod.Folderer, target vod.Target, rel *vod.Relation) {
	t := c.Theme()
	ix := &vw.ix
	ui.Column(c.Key("folders")).Gap(4).Padding(10).Radius(8).Background(t.Surface).Children(func() {
		if ix.folders == nil {
			ui.Spinner(c)
			return
		}
		for i := range ix.folders {
			f := &ix.folders[i]
			ui.Checkbox(c.Key("folder-"+f.ID), &f.Contains, fmt.Sprintf("%s（%d）", f.Title, f.Count))
		}
		if iconPill(c.Key("folders-save"), iconConfirm, "确定", true).Clicked() {
			var add, remove []string
			for _, f := range ix.folders {
				if f.Contains {
					add = append(add, f.ID)
				} else {
					remove = append(remove, f.ID)
				}
			}
			vw.act(func(ctx context.Context) error { return in.SetFolders(ctx, target, add, remove) }, func(err error) {
				if err != nil {
					vw.sayErr("收藏", err)
					return
				}
				rel.Favorited = len(add) > 0
				ix.foldersOpen = false
				vw.say("收藏已更新")
			})
		}
	})
}

// composer writes a comment under the comments. Replying, its field is
// not here: it flies to under the comment answered (replyComposer).
func (vw *videoWindow) composer(c *ui.Context) {
	in, ok := capability[vod.Commenter](vw)
	if !ok {
		return
	}
	t := c.Theme()
	if vw.signedIn() && vw.ix.replyTo != nil {
		return
	}
	ui.Box(c).Height(1).Shrink(0).Background(veil(c, 0.06))
	ui.Column(c.Key("composer")).Shrink(0).Padding(8, 12, 12, 12).Gap(6).Children(func() {
		if !vw.signedIn() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "登录后发表评论").FontSize(12).TextColor(t.TextMuted).Grow(1)
				if vw.st.auth != nil && iconPill(c.Key("comment-login"), iconLogin, "去登录", true).Clicked() {
					vw.app.openLogin(vw.st)
				}
			})
			return
		}
		vw.commentField(c, in)
	})
}

// replyComposer is the field of a reply, under the comment it answers,
// flown there from the foot of the comments; Esc or its × sends it back.
func (vw *videoWindow) replyComposer(c *ui.Context) {
	in, ok := capability[vod.Commenter](vw)
	if !ok {
		return
	}
	ix := &vw.ix
	box := ui.Column(c.Key("reply-composer"))
	if ix.replyJump {
		// Just opened: the field shows whole, where the list was scrolled.
		ix.replyJump = false
		box.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollNearest})
	}
	box.OnShortcut(0, ui.KeyEscape, func() { ix.replyTo, ix.replyRoot = nil, "" })
	box.Children(func() { vw.commentField(c, in) })
}

// composerMatch is the identity the comment field keeps between the foot
// of the comments and the comment it answers, so that it flies between.
type composerMatch struct{}

// commentField is the field a comment or a reply is written in, and its
// send button; replying, a × beside them stops.
func (vw *videoWindow) commentField(c *ui.Context, in vod.Commenter) {
	t := c.Theme()
	ix := &vw.ix
	row := ui.Row(c.Key("compose-row")).Height(cmFieldH).Gap(4).Padding(5, 6, 5, 10).Radius(10).Background(t.Surface).AlignItems(ui.Center).
		Transition(ui.ElementTransition{Animation: &ui.Snappy, Match: composerMatch{}, Fly: true})
	row.Children(func() {
		hint := "善语结善缘，恶言伤人心"
		if r := ix.replyTo; r != nil {
			hint = "回复 @" + r.Author.Name
		}
		// A reply is written apart from the comment at the foot: what was
		// begun there neither goes with the field to a reply nor is lost.
		draft := &ix.draft
		if ix.replyTo != nil {
			draft = &ix.replyDraft
		}
		ce, emoji := capability[vod.CommentEmoter](vw)
		var panel *emotePanel
		if emoji {
			panel = emotePanelFor("comment/" + vw.st.p.ID())
		}
		// Its emoji drawn as pictures (emoteInput), as the platform's box does.
		field, submitted := ix.input.view(c, "comment-draft", draft, panel.pictures(), emoteFieldStyle{
			label: "评论内容", placeholder: hint, size: 13, ink: t.Text, faint: inksOf(c).faint, autoFocus: ix.replyTo != nil,
		})
		field.Grow(1).Shrink(1).MinWidth(0).Height(emoteLine(13))
		if emoji {
			btn := metaButton(c, "comment-emote", iconEmote, "", "表情")
			if btn.Clicked() {
				ix.emoteOpen = !ix.emoteOpen
				if ix.emoteOpen {
					panel.want(commentEmoteFetch(ce), vw.update)
				}
			}
			emotePicker(c, "comment-emote-panel", btn, &ix.emoteOpen, panel, func(e emoteItem) { ix.input.insert(e, draft) })
		}
		if ix.replyTo != nil && metaButton(c, "reply-cancel", iconClear, "", "取消回复").Clicked() {
			ix.replyTo, ix.replyRoot = nil, ""
		}
		empty := strings.TrimSpace(*draft) == ""
		ready := !empty && ix.sending == nil // one comment on its way at a time
		send := playerButton(c.Key("comment-send")).Size(30, 30).Radius(8).Center().Cursor(ui.CursorPointer).Label("发送").Tooltip("发送").Disabled(!ready).DimDisabled(false)
		fg, bg := inksOf(c).faint, ui.Transparent
		if ready {
			fg, bg = t.AccentText, accentFill(t).rest
			if send.Hovered() {
				bg = accentFill(t).hover
			}
		}
		send.Background(bg).TextColor(fg).Children(func() { ui.Icon(c, iconSend).Size(16, 16) })
		if (send.Clicked() || submitted) && ready {
			sc := sentComment{text: strings.TrimSpace(*draft), target: vw.target(), answering: ix.replyTo, token: new(struct{})}
			ix.sending = sc.token
			var parent string
			if r := ix.replyTo; r != nil {
				sc.root, parent = ix.replyRoot, r.ID
				if sc.root == "" {
					sc.root = r.ID
				}
			}
			var posted vod.Comment
			vw.act(func(ctx context.Context) (err error) {
				posted, err = in.PostComment(ctx, sc.target, sc.root, parent, sc.text)
				return err
			}, func(err error) {
				if posted.Emotes == nil { // drawn as the platform will, its emoji as pictures
					posted.Emotes = emotePanels["comment/"+vw.st.p.ID()].emotesIn(posted.Content)
				}
				vw.commentSent(sc, posted, err)
			})
		}
	})
}

// sentComment is a comment on its way: its words, the video, the comment
// it answers (nil for one at the foot) under root, and the token it holds
// interactState.sending by.
type sentComment struct {
	text, root string
	target     vod.Target
	answering  *vod.Comment
	token      *struct{}
}

// commentSent takes the platform's answer to sc: posted, or err.
func (vw *videoWindow) commentSent(sc sentComment, posted vod.Comment, err error) {
	ix := &vw.ix
	// Answered for the comments the window shows still: swiped on, they
	// are another video's, and what is written there is left as it is.
	mine := ix.sending == sc.token
	if mine {
		ix.sending = nil
	}
	if err != nil {
		vw.sayErr("评论", err)
		return
	}
	if mine {
		// What was sent goes from where it was written, and the field of
		// the reply back to the foot, unless written on or turned to
		// another meanwhile.
		if sc.answering == nil && strings.TrimSpace(ix.draft) == sc.text {
			ix.draft = ""
		}
		if sc.answering != nil && ix.replyTo == sc.answering {
			if strings.TrimSpace(ix.replyDraft) == sc.text {
				ix.replyDraft = ""
			}
			ix.replyTo, ix.replyRoot = nil, ""
		}
	}
	if a := sc.answering; a != nil && a.ID != sc.root {
		if posted.ParentID == "" {
			posted.ParentID = a.ID // shown in the talk it answers
		}
		// The talk opens, so the reply shows, not folded away in it.
		if th := vw.comments.threads[sc.root]; th != nil {
			if vw.comments.branches == nil {
				vw.comments.branches = map[string]int{}
			}
			vw.comments.branches[topOf(th.items, a.ID)] = len(th.items) // all of it, the reply last
		}
	}
	cl := &vw.comments
	switch {
	case posted.ID == "" || cl.target != sc.target:
	case sc.root == "":
		cl.items = append([]vod.Comment{posted}, cl.items...)
	case cl.threads[sc.root] != nil && cl.threads[sc.root].started:
		th := cl.threads[sc.root]
		th.items = append(th.items, posted)
	}
	vw.say("评论已发送")
}

// danmakuInput sends a danmaku at the picture's position. It reports
// whether one is being typed.
func (vw *videoWindow) danmakuInput(c *ui.Context) (typing bool) {
	in, ok := capability[vod.DanmakuSender](vw)
	if !ok || !vw.signedIn() || vw.player == nil {
		return false
	}
	ix := &vw.ix
	field := barDanmakuField(c, &ix.dmDraft)
	typing = field.Focused() || ix.dmDraft != ""
	if !field.Submitted() {
		return typing
	}
	text := strings.TrimSpace(ix.dmDraft)
	if text == "" {
		return typing
	}
	target, at := vw.target(), vw.player.Position()
	var sent vod.Danmaku
	vw.act(func(ctx context.Context) (err error) {
		sent, err = in.SendDanmaku(ctx, target, at, text)
		return err
	}, func(err error) {
		if err != nil {
			vw.sayErr("发弹幕", err)
			return
		}
		ix.dmDraft = ""
		if vw.danmaku != nil && vw.target() == target {
			vw.danmaku.add(sent)
		}
	})
	return typing
}

// noticeView shows the last message for a few seconds.
func (vw *videoWindow) noticeView(c *ui.Context) {
	ix := &vw.ix
	if ix.notice == "" {
		return
	}
	left := 3*time.Second - c.Now().Sub(ix.noticeAt)
	if left <= 0 {
		ix.notice = ""
		return
	}
	c.After(left)
	ui.Text(c.Key("notice"), ix.notice).TextColor(ui.RGB(255, 255, 255)).Padding(8, 14).Radius(8).
		Background(colScrim).Absolute().Top(72).ZIndex(20)
}

// add shows a danmaku just sent, at once.
func (d *danmakuLayer) add(dm vod.Danmaku) {
	d.mine[dm] = true
	i := int(dm.At / d.p.DanmakuSegmentLength())
	seg := append(d.segs[i], dm)
	sort.Slice(seg, func(a, b int) bool { return seg[a].At < seg[b].At })
	d.segs[i], d.dups[i] = seg, repeats(seg) // the marks follow the danmaku they are of
}
