package app

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	netimage "myvideo/internal/pics"
	"myvideo/internal/vod"
)

// openAuthor shows an uploader's page in the side panel, opening it; a
// second click on the same uploader, the panel showing them, closes it.
func (vw *videoWindow) openAuthor(author vod.Author) {
	if author.ID == "" {
		return
	}
	vw.refocus = true // keep ↑ ↓ for the swiping
	if ap := vw.author; ap != nil && ap.id == author.ID {
		vw.sidebar = !vw.sidebar
		return
	}
	vw.author, vw.authorPos = newAuthorPage(vw.st.p, author, vw.win.Update), ui.ScrollState{}
	vw.sidebar = true
}

// authorSide is an uploader's page in the side panel, after Douyin's app:
// their top photo under their avatar and name, their counts in a line,
// their note, a wide follow button, then 作品 and its count, which opens
// the choice of 最新 or 最热, over their videos edge to edge, read on as
// the panel scrolls to its end. Bilibili's is the same, its covers wide.
func (vw *videoWindow) authorSide(c *ui.Context, ap *authorPage) {
	t := c.Theme()
	ui.Row(c).Height(48).Shrink(0).Padding(0, 12).Gap(8).AlignItems(ui.Center).DragWindow().Children(func() {
		if backPill(c.Key("author-side-back"), "返回").Clicked() {
			vw.author = nil
		}
		ui.Spacer(c)
		if iconPill(c.Key("author-side-full"), iconOpenPage, "完整主页", false).Clicked() {
			vw.app.showAuthor(vw.st, ap.profile.Author)
		}
	})
	l := ap.videos
	if ap.sort == 1 {
		if hot := ap.hotList(vw.st.p); hot != nil {
			l = hot
		}
	}
	if p := &vw.authorPos; l.err == nil && (len(l.items) == 0 || p.MaxY-p.Y < 480) {
		loadVideosOn(vw.win.Update, l)
	}
	// What shows, and what a click plays on through: without the
	// platform's own 最热, the videos read so far, most liked first.
	items, plays := l.items, l
	if ap.sort == 1 && l == ap.videos {
		items = ap.likedFirst()
		plays = fixedList(items)
	}
	ui.Scroll(c.Key("author-side")).TrackScroll(&vw.authorPos).Grow(1).Children(func() {
		authorSideHead(c, ap, vw.app.onAirOpener(vw.st.p.ID(), ap.profile))
		ui.Column(c).Padding(14, 14, 0).Gap(14).Children(func() {
			authorSideCounts(c, ap)
			vw.authorFollow(c, ap)
		})
		vw.authorSideSort(c, ap)
		_, upright := vw.st.p.(vod.Swiper) // Douyin's videos stand
		per, ratio := 2, float32(16.0/9)
		if upright {
			per, ratio = 3, 3.0/4
		}
		ui.Column(c).Gap(2).Children(func() {
			for i := 0; i < len(items); i += per {
				ui.Row(c).Gap(2).AlignItems(ui.Start).Children(func() {
					for j := i; j < i+per; j++ {
						cell := ui.Column(c).Grow(1).Basis(0)
						if j < len(items) {
							cell.Children(func() { vw.authorSideCard(c, plays, items[j], ratio, !upright) })
						}
					}
				})
			}
		})
		ui.Column(c).Padding(12, 14, 16).AlignItems(ui.Center).Gap(8).Children(func() {
			switch {
			case l.err != nil:
				ui.Text(c, humanErr(l.err)).FontSize(12).TextColor(t.TextMuted).MaxLines(3)
				vw.app.retryButton(c, vw.st, "author-side", l.err, func() {
					vw.win.Update(func() { l.err = nil }) // redraw this window, not only the browser
				}, "重试")
			case l.loading || l.more():
				ui.Spinner(c)
			case len(l.items) == 0:
				ui.Text(c, "还没有作品").FontSize(12).TextColor(t.TextMuted)
			}
		})
	})
}

