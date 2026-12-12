package app

// The panel beside a video's picture: its info, parts and collection, and
// related videos. Comments are in comments.go.

import (
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"myvideo/internal/vod"
)

// side_ is the panel beside the picture.
func (vw *videoWindow) side_(c *ui.Context) {
	ui.Column(c.Key("side")).Width(340).Background(appTheme.Background).Children(func() {
		if ownControls && vw.frameWin() != nil && !vw.win.IsFullScreen() {
			// The window's buttons take the title bar; the tabs go under it.
			ui.Row(c).Height(44).Shrink(0).Padding(0, 8).AlignItems(ui.Center).DragWindow().Children(func() {
				ui.Spacer(c)
				windowControls(c, vw.win)
			})
		}
		if vw.author != nil {
			vw.authorSide(c, vw.author)
			return
		}
		// 选集 shows only with more than one part or a collection.
		names := []string{"简介", "选集", "评论", "相关"}
		shown := []int{0, 1, 2, 3}
		if !vw.hasParts() {
			names, shown = []string{"简介", "评论", "相关"}, []int{0, 2, 3}
			if vw.side == 1 {
				vw.side = 0
			}
		}
		ui.Row(c).Height(48).Shrink(0).Padding(0, 12).AlignItems(ui.Stretch).DragWindow().Children(func() {
			at := 0
			for i, side := range shown {
				if side == vw.side {
					at = i
				}
			}
			if tabs(c, "side-tab", "侧栏", &at, names...) {
				vw.side = shown[at]
				if vw.swipe != nil {
					// The tabs would take ↑ ↓ from the swiping.
					vw.refocus = true
					c.After(time.Millisecond)
				}
			}
		})
		ui.Divider(c)
		switch vw.side {
		case 0:
			vw.infoView(c)
		case 1:
			vw.partsView(c)
		case 2:
			vw.commentsView(c)
		case 3:
			vw.relatedView(c)
		}
	})
}

// hasParts is whether the video has more than one part, or a collection,
// for the 选集 tab.
func (vw *videoWindow) hasParts() bool {
	d := vw.detail
	return d != nil && (len(d.Parts) > 1 || d.Series != "" || len(d.SeriesItems) > 0)
}

func (vw *videoWindow) infoView(c *ui.Context) {
	t := c.Theme()
	d := vw.detail
	ui.Scroll(c.Key("info")).Grow(1).Padding(14).Gap(10).Children(func() {
		if d == nil {
			ui.Spinner(c)
			return
		}
		title := ui.Text(c, d.Title).FontWeight(700).FontSize(16).LineHeight(1.4).Selectable()
		desc := d.Desc != "" && d.Desc != d.Title
		if desc && strings.Contains(d.Desc, strings.TrimSpace(d.Title)) {
			title.MaxLines(3) // 抖音的标题就是简介开头，全文在下面的简介卡里
		}
		vw.authorRow(c, d)
		vw.statGrid(c, d.Stats)
		vw.actions(c)
		when := published(d.Video)
		if !desc && len(d.Tags) == 0 {
			if when != "" {
				ui.Text(c, "发布于 "+when).FontSize(12).TextColor(t.TextMuted)
			}
			return
		}
		ui.Column(c).Padding(12).Gap(8).Radius(10).Background(t.Surface).Children(func() {
			if when != "" {
				ui.Text(c, "发布于 "+when).FontSize(12).FontWeight(700).TextColor(t.TextMuted)
			}
			if desc {
				ui.Text(c, d.Desc).FontSize(13).LineHeight(1.6).Selectable()
			}
			if len(d.Tags) > 0 {
				ui.Row(c).Wrap().Gap(6).Children(func() {
					for _, tag := range d.Tags {
						tg := ui.Text(c.Key("tag-"+tag), "#"+tag).FontSize(12).Padding(4, 10).Radius(pillRadius).Background(t.SurfaceHover).Cursor(ui.CursorPointer).Transition(hoverFade)
						if tg.Hovered() {
							tg.Background(t.SurfacePressed)
						}
						tg.OnClick(func() {
							vw.st.query = tag
							vw.st.feed = len(vw.st.p.Feeds())
							vw.app.submitSearch(vw.st)
							for i, x := range vw.app.vods {
								if x == vw.st {
									vw.app.selectVOD(i)
								}
							}
							vw.app.win.Focus()
						})
					}
				})
			}
		})
	})
}

