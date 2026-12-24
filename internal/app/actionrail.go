package app

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// The action rail of a swiping platform's player (Douyin's), after
// MyDouyin's: down the right of the picture, the author's avatar ringed in
// white with a red + to follow, then 点赞, 评论, 收藏 and 分享, each a large
// filled icon over its count, a soft circle under the pointer. It comes and
// goes with the controls.

var (
	colDYRed  = ui.Hex("#FE2C55") // Douyin's red: a liked heart, the + to follow, the comments' tab
	colDYStar = ui.Hex("#FFB802") // a saved star

	// Bilibili's pink, only in a Bilibili window: what the account did
	// (点赞 投币 收藏), the coins, the side panel's tab and its links.
	colBiliPink        = ui.Hex("#FB7299")
	colBiliPinkHover   = ui.Hex("#FC8BAB")
	colBiliPinkPressed = ui.Hex("#E3628A")

	railShadow = ui.RGBA(0, 0, 0, 0.45)
	railHover  = ui.RGBA(128, 128, 128, 0.2) // the circle under an action in the pointer
)

func filledIcon(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor">` + body + `</svg>`))
}

var (
	iconRailLike    = filledIcon(`<path d="M12 21.2l-1.45-1.3C5.4 15.24 2 12.17 2 8.4 2 5.32 4.42 2.9 7.5 2.9c1.74 0 3.41.81 4.5 2.09A6.03 6.03 0 0 1 16.5 2.9C19.58 2.9 22 5.32 22 8.4c0 3.77-3.4 6.84-8.55 11.5L12 21.2z"/>`)
	iconRailComment = filledIcon(`<path fill-rule="evenodd" d="M12 2.8C6.48 2.8 2 6.66 2 11.42c0 2.5 1.24 4.75 3.22 6.33-.2 1.2-.76 2.37-1.72 3.37 2.13.05 4.04-.66 5.42-1.69.98.27 2.02.41 3.08.41 5.52 0 10-3.86 10-8.42S17.52 2.8 12 2.8zM7.6 11.5a1.3 1.3 0 1 0 2.6 0 1.3 1.3 0 1 0-2.6 0zm3.1 0a1.3 1.3 0 1 0 2.6 0 1.3 1.3 0 1 0-2.6 0zm3.1 0a1.3 1.3 0 1 0 2.6 0 1.3 1.3 0 1 0-2.6 0z"/>`)
	iconRailStar    = filledIcon(`<path d="M12 2.6l2.9 6.08 6.6.8-4.88 4.56 1.26 6.56L12 17.36 6.12 20.6l1.26-6.56L2.5 9.48l6.6-.8L12 2.6z" stroke="currentColor" stroke-width="1.2" stroke-linejoin="round"/>`)
	iconRailShare   = filledIcon(`<path d="M13.6 8.3V3.6l8.4 7.8-8.4 7.8v-4.7c-5.6 0-9.4 1.8-12 5.6 1-5.6 4.3-10.8 12-11.8z"/>`)
	iconRailPlus    = svgIcon(`<path d="M12 5v14M5 12h14" stroke-width="3"/>`)
)

// railLow is how far the rail is from the bottom of the stage: clear of the
// time that comes up over the progress under the pointer (seekBarTip),
// which reaches 96 up at the right end, under the rail.
const railLow = 112