// authorSideHead is the uploader's top photo (or their avatar blurred)
// across the panel, shaded at its foot under their avatar and name; onAir
// takes you to their room while they are on air (nil when not).
func authorSideHead(c *ui.Context, ap *authorPage, onAir func()) {
	t := c.Theme()
	pr := ap.profile
	ui.Box(c).Height(128).Shrink(0).Clip().Background(t.Surface).Children(func() {
		switch {
		case pr.Banner != "":
			netPic(c, pr.Banner, netimage.Options{MaxSide: 800}).Fill().IgnoreInput(true)
		case pr.Avatar != "":
			netPic(c, pr.Avatar, netimage.Options{MaxSide: 192}).Absolute().Top(-60).Left(-60).Right(-60).Bottom(-60).
				Blur(40).Opacity(0.55).IgnoreInput(true)
		}
		foot := inksOf(c).panel
		if !t.Dark { // the name over it is white
			foot = ui.RGBA(0, 0, 0, 0.72)
		}
		ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).IgnoreInput(true).
			LinearGradient(ui.LinearGradient{From: ui.RGBA(0, 0, 0, 0.05), To: foot, Angle: 180, Start: 0.15, End: 1})
		ui.Row(c).Absolute().Left(14).Right(14).Bottom(10).Gap(12).AlignItems(ui.Center).Children(func() {
			onAirAvatar(c, "author-side-on-air", onAir, 64, func() {
				ui.Box(c).Size(64, 64).Radius(32).Shrink(0).Clip().Background(t.SurfaceHover).Border(2, ui.RGBA(255, 255, 255, 0.85)).Children(func() {
					avatarImage(c, pr.Avatar, 64)
				})
			})
			ui.Column(c).Grow(1).Shrink(1).Gap(3).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, pr.Name).FontSize(18).FontWeight(700).TextColor(colOnMedia).Shrink(1).SingleLine().Ellipsis("…")
					if pr.Level > 0 {
						ui.Text(c, fmt.Sprintf("LV%d", pr.Level)).FontSize(10).FontWeight(700).FontFeatures("tnum").TextColor(colOnMedia).
							Padding(1, 5).Radius(4).Border(1, colOnMediaMuted).Shrink(0).SingleLine()
					}
				})
				if pr.Official != "" {
					ui.Text(c, pr.Official).FontSize(12).TextColor(colOnMediaMuted).SingleLine().Ellipsis("…")
				}
			})
		})
	})
}

// authorSideCounts are the uploader's likes, follows and fans in a line,
// each count bold before its name, then their note.
func authorSideCounts(c *ui.Context, ap *authorPage) {
	t := c.Theme()
	pr := ap.profile
	if ap.err == nil {
		ui.Row(c).Wrap().Gap(18).AlignItems(ui.Baseline).Children(func() {
			for _, s := range []stat{{"获赞", pr.Likes}, {"关注", pr.Following}, {"粉丝", pr.Fans}} {
				ui.Row(c).Gap(4).AlignItems(ui.Baseline).Children(func() {
					ui.Text(c, count(s.n)).FontSize(17).FontWeight(700).FontFeatures("tnum").SingleLine()
					ui.Text(c, s.label).FontSize(13).TextColor(t.TextMuted).SingleLine()
				})
			}
		})
	}
	note := pr.Sign
	if ap.err != nil {
		note = humanErr(ap.err)
	}
	if note != "" {
		ui.Text(c, note).FontSize(13).LineHeight(1.55).TextColor(t.Text.Alpha(0.86)).MaxLines(4).Ellipsis("…").Selectable()
	}
}