var iconChevronRight = svgIcon(`<path d="M10 7l5 5-5 5"/>`)

// authorRow is the author's avatar and name; a click opens their videos.
func (vw *videoWindow) authorRow(c *ui.Context, d *vod.Detail) {
	t := c.Theme()
	au := ui.Row(c.Key("author")).Padding(8).Gap(10).Radius(10).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("作者主页").Transition(hoverFade)
	bg := t.SurfaceHover.Alpha(0)
	if au.Hovered() {
		bg = t.SurfaceHover
	}
	au.Background(bg).OnClick(func() { vw.openAuthor(d.Author) }).Children(func() {
		if d.Author.Avatar != "" {
			netimage.Image(c, d.Author.Avatar, netimage.Options{MaxSide: 96}).Size(40, 40).Radius(20).Shrink(0)
		}
		ui.Column(c).Grow(1).Shrink(1).Gap(2).Children(func() {
			ui.Text(c, d.Author.Name).FontSize(14).FontWeight(700).SingleLine().Ellipsis("…")
			ui.Text(c, "查看作者主页").FontSize(12).TextColor(t.TextMuted).SingleLine()
		})
		ui.Icon(c, iconChevronRight).Size(18, 18).Shrink(0).TextColor(t.TextMuted)
	})
}

// stat is a count and its name, as a statCard shows it.
type stat struct {
	label string
	n     int64
}

// statGrid is the video's counts the platform gives.
func (vw *videoWindow) statGrid(c *ui.Context, s vod.Stats) {
	var all []stat
	for _, x := range []stat{{"播放", s.Views}, {"弹幕", s.Danmaku}, {"点赞", s.Likes}, {"评论", s.Comments},
		{"投币", s.Coins}, {"收藏", s.Favorites}, {"分享", s.Shares}} {
		if x.n > 0 {
			all = append(all, x)
		}
	}
	statCard(c, all)
}

// statCard is counts four to a row on a surface card: the number over its
// name.
func statCard(c *ui.Context, all []stat) {
	if len(all) == 0 {
		return
	}
	t := c.Theme()
	const per = 4
	ui.Column(c).Padding(12, 4).Gap(12).Radius(10).Background(t.Surface).Children(func() {
		for i := 0; i < len(all); i += per {
			ui.Row(c).Children(func() {
				for j := i; j < i+per; j++ {
					col := ui.Column(c).Grow(1).Basis(0).AlignItems(ui.Center).Gap(2)
					if j >= len(all) {
						continue // keeps the columns of a short last row in line
					}
					col.Children(func() {
						ui.Text(c, count(all[j].n)).FontSize(15).FontWeight(700).FontFeatures("tnum").SingleLine()
						ui.Text(c, all[j].label).FontSize(11).TextColor(t.TextMuted).SingleLine()
					})
				}
			})
		}
	})
}