// actionRail is the rail over the right of the picture; shown is whether
// the controls are, h the stage's height, a short one taking smaller icons.
// It reports whether the pointer is on it.
func (vw *videoWindow) actionRail(c *ui.Context, shown bool, h float32) bool {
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
	icon, gap := float32(34), float32(14)
	if h > 0 && h < 680 {
		icon, gap = 28, 8
	}
	low := float32(railLow)
	if h > 0 && h < 460 {
		low = captionLow // no room to spare over the avatar
	}
	col := ui.Column(c.Key("rail")).Absolute().Right(14).Bottom(low).Gap(gap).AlignItems(ui.Center).ZIndex(dmCatchZ + 2) // over the danmaku's catcher
	fadeRise(col, shown).Children(func() {
		vw.railAvatar(c, author, rel, ready, needLogin, icon+16)

		if _, ok := capability[vod.Liker](vw); ok {
			col, label := colOnMedia, "点赞"
			if rel.Liked {
				col, label = colDYRed, "取消点赞"
			}
			if railButton(c, "rail-like", iconRailLike, label, countOr(stats.Likes, "点赞"), col, icon).Clicked() && !needLogin() && ready {
				vw.toggleLike(rel)
			}
		}
		if railButton(c, "rail-comment", iconRailComment, "评论", countOr(stats.Comments, "评论"), colOnMedia, icon).Clicked() {
			if vw.sidebar && vw.side == 2 && vw.author == nil {
				vw.sidebar = false // 再点一次收起评论
			} else {
				vw.sidebar, vw.side, vw.author = true, 2, nil
			}
			vw.refocus = true
		}
		if in, ok := capability[vod.Saver](vw); ok {
			col, label := colOnMedia, "收藏"
			if rel.Favorited {
				col, label = colDYStar, "取消收藏"
			}
			if railButton(c, "rail-save", iconRailStar, label, countOr(stats.Favorites, "收藏"), col, icon).Clicked() && !needLogin() && ready {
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
		if railButton(c, "rail-share", iconRailShare, "分享：复制链接", countOr(stats.Shares, "分享"), colOnMedia, icon).Clicked() {
			if u := shareURL(vw.st.p.ID(), vw.video.ID); u != "" {
				mygo.Clipboard.WriteText(u)
				vw.say("链接已复制，去粘贴给朋友吧")
			}
		}
	})
	return shown && col.Hovered()
}

// toggleLike likes the video, or takes the like back.
func (vw *videoWindow) toggleLike(rel *vod.Relation) {
	in, ok := capability[vod.Liker](vw)
	if !ok {
		return
	}
	ix := &vw.ix
	want, target := !rel.Liked, ix.relTarget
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

// railAvatar is the author's round avatar, size wide, ringed in white,
// with the red + that follows them over its bottom until they are followed;
// while they are on air, marked so instead (onAirMark), a click still
// opening their page, where their avatar takes you to their room.
func (vw *videoWindow) railAvatar(c *ui.Context, author vod.Author, rel *vod.Relation, ready bool, needLogin func() bool, size float32) {
	vw.loadUploader(author)
	var pr *vod.Profile
	if u := vw.uploader; u != nil && u.ID == author.ID && vw.app.onAirRoom(vw.st.p.ID(), u) != "" {
		pr = u
	}
	in, ok := capability[vod.Follower](vw)
	canFollow := ok && author.ID != "" && !rel.Following && pr == nil
	h := size
	if canFollow || pr != nil {
		h += 10
	}
	ui.Box(c.Key("rail-author")).Size(size, h).Shrink(0).Margin(0, 0, 2, 0).Children(func() {
		tip := author.Name
		if pr != nil {
			tip = author.Name + " 正在直播，进入主页"
		}
		a := ui.ButtonBase(c.Key("rail-avatar")).Absolute().Top(0).Left(0).Size(size, size).Radius(size/2).Clip().
			Background(ui.RGBA(255, 255, 255, 0.18)).Border(2, colOnMedia).Center().FocusRing(false).Cursor(ui.CursorPointer).Label(tip).Tooltip(tip)
		if pr != nil {
			s := onAirBreath(c)
			a.Scale(s, s)
		}
		a.Children(func() {
			if !avatarImage(c, author.Avatar, size) {
				ui.Text(c, firstRune(author.Name)).FontSize(size * 0.4).FontWeight(700).TextColor(colOnMedia)
			}
		})
		if pr != nil {
			ui.Box(c).Absolute().Top(0).Left(0).Size(size, size).IgnoreInput(true).Children(func() { onAirMark(c, size) })
		}
		if a.Clicked() {
			vw.openAuthor(author)
		}
		if !canFollow {
			return
		}
		const badge = 22
		p := ui.ButtonBase(c.Key("rail-follow")).Absolute().Left((size-badge)/2).Bottom(0).Size(badge, badge).Radius(badge/2).
			Background(colDYRed).Border(1.5, colOnMedia).TextColor(colOnMedia).Center().FocusRing(false).Cursor(ui.CursorPointer).Label("关注作者").Tooltip("关注作者")
		p.Children(func() { pressedIcon(c, p, iconRailPlus, 12) })
		if p.Clicked() && !needLogin() && ready {
			id := author.ID
			vw.act(func(ctx context.Context) error { return in.Follow(ctx, id, true) }, func(err error) {
				if err != nil {
					vw.sayErr("关注", err)
					return
				}
				rel.Following = true
				vw.followed(id, true)
				vw.say("已关注")
			})
		}
	})
}

// railButton is one action of the rail: its icon, icon wide and colored
// col, in a circle that lights under the pointer, over its count, which a
// press takes too.
func railButton(c *ui.Context, key string, icon *ui.SVG, label, under string, col ui.Color, size float32) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Column().Gap(2).AlignItems(ui.Center).Cursor(ui.CursorPointer).FocusRing(false).Label(label).Tooltip(label)
	bg := ui.Transparent
	if b.Hovered() {
		bg = railHover
	}
	bg = b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond})
	return b.Children(func() {
		ui.Box(c).Size(size+16, size+16).Radius((size + 16) / 2).Center().Background(bg).Children(func() {
			ic := pressedIcon(c, b, icon, size)
			ic.TextColor(ic.AnimateColor("ink", col, ui.Animation{Duration: 160 * time.Millisecond}))
		})
		ui.Text(c, under).FontSize(14).FontWeight(600).FontFeatures("tnum").TextColor(ui.RGBA(255, 255, 255, 0.9)).
			TextShadow(0, 1, 3, railShadow).SingleLine()
	})
}

// pressedIcon is icon in b, size wide, giving a little while b is pressed:
// the icon, not b, so that a count under it stays.
func pressedIcon(c *ui.Context, b ui.Element, icon *ui.SVG, size float32) ui.Element {
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.88
	}
	return ui.Icon(c, icon).Size(size, size).AnimatePose(pose, ui.Snappy)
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
		if strings.HasPrefix(id, "ss") { // a season of 番剧 or 影视
			return "https://www.bilibili.com/bangumi/play/" + id
		}
		return "https://www.bilibili.com/video/" + id
	}
	return ""
}