// authorSideSort is 作品 and its count, which opens the choice of 最新 and
// 最热 under it, ticked at the one shown.
func (vw *videoWindow) authorSideSort(c *ui.Context, ap *authorPage) {
	t := c.Theme()
	name := "作品"
	if n := ap.profile.Videos; n > 0 {
		name += " " + count(n)
	}
	ui.Row(c).Padding(14, 8, 8).Children(func() {
		b := ui.ButtonBase(c.Key("author-side-sort")).Row().Height(32).Padding(0, 8).Gap(4).Radius(8).AlignItems(ui.Center).
			Cursor(ui.CursorPointer).FocusRing(false).Label("作品排序").Tooltip([]string{"最新", "最热"}[ap.sort]).Transition(hoverFade)
		if b.Hovered() || ap.sortOpen {
			b.Background(t.SurfaceHover)
		}
		icon := iconChevronDown
		if ap.sortOpen {
			icon = iconCollapse
		}
		b.Children(func() {
			ui.Text(c, name).FontSize(15).FontWeight(700).FontFeatures("tnum").SingleLine()
			ui.Icon(c, icon).Size(16, 16).TextColor(t.TextMuted)
		})
		if b.Clicked() {
			ap.sortOpen = !ap.sortOpen
		}
		ui.PopoverBase(c.Key("author-side-sort-menu"), b, &ap.sortOpen, func(panel ui.Element) {
			panel.AttachTo(b, ui.AnchorBottomStart, ui.AnchorTopStart).MarginTop(6).Padding(6).Gap(2).MinWidth(140).
				Radius(12).Background(inksOf(c).pop).Border(1, t.Border).Shadow(0, 8, 24, 0, inksOf(c).shadow).
				Role(ui.RoleMenu).FocusGroup(ui.Vertical).
				Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.96, Y: -4}, Exit: &ui.Motion{Scale: 0.98}})
			panel.Children(func() {
				for i, o := range []string{"最新", "最热"} {
					if barChoice(c, o, i == ap.sort).Clicked() {
						ap.sort, ap.sortOpen = i, false
					}
				}
			})
		})
	})
}

// pinTag is 置顶 in a cover's corner, as Douyin's app marks it: dark on
// yellow.
func pinTag(c *ui.Context) ui.Element {
	return ui.Text(c, "置顶").FontSize(11).FontWeight(700).TextColor(ui.Hex("#161823")).Padding(2, 5).Radius(3).
		Background(ui.Hex("#FACE15")).SingleLine()
}