func (vw *videoWindow) partsView(c *ui.Context) {
	d := vw.detail
	if d == nil {
		ui.Column(c).Grow(1).Center().Children(func() { ui.Spinner(c) })
		return
	}
	vw.loadSeries(d)
	if len(d.Parts) <= 1 && len(d.SeriesItems) == 0 && d.Series == "" {
		emptyState(c, "parts-empty", iconEmptyVideo, "这个视频只有一个分P")
		return
	}
	ui.Scroll(c.Key("parts")).Grow(1).Padding(4, 8, 16).Gap(2).Children(func() {
		if len(d.Parts) > 1 {
			partsHead(c, "分P", fmt.Sprintf("%d", len(d.Parts)), "")
			for i, p := range d.Parts {
				if partRow(c, "part-"+p.ID, i+1, p.Title, p.Duration, i == vw.part) && i != vw.part {
					vw.load(i, 0, -1)
				}
			}
		}
		if d.Series == "" {
			return
		}
		n := ""
		if len(d.SeriesItems) > 0 {
			n = fmt.Sprintf("%d", len(d.SeriesItems))
		}
		partsHead(c, "合集", n, d.Series)
		if len(d.SeriesItems) == 0 {
			ui.Row(c).Padding(16).Center().Children(func() { ui.Spinner(c) })
			return
		}
		for _, v := range d.SeriesItems {
			cur := v.ID == vw.video.ID
			vw.app.playOnClick(seriesRow(c, v, cur), func() {
				if !cur {
					vw.app.openVideo(vw.st, fixedList(d.SeriesItems), v)
				}
			})
		}
	})
}

// partsHead heads a list of the 选集 tab: its name 15/700 and faint count,
// then what it is called, if it is a collection.
func partsHead(c *ui.Context, name, n, sub string) {
	ui.Column(c).Padding(14, 8, 8).Gap(3).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Baseline).Children(func() {
			ui.Text(c, name).FontSize(15).FontWeight(700)
			if n != "" {
				ui.Text(c, n).FontSize(13).FontFeatures("tnum").TextColor(colFaint)
			}
		})
		if sub != "" {
			ui.Text(c, sub).FontSize(12).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…")
		}
	})
}

// partRow is a part of a multi-part video: its number in a square, near
// white with a play mark on the one playing, then its title and length.
// It reports a click.
func partRow(c *ui.Context, key string, n int, title string, length time.Duration, cur bool) bool {
	t := c.Theme()
	row := ui.Row(c.Key(key)).Padding(8).Gap(12).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Label(title).AccessSelected(cur).Transition(hoverFade)
	hovered := row.Hovered()
	switch {
	case cur:
		row.Background(t.Surface)
	case hovered:
		row.Background(t.SurfaceHover)
	default:
		row.Background(t.SurfaceHover.Alpha(0))
	}
	row.Children(func() {
		sq := ui.Box(c).Size(28, 28).Radius(6).Shrink(0).Center()
		switch {
		case cur:
			sq.Background(t.Accent).TextColor(t.AccentText).Children(func() {
				ui.Icon(c, iconPlay).Size(12, 12)
			})
		default:
			bg := t.Surface
			if hovered {
				bg = t.SurfacePressed
			}
			sq.Background(bg).Children(func() {
				ui.Text(c, fmt.Sprintf("%d", n)).FontSize(12).FontWeight(700).FontFeatures("tnum").TextColor(t.TextMuted)
			})
		}
		ink, w := t.TextMuted, 400
		switch {
		case cur:
			ink, w = t.Text, 700
		case hovered:
			ink = t.Text
		}
		ui.Text(c, title).FontSize(13).FontWeight(w).TextColor(ink).LineHeight(1.4).MaxLines(2).Ellipsis("…").Grow(1).Shrink(1)
		if length > 0 {
			ui.Text(c, clock(length)).FontSize(12).FontFeatures("tnum").TextColor(colFaint).Shrink(0)
		}
	})
	return row.Clicked()
}

