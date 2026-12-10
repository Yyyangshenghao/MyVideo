package app

import (
	"context"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// The action rail of a swiping platform's player (Douyin's), after
// Douyin's own: down the right of the picture, the author's avatar with a
// red + to follow, then 点赞, 评论, 收藏 and 分享, each a large filled icon
// over its count. It stays while the controls come and go.

var (
	colDYRed  = ui.Hex("#FE2C55") // a liked heart and the + to follow, as Douyin's
	colDYStar = ui.Hex("#FFC300") // a saved star

	railShadow  = ui.RGBA(0, 0, 0, 0.55)
	railDisc    = ui.RGBA(0, 0, 0, 0.28) // under each icon of the rail
	railDiscHot = ui.RGBA(0, 0, 0, 0.42)
)

const railDiscD = 46

func filledIcon(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor">` + body + `</svg>`))
}

var (
	iconRailLike    = filledIcon(`<path d="M12 21.2l-1.45-1.3C5.4 15.24 2 12.17 2 8.4 2 5.32 4.42 2.9 7.5 2.9c1.74 0 3.41.81 4.5 2.09A6.03 6.03 0 0 1 16.5 2.9C19.58 2.9 22 5.32 22 8.4c0 3.77-3.4 6.84-8.55 11.5L12 21.2z"/>`)
	iconRailComment = filledIcon(`<path fill-rule="evenodd" d="M12 2.8C6.48 2.8 2 6.66 2 11.42c0 2.5 1.24 4.75 3.22 6.33-.2 1.2-.76 2.37-1.72 3.37 2.13.05 4.04-.66 5.42-1.69.98.27 2.02.41 3.08.41 5.52 0 10-3.86 10-8.42S17.52 2.8 12 2.8zM7.6 11.5a1.3 1.3 0 1 0 2.6 0 1.3 1.3 0 1 0-2.6 0zm3.1 0a1.3 1.3 0 1 0 2.6 0 1.3 1.3 0 1 0-2.6 0zm3.1 0a1.3 1.3 0 1 0 2.6 0 1.3 1.3 0 1 0-2.6 0z"/>`)
	iconRailStar    = filledIcon(`<path d="M12 2.6l2.9 6.08 6.6.8-4.88 4.56 1.26 6.56L12 17.36 6.12 20.6l1.26-6.56L2.5 9.48l6.6-.8L12 2.6z" stroke="currentColor" stroke-width="1.2" stroke-linejoin="round"/>`)
	iconRailShare   = filledIcon(`<path d="M13.6 8.3V3.6l8.4 7.8-8.4 7.8v-4.7c-5.6 0-9.4 1.8-12 5.6 1-5.6 4.3-10.8 12-11.8z"/>`)
	iconRailPlus    = svgIcon(`<path d="M12 7v10M7 12h10" stroke-width="2.6"/>`)
)

// railPop is how long a heart just liked stays swollen before springing back.
const railPop = 140 * time.Millisecond

// actionRail is the rail over the right of the picture.
func (vw *videoWindow) actionRail(c *ui.Context) {
	ix := &vw.ix
	d := vw.detail
	signed := vw.signedIn()
	if signed {
		vw.loadRelation()
	}
	rel := ix.rel
	if !signed || rel == nil {
		rel = &vod.Relation{}
	}
	ready := signed && ix.rel != nil && ix.relTarget == vw.target()
	var stats vod.Stats
	author := vw.video.Author
	if d != nil {
		stats = d.Stats
		if d.Author.ID != "" {
			author = d.Author
		}
	}
	// needLogin opens the sign-in when the account is not in, and says so.
	needLogin := func() bool {
		if signed {
			return false
		}
		if vw.st.auth != nil {
			vw.app.openLogin(vw.st)
		}
		vw.say("登录" + vw.st.p.Name() + "后可以点赞、收藏和关注")
		return true
	}
	ui.Column(c.Key("rail")).Absolute().Right(12).Bottom(112).Width(64).Gap(14).AlignItems(ui.Center).Children(func() {
		vw.railAvatar(c, author, rel, ready, needLogin)

		if _, ok := capability[vod.Liker](vw); ok {
			col := colOnMedia
			if rel.Liked {
				col = colDYRed
			}
			pop := float32(1)
			if left := railPop - c.Now().Sub(ix.likedAt); left > 0 {
				pop = 1.3
				c.After(left)
			}
			if railButton(c, "rail-like", iconRailLike, "点赞", countOr(stats.Likes, "点赞"), col, pop).Clicked() && !needLogin() && ready {
				vw.toggleLike(rel)
			}
		}
		if railButton(c, "rail-comment", iconRailComment, "评论", countOr(stats.Comments, "评论"), colOnMedia, 1).Clicked() {
			if vw.sidebar && vw.side == 2 {
				vw.sidebar = false // 再点一次收起评论
			} else {
				vw.sidebar, vw.side = true, 2
			}
			vw.refocus = true
		}
		if in, ok := capability[vod.Saver](vw); ok {
			col := colOnMedia
			if rel.Favorited {
				col = colDYStar
			}
			if railButton(c, "rail-save", iconRailStar, "收藏", countOr(stats.Favorites, "收藏"), col, 1).Clicked() && !needLogin() && ready {
				want, target := !rel.Favorited, ix.relTarget
				vw.act(func(ctx context.Context) error { return in.Save(ctx, target, want) }, func(err error) {
					if err != nil {
						vw.sayErr("收藏", err)
						return
					}
					rel.Favorited = want
					vw.bump(&vw.detail, func(s *vod.Stats) *int64 { return &s.Favorites }, want)
					if want {
						vw.say("已收藏")
					}
				})
			}
		}
		if railButton(c, "rail-share", iconRailShare, "分享", countOr(stats.Shares, "分享"), colOnMedia, 1).Clicked() {
			if u := shareURL(vw.st.p.ID(), vw.video.ID); u != "" {
				mygo.Clipboard.WriteText(u)
				vw.say("链接已复制，去粘贴给朋友吧")
			}
		}
	})
}

// toggleLike likes the video, or takes the like back.
func (vw *videoWindow) toggleLike(rel *vod.Relation) {
	in, ok := capability[vod.Liker](vw)
	if !ok {
		return
	}
	ix := &vw.ix
	want, target := !rel.Liked, ix.relTarget
	if want {
		ix.likedAt = time.Now()
	}
	rel.Liked = want // at once, as Douyin's own heart does; back if it fails
	vw.bump(&vw.detail, func(s *vod.Stats) *int64 { return &s.Likes }, want)
	vw.act(func(ctx context.Context) error { return in.Like(ctx, target, want) }, func(err error) {
		if err != nil {
			rel.Liked = !want
			vw.bump(&vw.detail, func(s *vod.Stats) *int64 { return &s.Likes }, !want)
			vw.sayErr("点赞", err)
		}
	})
}

// bump counts one more, or one fewer, in what field picks of d's stats.
func (vw *videoWindow) bump(d **vod.Detail, field func(*vod.Stats) *int64, up bool) {
	if *d == nil {
		return
	}
	n := field(&(*d).Stats)
	if up {
		*n++
	} else if *n > 0 {
		*n--
	}
}

// railAvatar is the author's round avatar, ringed in white, with the red +
// that follows them under it until they are followed.
func (vw *videoWindow) railAvatar(c *ui.Context, author vod.Author, rel *vod.Relation, ready bool, needLogin func() bool) {
	ui.Box(c.Key("rail-author")).Size(52, 60).Shrink(0).Children(func() {
		a := ui.ButtonBase(c.Key("rail-avatar")).Absolute().Top(0).Left(2).Size(48, 48).Radius(24).Clip().
			Background(ui.RGBA(255, 255, 255, 0.18)).Border(1.5, colOnMedia).Shadow(0, 2, 8, 0, railShadow).Cursor(ui.CursorPointer).Label(author.Name).Tooltip(author.Name)
		a.Children(func() {
			if author.Avatar != "" {
				avatarImage(c, author.Avatar, 48)
			}
		})
		if a.Clicked() {
			vw.openAuthor(author)
		}
		in, ok := capability[vod.Follower](vw)
		if !ok || author.ID == "" || rel.Following {
			return
		}
		p := ui.ButtonBase(c.Key("rail-follow")).Absolute().Left(16).Top(38).Size(20, 20).Radius(10).Background(colDYRed).Border(1.5, colOnMedia).
			TextColor(colOnMedia).Center().Cursor(ui.CursorPointer).Label("关注").Tooltip("关注")
		p.Children(func() { ui.Icon(c, iconRailPlus).Size(14, 14) })
		if p.Clicked() && !needLogin() && ready {
			id := author.ID
			vw.act(func(ctx context.Context) error { return in.Follow(ctx, id, true) }, func(err error) {
				if err != nil {
					vw.sayErr("关注", err)
					return
				}
				rel.Following = true
				vw.say("已关注")
			})
		}
	})
}

// railButton is one action of the rail: its icon, colored col, on a dark
// see-through disc so that it reads on a white picture, over its count;
// pop swells the icon, as a heart just liked.
func railButton(c *ui.Context, key string, icon *ui.SVG, label, under string, col ui.Color, pop float32) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Column().Gap(5).AlignItems(ui.Center).Cursor(ui.CursorPointer).FocusRing(false).Label(label).Tooltip(label)
	press, disc := float32(1), railDisc
	switch {
	case b.Pressed():
		press, disc = 0.9, railDiscHot
	case b.Hovered():
		press, disc = 1.06, railDiscHot
	}
	s := b.AnimateTo("press", press, ui.Snappy)
	return b.Children(func() {
		d := ui.Box(c).Size(railDiscD, railDiscD).Radius(railDiscD/2).Center().Scale(s, s).
			Border(0.5, ui.RGBA(255, 255, 255, 0.1))
		d.Background(d.AnimateColor("disc", disc, ui.Animation{Duration: 140 * time.Millisecond}))
		d.Children(func() {
			ps := d.AnimateTo("pop", pop, ui.Snappy)
			ic := ui.Icon(c, icon).Size(26, 26).Scale(ps, ps)
			ic.TextColor(ic.AnimateColor("ink", col, ui.Animation{Duration: 160 * time.Millisecond}))
		})
		ui.Text(c, under).FontSize(12).FontWeight(700).FontFeatures("tnum").TextColor(colOnMedia).
			TextShadow(0, 1, 3, railShadow).SingleLine()
	})
}

// countOr is n as a count, or word while there is none to show.
func countOr(n int64, word string) string {
	if n <= 0 {
		return word
	}
	return count(n)
}

// shareURL is the page of video id on platform site, "" if unknown.
func shareURL(site, id string) string {
	switch site {
	case "douyin":
		return "https://www.douyin.com/video/" + id
	case "bilibili":
		return "https://www.bilibili.com/video/" + id
	}
	return ""
}
