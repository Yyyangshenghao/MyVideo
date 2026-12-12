package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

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
	draft       string
	replyTo     *vod.Comment
	replyRoot   string // the comment replyTo is in, which a reply goes under
	dmDraft     string
	notice      string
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
		vw.win.Update(func() { done(err) })
	}()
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
	iconTriple    = svgIcon(`<path d="M13 3.5L5.5 13.5H12l-1 7 7.5-10H12z"/>`)
	iconFav       = svgIcon(`<path d="M12 3.6l2.6 5.3 5.8.8-4.2 4.1 1 5.8-5.2-2.7-5.2 2.7 1-5.8-4.2-4.1 5.8-.8z"/>`)
	iconFollow    = svgIcon(`<circle cx="10" cy="8.5" r="3.5"/><path d="M3.5 19.5a6.5 6.5 0 0 1 11-4.7"/><path d="M18.5 14v6M15.5 17h6"/>`)
	iconFollowing = svgIcon(`<circle cx="10" cy="8.5" r="3.5"/><path d="M3.5 19.5a6.5 6.5 0 0 1 11-4.7"/><path d="M15.5 17.5l2 2 4-4"/>`)
	iconCoins     = [2]*ui.SVG{
		svgIcon(`<circle cx="12" cy="12" r="8"/><path d="M11 9.5l1.5-1v7"/>`),
		svgIcon(`<circle cx="12" cy="12" r="8"/><path d="M9.8 10a2.2 2.2 0 0 1 4.4 0c0 1.6-4.4 3.3-4.4 5.5h4.4"/>`),
	}
)