// seriesRow is a video of a collection: a 16:9 picture with its length,
// its title and plays beside; the one playing on surface, its picture
// dimmed under a play mark. It is the row, for its click.
func seriesRow(c *ui.Context, v vod.Video, cur bool) ui.Element {
	t := c.Theme()
	row := ui.Row(c.Key("series-" + v.ID)).Padding(6).Gap(12).Radius(8).Cursor(ui.CursorPointer).
		Label(v.Title).AccessSelected(cur).Transition(hoverFade)
	hovered := row.Hovered()
	switch {
	case cur:
		row.Background(t.Surface)
	case hovered:
		row.Background(t.SurfaceHover)
	default:
		row.Background(t.SurfaceHover.Alpha(0))
	}
	row.Children(func() {
		ui.Box(c).Size(112, 63).Shrink(0).Radius(6).Clip().Background(t.Surface).Children(func() {
			cover(c, v.Cover, hovered && !cur)
			if cur {
				ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Background(colScrim).IgnoreInput(true).Children(func() {
					ui.Box(c).Size(26, 26).Radius(13).Background(t.Accent).TextColor(t.AccentText).Center().Children(func() {
						ui.Icon(c, iconPlay).Size(12, 12)
					})
				})
			} else if v.Duration > 0 {
				badge(c, clock(v.Duration)).Absolute().Right(4).Bottom(4)
			}
		})
		ui.Column(c).Grow(1).Shrink(1).Gap(6).PaddingTop(2).Children(func() {
			ink, w := t.TextMuted, 400
			switch {
			case cur:
				ink, w = t.Text, 700
			case hovered:
				ink = t.Text
			}
			ui.Text(c, v.Title).FontSize(13).FontWeight(w).TextColor(ink).LineHeight(1.4).MaxLines(2).Ellipsis("…")
			ui.Row(c).Gap(4).AlignItems(ui.Center).TextColor(colFaint).Children(func() {
				switch {
				case cur:
					ui.Text(c, "正在播放").FontSize(11).FontWeight(700).TextColor(t.TextMuted)
				case v.Views > 0:
					ui.Icon(c, iconViews).Size(13, 13)
					ui.Text(c, count(v.Views)).FontSize(11).FontFeatures("tnum").TextColor(colFaint)
				}
			})
		})
	})
	return row
}

// loadSeries reads d's collection, which a vod.SeriesLoader's Detail
// leaves out, the first time the 选集 tab shows it.
func (vw *videoWindow) loadSeries(d *vod.Detail) {
	sl, ok := vw.st.p.(vod.SeriesLoader)
	if !ok || d.Series == "" || len(d.SeriesItems) > 0 || vw.seriesFor == d {
		return
	}
	vw.seriesFor = d
	id, ctx := d.ID, vw.context()
	go func() {
		vs, err := sl.SeriesItems(ctx, id)
		if err != nil {
			log.Printf("%s series: %v", id, err)
		}
		vw.win.Update(func() {
			d.SeriesItems = vs
			if len(vs) == 0 {
				d.Series = "" // no spinner forever: the collection is gone, or did not come
			}
		})
	}()
}

func (vw *videoWindow) relatedView(c *ui.Context) {
	t := c.Theme()
	vw.loadRelated()
	ui.Scroll(c.Key("related")).Grow(1).Padding(8).Gap(4).Children(func() {
		if vw.related == nil {
			ui.Spinner(c)
			return
		}
		for _, v := range vw.related {
			row := ui.Row(c.Key("rel-" + v.ID)).Gap(8).Padding(6).Radius(8).Cursor(ui.CursorPointer)
			if row.Hovered() {
				row.Background(t.SurfaceHover)
			}
			vw.app.playOnClick(row, func() { vw.app.openVideo(vw.st, fixedList(vw.related), v) }).Children(func() {
				ui.Box(c).Size(128, 72).Shrink(0).Radius(6).Background(t.Surface).Children(func() {
					netimage.Image(c, v.Cover, netimage.Options{MaxSide: 320}).Fill().Radius(6)
					if v.Duration > 0 {
						badge(c, clock(v.Duration)).Absolute().Right(4).Bottom(4)
					}
				})
				ui.Column(c).Grow(1).Shrink(1).Gap(4).Children(func() {
					ui.Text(c, v.Title).FontSize(13).FontWeight(700).MaxLines(2).Ellipsis("…")
					ui.Text(c, v.Author.Name).FontSize(11).TextColor(t.TextMuted).SingleLine()
					ui.Text(c, "▶ "+count(v.Views)).FontSize(11).TextColor(t.TextMuted)
				})
			})
		}
	})
}