// authorSideCard is one of the uploader's videos, edge to edge with the
// others: its cover, 置顶 or how new it is in its corner, its likes (on
// Bilibili its plays, and its length) at its foot, then (wide covers) its
// title. A click plays it, and the list after it. The one this window
// plays is dimmed under a play mark and 正在播放.
func (vw *videoWindow) authorSideCard(c *ui.Context, l *videoList, v vod.Video, ratio float32, titled bool) {
	t := c.Theme()
	cur := v.ID != "" && v.ID == vw.video.ID
	card := ui.Column(c.Key("author-video-" + v.ID)).Cursor(ui.CursorPointer).Label(v.Title).AccessSelected(cur)
	hovered := card.Hovered()
	vw.app.playCard(card, shareURL(vw.st.p.ID(), v.ID), func() {
		if !cur {
			vw.app.openVideo(vw.st, l, v)
		}
	}).Children(func() {
		ui.Box(c).AspectRatio(ratio).Clip().Background(t.Surface).Children(func() {
			cover(c, v.Cover, hovered && !cur)
			if cur {
				ui.Column(c.Key("author-side-playing")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(6).
					Background(colScrim).IgnoreInput(true).Children(func() {
					ui.Box(c).Size(30, 30).Radius(15).Background(colOnMedia).TextColor(ui.Hex("#161823")).Center().Children(func() {
						ui.Icon(c, iconPlay).Size(13, 13)
					})
					ui.Text(c, "正在播放").FontSize(12).FontWeight(700).TextColor(colOnMedia).SingleLine()
				})
				return
			}
			authorSideCardMarks(c, v, titled)
		})
		if titled {
			ink := t.TextMuted
			if hovered {
				ink = t.Text
			}
			ui.Text(c, v.Title).FontSize(12).FontWeight(700).TextColor(ink).LineHeight(1.4).MaxLines(2).Ellipsis("…").Padding(6, 6, 10)
		}
	})
}

// authorSideCardMarks are what a cover of authorSideCard tells over its
// picture: 置顶, or else how new it is when out today, at its top left; 图文
// at its top right; its plays (Douyin's: likes) at its foot, and on a wide
// cover its length.
func authorSideCardMarks(c *ui.Context, v vod.Video, wide bool) {
	switch {
	case v.Pinned:
		pinTag(c).Absolute().Left(4).Top(4).IgnoreInput(true)
	case !v.Published.IsZero() && time.Since(v.Published) < 24*time.Hour:
		badge(c, published(v)).Absolute().Left(4).Top(4).IgnoreInput(true)
	}
	if v.Duration <= 0 && v.Pictures > 0 {
		badge(c, albumLabel(v.Pictures)).Absolute().Right(4).Top(4).IgnoreInput(true)
	}
	icon, n := iconViews, v.Views // Bilibili's plays
	if n <= 0 {
		icon, n = iconHeart, v.Likes // Douyin's likes, it giving no plays
	}
	length := wide && v.Duration > 0
	if n <= 0 && !length {
		return
	}
	coverShade(c)
	ui.Row(c).Absolute().Left(6).Right(6).Bottom(5).Gap(6).AlignItems(ui.Center).IgnoreInput(true).Children(func() {
		if n > 0 {
			ui.Row(c).Shrink(0).Children(func() { coverStat(c, icon, n) })
		}
		ui.Spacer(c)
		if length {
			coverText(c, clock(v.Duration)).Shrink(0)
		}
	})
}

// authorFollow is the wide button that follows the uploader of the page
// beside the video, or stops: on the platform's red (Bilibili's pink) a +
// till they are followed, then a quiet check. Signed out it opens the
// sign-in.
func (vw *videoWindow) authorFollow(c *ui.Context, ap *authorPage) {
	in, ok := capability[vod.Follower](vw)
	if !ok || ap.id == "" {
		return
	}
	t := c.Theme()
	signed := vw.signedIn()
	following := signed && ap.profile.Followed
	icon, label := iconFollow, "关注"
	if following {
		icon, label = iconFollowing, "已关注（点击取消）"
	}
	mark := colDYRed
	if vw.st.p.ID() == "bilibili" {
		mark = colBiliPink
	}
	b := ui.ButtonBase(c.Key("author-side-follow")).Height(38).Radius(8).Center().Cursor(ui.CursorPointer).FocusRing(false).
		Label(label).Tooltip(label).Transition(hoverFade)
	bg, fg := mark, colOnMedia
	switch {
	case following && b.Hovered():
		bg, fg = t.SurfacePressed, t.Text
	case following:
		bg, fg = t.SurfaceHover, t.TextMuted
	case b.Hovered():
		bg = mark.Alpha(0.88)
	}
	b.Background(bg).TextColor(fg).Children(func() { pressedIcon(c, b, icon, 20) })
	if !b.Clicked() {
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
	if !ap.read {
		return // whether they are followed is not known yet
	}
	want, id := !following, ap.id
	vw.act(func(ctx context.Context) error { return in.Follow(ctx, id, want) }, func(err error) {
		if err != nil {
			vw.sayErr("关注", err)
			return
		}
		vw.followed(id, want)
		if want {
			vw.say("已关注")
		}
	})
}

// followed is the account now following author id, or not: the page
// beside the video and the video's own follow button say so alike.
func (vw *videoWindow) followed(id string, want bool) {
	if ap := vw.author; ap != nil && ap.id == id {
		ap.profile.Followed = want
	}
	if rel, d := vw.ix.rel, vw.detail; rel != nil && d != nil && d.Author.ID == id {
		rel.Following = want
	}
}
