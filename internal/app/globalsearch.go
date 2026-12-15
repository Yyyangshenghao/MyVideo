package app

// 全平台搜索: one query across every platform turned on — its live rooms
// and its videos, a row each, the first results side by side, and 查看全部
// for the platform's own search page with them.

import (
	"context"
	"fmt"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/site"
	"myvideo/internal/vod"
)

type globalSearch struct {
	query string
	rows  []*globalRow
}

// globalRow is one platform's rooms or videos for the query.
type globalRow struct {
	p      *platform
	rooms  *roomList  // a live site's; nil for videos
	videos *videoList // the platform's videos'
}

// startGlobalSearch searches q on every platform turned on, and shows it.
func (a *App) startGlobalSearch(q string) {
	g := &globalSearch{query: q}
	for _, p := range a.shownPlatforms() {
		if p.live != nil {
			search := p.searchRooms()
			g.rows = append(g.rows, &globalRow{p: p, rooms: newRoomList(func(ctx context.Context, page int) (site.RoomPage, error) {
				return search(ctx, q, page)
			})})
		}
		if st := p.vod; st != nil {
			vp := st.p
			g.rows = append(g.rows, &globalRow{p: p, videos: newVideoList(func(ctx context.Context, cursor string) (vod.Page, error) {
				return vp.Search(ctx, q, cursor)
			})})
		}
		a.wake(p)
	}
	a.global, a.globalOpen = g, true
	a.setOverlay(overlayNone)
}

// seeAll shows r's platform's own search page, with what r found.
func (a *App) seeAll(r *globalRow) {
	p, q := r.p, a.global.query
	a.switchTo(p)
	a.globalOpen = false
	if r.rooms != nil {
		st := a.state(p.live)
		if st.searches == nil {
			st.searches = map[string]*roomList{}
		}
		st.searches[q] = r.rooms
		a.showSearchOf(p, true, q)
		return
	}
	if p.vod.searches == nil {
		p.vod.searches = map[string]*videoList{}
	}
	p.vod.searches[q] = r.videos
	a.showSearchOf(p, false, q)
}

// globalCols is how many cards a row of 全平台搜索 shows in width w, and
// how wide each is.
func globalCols(w float32) (n int, cw float32) {
	room := w - 2*cardPadX
	n = max(2, int((room+cardGap)/(fitMin(room, cardMin)+cardGap)))
	return n, (room - cardGap*float32(n-1)) / float32(n)
}

// globalView is 全平台搜索's page.
func (a *App) globalView(c *ui.Context) {
	g := a.global
	t := c.Theme()
	ui.Row(c).Shrink(0).Padding(4, 24, 8).Gap(16).AlignItems(ui.Center).Children(func() {
		pageTitle(c, "全平台搜索“"+g.query+"”").Shrink(1)
		if clearSearch(c, "clear-global").Clicked() {
			a.globalOpen = false
		}
	})
	w, _ := c.Size()
	n, cw := globalCols(w)
	ui.Scroll(c.Key("global-"+g.query)).Grow(1).Basis(0).MinHeight(0).Padding(0, cardPadX-8, 24).Gap(18).Transition(pageEnter).Children(func() {
		for i, r := range g.rows {
			kind := "视频"
			if r.rooms != nil {
				kind = "直播"
			}
			ui.Column(c.Key(fmt.Sprintf("global-row-%d", i))).Gap(2).Children(func() {
				ui.Row(c).Padding(0, 8).Gap(8).AlignItems(ui.Center).Height(32).Children(func() {
					platformLogo(c, r.p, 20)
					ui.Text(c, r.p.name).FontSize(15).FontWeight(700)
					ui.Text(c, kind).FontSize(13).TextColor(t.TextMuted)
					ui.Spacer(c)
					if a.globalHas(r) {
						if iconPill(c.Key(fmt.Sprintf("global-all-%d", i)), iconChevronRight, "查看全部"+r.p.name+kind, false).Clicked() {
							a.seeAll(r)
						}
					}
				})
				a.globalRowView(c, r, n, cw)
			})
		}
	})
}

// globalHas reports whether r found anything to see all of.
func (a *App) globalHas(r *globalRow) bool {
	if r.rooms != nil {
		return len(r.rooms.items) > 0
	}
	return len(r.videos.items) > 0
}

// globalRowView is r's first n results, cw wide each, or why there are none.
func (a *App) globalRowView(c *ui.Context, r *globalRow, n int, cw float32) {
	t := c.Theme()
	note := func(s string) {
		ui.Text(c, s).FontSize(12).TextColor(t.TextMuted).Padding(8, 8, 12).MaxLines(2)
	}
	skeleton := func() {
		ui.Row(c).Gap(cardGap).Children(func() {
			for range n {
				ui.Column(c).Width(cw).Shrink(0).Gap(8).Padding(8).Children(func() {
					ui.Box(c).AspectRatio(16.0 / 9).Radius(6).Background(t.Surface)
					ui.Box(c).Height(12).WidthPercent(78).Radius(4).Background(t.Surface)
				})
			}
		})
	}
	if l := r.rooms; l != nil {
		switch {
		case len(l.items) == 0 && l.err != nil:
			note(humanErr(l.err))
		case len(l.items) == 0 && (l.loading || l.more):
			a.more(l)
			skeleton()
		case len(l.items) == 0:
			note("没有找到直播间")
		default:
			ui.Row(c).Gap(cardGap).Children(func() {
				for _, room := range l.items[:min(n, len(l.items))] {
					ui.Column(c).Width(cw).Shrink(0).Children(func() { a.roomCard(c, r.p.live, nil, room) })
				}
			})
		}
		return
	}
	l, st := r.videos, r.p.vod
	switch {
	case len(l.items) == 0 && l.err != nil:
		note(humanErr(l.err))
	case len(l.items) == 0 && l.more():
		a.loadVideos(l)
		skeleton()
	case len(l.items) == 0:
		note("没有找到视频")
	default:
		ui.Row(c).Gap(cardGap).Children(func() {
			for _, v := range l.items[:min(n, len(l.items))] {
				ui.Column(c).Width(cw).Shrink(0).Children(func() { a.videoCard(c, st, l, v, 0) })
			}
		})
	}
}
