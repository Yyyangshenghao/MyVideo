package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/egoist/mygo/ui/netimage"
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

// authorSide is an uploader's page in the side panel: their head, counts,
// then their videos, read on as the panel scrolls to its end.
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
	ui.Divider(c)
	l := ap.videos
	if p := &vw.authorPos; l.err == nil && (len(l.items) == 0 || p.MaxY-p.Y < 480) {
		loadVideosOn(vw.win.Update, l)
	}
	ui.Scroll(c.Key("author-side")).TrackScroll(&vw.authorPos).Grow(1).Padding(14).Gap(12).Children(func() {
		authorSideHead(c, ap)
		_, upright := vw.st.p.(vod.Swiper) // Douyin's videos stand
		per, ratio := 2, float32(16.0/9)
		if upright {
			per, ratio = 3, 3.0/4
		}
		ui.Text(c, "作品").FontSize(14).FontWeight(700).MarginTop(4)
		for i := 0; i < len(l.items); i += per {
			ui.Row(c).Gap(6).Children(func() {
				for j := i; j < i+per; j++ {
					cell := ui.Column(c).Grow(1).Basis(0)
					if j < len(l.items) {
						cell.Children(func() { vw.authorSideCard(c, l, l.items[j], ratio, !upright) })
					}
				}
			})
		}
		switch {
		case l.err != nil:
			ui.Text(c, humanErr(l.err)).FontSize(12).TextColor(t.TextMuted).MaxLines(3)
			vw.app.retryButton(c, vw.st, "author-side", l.err, func() {
				vw.win.Update(func() { l.err = nil }) // redraw this window, not only the browser
			}, "重试")
		case l.loading || l.more():
			ui.Column(c).Padding(12).AlignItems(ui.Center).Children(func() { ui.Spinner(c) })
		case len(l.items) == 0:
			ui.Text(c, "还没有作品").FontSize(12).TextColor(t.TextMuted)
		}
	})
}

// authorSideHead is the uploader's top photo (or their avatar blurred)
// under their avatar and name, then their note and counts.
func authorSideHead(c *ui.Context, ap *authorPage) {
	t := c.Theme()
	pr := ap.profile
	ui.Box(c).Height(112).Radius(12).Clip().Background(t.Surface).Children(func() {
		switch {
		case pr.Banner != "":
			netPic(c, pr.Banner, netimage.Options{MaxSide: 800}).Fill().IgnoreInput(true)
		case pr.Avatar != "":
			netPic(c, pr.Avatar, netimage.Options{MaxSide: 192}).Absolute().Top(-60).Left(-60).Right(-60).Bottom(-60).
				Blur(40).Opacity(0.55).IgnoreInput(true)
		}
		ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).IgnoreInput(true).
			LinearGradient(ui.LinearGradient{From: ui.RGBA(0, 0, 0, 0.05), To: ui.RGBA(0, 0, 0, 0.72), Angle: 180, Start: 0.1, End: 1})
		ui.Row(c).Absolute().Left(14).Right(14).Bottom(12).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(56, 56).Radius(28).Shrink(0).Clip().Background(t.SurfaceHover).Border(2, ui.RGBA(255, 255, 255, 0.85)).Children(func() {
				avatarImage(c, pr.Avatar, 56)
			})
			ui.Column(c).Grow(1).Shrink(1).Gap(3).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, pr.Name).FontSize(17).FontWeight(700).TextColor(colOnMedia).Shrink(1).SingleLine().Ellipsis("…")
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
	note := pr.Sign
	if ap.err != nil {
		note = humanErr(ap.err)
	}
	if note != "" {
		ui.Text(c, note).FontSize(12).LineHeight(1.5).TextColor(t.TextMuted).MaxLines(3).Ellipsis("…").Selectable()
	}
	if ap.err == nil {
		statCard(c, []stat{{"粉丝", pr.Fans}, {"关注", pr.Following}, {"获赞", pr.Likes}, {"作品", pr.Videos}})
	}
}

// authorSideCard is one of the uploader's videos: its cover, with its
// plays at its foot, then (wide covers) its title. A click plays it, and
// the uploader's list after it.
func (vw *videoWindow) authorSideCard(c *ui.Context, l *videoList, v vod.Video, ratio float32, titled bool) {
	t := c.Theme()
	card, hovered := coverCard(c, v.Title)
	vw.app.playOnClick(card.Padding(0).Gap(6), func() { vw.app.openVideo(vw.st, l, v) }).Children(func() {
		ui.Box(c).AspectRatio(ratio).Radius(8).Clip().Background(t.Surface).Children(func() {
			cover(c, v.Cover, hovered)
			if v.Views > 0 || v.Duration > 0 || v.Pictures > 0 {
				coverShade(c)
				ui.Row(c).Absolute().Left(6).Right(6).Bottom(4).Gap(6).AlignItems(ui.Center).IgnoreInput(true).Children(func() {
					if v.Views > 0 {
						coverStat(c, iconViews, v.Views)
					}
					ui.Spacer(c)
					if v.Duration > 0 {
						coverText(c, clock(v.Duration))
					} else if v.Pictures > 0 {
						coverText(c, albumLabel(v.Pictures))
					}
				})
			}
		})
		if titled {
			ui.Text(c, v.Title).FontSize(12).FontWeight(700).MaxLines(2).Ellipsis("…").Padding(0, 2, 4)
		}
	})
}