// actions is the row of 点赞 投币 三连 收藏 关注, of what the platform has.
func (vw *videoWindow) actions(c *ui.Context) {
	if !vw.hasActions() {
		return
	}
	t := c.Theme()
	ix := &vw.ix
	if !vw.signedIn() {
		ui.Text(c, "登录后可以点赞、收藏和关注").FontSize(12).TextColor(t.TextMuted)
		return
	}
	vw.loadRelation()
	rel := ix.rel
	if rel == nil {
		ui.Spinner(c)
		return
	}
	target := ix.relTarget
	ui.Row(c).Wrap().Gap(6).Children(func() {
		if in, ok := capability[vod.Liker](vw); ok {
			like := "点赞"
			if rel.Liked {
				like = "已点赞"
			}
			if iconPill(c.Key("like"), iconLike, like, rel.Liked).Clicked() {
				want := !rel.Liked
				vw.act(func(ctx context.Context) error { return in.Like(ctx, target, want) }, func(err error) {
					if err != nil {
						vw.sayErr("点赞", err)
						return
					}
					rel.Liked = want
				})
			}
		}
		if in, ok := capability[vod.Coiner](vw); ok {
			for _, n := range []int{1, 2} {
				if iconPill(c.Key(fmt.Sprint("coin", n)), iconCoins[n-1], fmt.Sprintf("投 %d 币", n), false).Disabled(rel.Coins+n > 2).Clicked() {
					vw.act(func(ctx context.Context) error { return in.Coin(ctx, target, n) }, func(err error) {
						if err != nil {
							vw.sayErr("投币", err)
							return
						}
						rel.Coins += n
						rel.Liked = true
						vw.say(fmt.Sprintf("投了 %d 个币", n))
					})
				}
			}
			if iconPill(c.Key("triple"), iconTriple, "一键三连", false).Clicked() {
				var r vod.Relation
				vw.act(func(ctx context.Context) (err error) {
					r, err = in.Triple(ctx, target)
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
			}
		}
		fav := "收藏"
		if rel.Favorited {
			fav = "已收藏"
		}
		if in, ok := capability[vod.Folderer](vw); ok {
			if iconPill(c.Key("fav"), iconFav, fav, rel.Favorited).Clicked() {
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
			if iconPill(c.Key("fav"), iconFav, fav, rel.Favorited).Clicked() {
				want := !rel.Favorited
				vw.act(func(ctx context.Context) error { return in.Save(ctx, target, want) }, func(err error) {
					if err != nil {
						vw.sayErr("收藏", err)
						return
					}
					rel.Favorited = want
				})
			}
		}
		if in, ok := capability[vod.Follower](vw); ok && vw.detail != nil && vw.detail.Author.ID != "" {
			follow, followIcon := "关注作者", iconFollow
			if rel.Following {
				follow, followIcon = "已关注", iconFollowing
			}
			if iconPill(c.Key("follow"), followIcon, follow, rel.Following).Clicked() {
				want, author := !rel.Following, vw.detail.Author.ID
				vw.act(func(ctx context.Context) error { return in.Follow(ctx, author, want) }, func(err error) {
					if err != nil {
						vw.sayErr("关注", err)
						return
					}
					rel.Following = want
				})
			}
		}
	})
	if in, ok := capability[vod.Folderer](vw); ok && ix.foldersOpen {
		vw.foldersView(c, in, target, rel)
	}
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

// composer writes a comment, or a reply to the comment chosen.
func (vw *videoWindow) composer(c *ui.Context) {
	in, ok := capability[vod.Commenter](vw)
	if !ok {
		return
	}
	t := c.Theme()
	ix := &vw.ix
	ui.Box(c).Height(1).Shrink(0).Background(ui.RGBA(255, 255, 255, 0.06))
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
		if r := ix.replyTo; r != nil {
			ui.Row(c.Key("reply-bar")).Gap(6).Padding(2, 2, 2, 8).Radius(7).Background(ui.RGBA(255, 255, 255, 0.06)).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "回复 @"+r.Author.Name).FontSize(11.5).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Grow(1).Shrink(1).MinWidth(0)
				if metaButton(c, "reply-cancel", iconClear, "", "取消回复").Clicked() {
					ix.replyTo, ix.replyRoot = nil, ""
				}
			})
		}
		ui.Row(c.Key("compose-row")).Gap(4).Padding(5, 6, 5, 10).Radius(10).Background(ui.RGBA(255, 255, 255, 0.06)).AlignItems(ui.Center).Children(func() {
			hint := "善语结善缘，恶言伤人心"
			if r := ix.replyTo; r != nil {
				hint = "回复 @" + r.Author.Name
			}
			submitted := ui.TextInputBase(c.Key("comment-draft"), &ix.draft).Grow(1).Shrink(1).MinWidth(0).Height(28).
				FontSize(13).TextColor(t.Text).Placeholder(hint).PlaceholderColor(colFaint).Label("评论内容").Submitted()
			empty := strings.TrimSpace(ix.draft) == ""
			send := ui.ButtonBase(c.Key("comment-send")).Size(30, 30).Radius(8).Center().Cursor(ui.CursorPointer).Label("发送").Tooltip("发送").Disabled(empty).DimDisabled(false)
			fg, bg := colFaint, ui.Transparent
			if !empty {
				fg, bg = t.AccentText, t.Accent
				if send.Hovered() {
					bg = t.AccentHover
				}
			}
			send.Background(bg).TextColor(fg).Children(func() { ui.Icon(c, iconSend).Size(16, 16) })
			if (send.Clicked() || submitted) && !empty {
				text, target := strings.TrimSpace(ix.draft), vw.target()
				var root, parent string
				if r := ix.replyTo; r != nil {
					root, parent = ix.replyRoot, r.ID
					if root == "" {
						root = r.ID
					}
				}
				var posted vod.Comment
				vw.act(func(ctx context.Context) (err error) {
					posted, err = in.PostComment(ctx, target, root, parent, text)
					return err
				}, func(err error) {
					if err != nil {
						vw.sayErr("评论", err)
						return
					}
					ix.draft, ix.replyTo, ix.replyRoot = "", nil, ""
					cl := &vw.comments
					switch {
					case posted.ID == "" || cl.target != target:
					case root == "":
						cl.items = append([]vod.Comment{posted}, cl.items...)
					case cl.threads[root] != nil && cl.threads[root].started:
						th := cl.threads[root]
						th.items = append(th.items, posted)
					}
					vw.say("评论已发送")
				})
			}
		})
	})
}

// danmakuInput sends a danmaku at the picture's position. It reports
// whether one is being typed.
func (vw *videoWindow) danmakuInput(c *ui.Context) (typing bool) {
	in, ok := capability[vod.DanmakuSender](vw)
	if !ok || !vw.signedIn() || vw.player == nil {
		return false
	}
	ix := &vw.ix
	field := ui.TextInput(c.Key("dm-draft"), &ix.dmDraft).Placeholder("发个弹幕，回车发送").Width(180).
		Radius(pillRadius).PaddingX(14).Background(ui.RGBA(255, 255, 255, 0.12)).BorderColor(ui.Transparent)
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
	i := int(dm.At / d.p.DanmakuSegmentLength())
	seg := append(d.segs[i], dm)
	sort.Slice(seg, func(a, b int) bool { return seg[a].At < seg[b].At })
	d.segs[i] = seg
}
