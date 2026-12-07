package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"myvideo/internal/site"
)

const (
	tabRecommend = iota
	tabAreas
	tabSearch
)

// roomList is a list of rooms read a page at a time.
type roomList struct {
	fetch   func(ctx context.Context, page int) (site.RoomPage, error)
	rooms   []site.Room
	seen    map[string]bool
	page    int
	more    bool
	loading bool
	err     error
	gen     int // bumped by reset, so that a stale page is dropped
	grid    ui.GridState
}

func newRoomList(fetch func(ctx context.Context, page int) (site.RoomPage, error)) *roomList {
	return &roomList{fetch: fetch, more: true, seen: map[string]bool{}}
}

// siteState is what the browser shows of one site.
type siteState struct {
	recommend *roomList
	cats      []site.Category
	catsErr   error
	catsBusy  bool
	cat       int
	sub       *site.SubCategory
	area      *roomList
	query     string
	searched  string
	search    *roomList
	roomID    string
}

func (a *App) state(s site.Site) *siteState {
	st := a.sites[s.ID()]
	if st == nil {
		st = &siteState{recommend: newRoomList(s.Recommend)}
		a.sites[s.ID()] = st
	}
	return st
}

// more loads l's next page.
func (a *App) more(l *roomList) {
	if l.loading || !l.more {
		return
	}
	l.loading, l.err = true, nil
	gen, page := l.gen, l.page+1
	go func() {
		p, err := l.fetch(context.Background(), page)
		a.win.Update(func() {
			if gen != l.gen {
				return
			}
			l.loading = false
			if err != nil {
				l.err, l.more = err, false
				return
			}
			l.page = page
			added := 0
			for _, r := range p.Rooms {
				if r.ID == "" || l.seen[r.ID] {
					continue
				}
				l.seen[r.ID] = true
				l.rooms = append(l.rooms, r)
				added++
			}
			// A page of only rooms already shown would load forever.
			l.more = p.HasMore && added > 0
		})
	}()
}

func (l *roomList) reset() {
	l.gen++
	l.rooms, l.seen, l.page, l.more, l.loading, l.err = nil, map[string]bool{}, 0, true, false, nil
}

func (a *App) view(c *ui.Context) {
	c.SetTheme(appTheme)
	t := c.Theme()
	s := a.sites2[a.siteIdx]
	st := a.state(s)
	vs := a.vodFor(s.ID())
	videos := vs != nil && a.content == contentVideo
	ui.Row(c).Fill().AlignItems(ui.Stretch).Background(t.Background).Children(func() {
		a.sidebar(c, videos)
		ui.Column(c).Grow(1).Shrink(1).Children(func() {
			// The title bar is hidden: this row is where the window drags.
			right := float32(24)
			if ownControls {
				right = 8 // the window's buttons sit at the corner
			}
			ui.Row(c).Height(52).Shrink(0).Padding(0, right, 0, 24).Gap(12).AlignItems(ui.Center).DragWindow().Children(func() {
				if !videos {
					chips(c, "tab", &a.tab, "推荐", "分区", "搜索")
				}
				ui.Spacer(c)
				if videos {
					a.accountButton(c, vs)
				}
				windowControls(c, a.win)
			})
			if videos {
				a.vodView(c, vs)
				return
			}
			switch a.tab {
			case tabRecommend:
				a.rooms(c, s, st.recommend)
			case tabAreas:
				a.areas(c, s, st)
			case tabSearch:
				a.searchView(c, s, st)
			}
		})
	})
	a.loginSheet(c)
	a.verifyView(c)
}

// sidebar lists the platforms, their live rooms and then their videos.
func (a *App) sidebar(c *ui.Context, videos bool) {
	ui.Column(c.Key("sidebar")).Width(200).Shrink(0).Background(colSidebar).Padding(0, 12, 16).Gap(2).Children(func() {
		if ownControls {
			// The window's buttons are at the right: the name takes the title bar.
			ui.Row(c).Height(52).Shrink(0).Padding(0, 12).MarginBottom(8).AlignItems(ui.Center).DragWindow().Children(func() {
				ui.Text(c, "MyVideo").FontSize(18).FontWeight(700)
			})
		} else {
			ui.Box(c).Height(52).Shrink(0).DragWindow() // under the traffic lights
			ui.Text(c, "MyVideo").FontSize(18).FontWeight(700).Padding(0, 12, 18)
		}
		navGroup(c, "直播")
		for i, s := range a.sites2 {
			if navItem(c, "live-"+s.ID(), s.Name(), !videos && a.siteIdx == i).Clicked() {
				a.siteIdx, a.content = i, contentLive
			}
		}
		if len(a.vods) == 0 {
			return
		}
		navGroup(c, "视频").MarginTop(16)
		cur := a.sites2[a.siteIdx].ID()
		for i, st := range a.vods {
			if navItem(c, "vod-"+st.p.ID(), st.p.Name(), videos && cur == st.p.ID()).Clicked() {
				a.selectVOD(i)
			}
		}
	})
}

func navGroup(c *ui.Context, s string) ui.Element {
	return ui.Text(c, s).FontSize(12).FontWeight(700).TextColor(c.Theme().TextMuted).Padding(6, 12)
}

// navItem is a row of the sidebar: white and bold while chosen.
func navItem(c *ui.Context, key, label string, chosen bool) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key(key)).Padding(8, 12).Radius(6).Cursor(ui.CursorPointer).Label(label).AccessSelected(chosen).Justify(ui.Start)
	text, w := t.TextMuted, 400
	switch {
	case chosen:
		b.Background(t.Surface)
		text, w = t.Text, 700
	case b.Hovered():
		text = t.Text
	}
	return b.Children(func() {
		ui.Text(c, label).FontSize(14).FontWeight(w).TextColor(text).Grow(1).SingleLine().Ellipsis("…")
	})
}

// rooms shows l as a grid of covers, loading pages as it scrolls.
func (a *App) rooms(c *ui.Context, s site.Site, l *roomList) {
	if len(l.rooms) == 0 {
		ui.Column(c.Key(fmt.Sprintf("empty-%p", l))).Grow(1).Center().Gap(10).Children(func() {
			switch {
			case l.err != nil:
				emptyNote(c, l.err.Error()).MaxLines(3)
				if pill(ui.Button(c.Key("retry"), "重试")).Clicked() {
					l.reset()
					a.more(l)
				}
			case l.loading || l.more:
				a.more(l)
				ui.Spinner(c)
			default:
				emptyNote(c, "这里暂时没有开播的直播间")
			}
		})
		return
	}
	n := len(l.rooms)
	tail := l.more || l.err != nil
	if tail {
		n++
	}
	l.grid.Key = func(i int) any {
		if i < len(l.rooms) {
			return l.rooms[i].ID
		}
		return "tail"
	}
	ui.GridView(c.Key(fmt.Sprintf("grid-%p", l)), &l.grid, n, 232, 222, func(i int) {
		if i >= len(l.rooms) {
			ui.Column(c).Grow(1).Center().Children(func() {
				if l.err != nil {
					if pill(ui.Button(c.Key("more-retry"), "加载失败，重试")).Clicked() {
						l.more, l.err = true, nil
						a.more(l)
					}
					return
				}
				a.more(l) // the tail shows: read the next page
				ui.Spinner(c)
			})
			return
		}
		a.roomCard(c, s, l.rooms[i])
	}).Grow(1).Padding(0, 16, 24).Gap(8)
}

func (a *App) roomCard(c *ui.Context, s site.Site, r site.Room) {
	t := c.Theme()
	card := ui.Column(c).Grow(1).Gap(4).Padding(8).Radius(8).Cursor(ui.CursorPointer).Label(r.Title)
	if card.Hovered() {
		card.Background(t.SurfaceHover)
	}
	card.OnClick(func() { a.openRoom(s, r) }).Children(func() {
		ui.Box(c).AspectRatio(16.0 / 9).Radius(6).Background(t.Surface).MarginBottom(6).Children(func() {
			netimage.Image(c, r.Cover, netimage.Options{MaxSide: 480}).Fill().Radius(6)
			liveBadge(c, count(r.Online)).Absolute().Left(6).Bottom(6)
		})
		ui.Text(c, r.Title).FontSize(14).FontWeight(700).SingleLine().Ellipsis("…")
		ui.Text(c, r.User).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
	})
}

func (a *App) areas(c *ui.Context, s site.Site, st *siteState) {
	t := c.Theme()
	if st.cats == nil {
		ui.Column(c.Key("cats-wait")).Grow(1).Center().Gap(10).Children(func() {
			if st.catsErr != nil {
				emptyNote(c, st.catsErr.Error())
				if pill(ui.Button(c.Key("cats-retry"), "重试")).Clicked() {
					st.catsErr = nil
				}
				return
			}
			ui.Spinner(c)
			if !st.catsBusy {
				st.catsBusy = true
				go func() {
					cats, err := s.Categories(context.Background())
					a.win.Update(func() { st.cats, st.catsErr, st.catsBusy = cats, err, false })
				}()
			}
		})
		return
	}
	if st.sub != nil {
		ui.Row(c).Padding(4, 24, 16).Gap(16).AlignItems(ui.Center).Children(func() {
			if pill(ui.Button(c.Key("back"), "‹ 全部分区")).Clicked() {
				st.sub, st.area = nil, nil
			}
			if st.sub != nil {
				pageTitle(c, st.sub.Name).Shrink(1)
			}
		})
		if st.area != nil {
			a.rooms(c, s, st.area)
		}
		return
	}
	ui.Row(c).Grow(1).Children(func() {
		ui.Scroll(c.Key("cat-list")).Width(148).Shrink(0).Padding(0, 8, 16, 16).Gap(2).Children(func() {
			for i, cat := range st.cats {
				if navItem(c, "cat-"+cat.ID, cat.Name, i == st.cat).Clicked() {
					st.cat = i
				}
			}
		})
		if st.cat >= len(st.cats) {
			return
		}
		subs := st.cats[st.cat].Children
		ui.GridView(c.Key("subs-"+st.cats[st.cat].ID), nil, len(subs), 110, 120, func(i int) {
			sub := subs[i]
			tile := ui.Column(c).Grow(1).Center().Gap(8).Radius(8).Cursor(ui.CursorPointer).Label(sub.Name)
			if tile.Hovered() {
				tile.Background(t.SurfaceHover)
			}
			tile.OnClick(func() {
				st.sub = &sub
				st.area = newRoomList(func(ctx context.Context, page int) (site.RoomPage, error) {
					return s.CategoryRooms(ctx, sub, page)
				})
			}).Children(func() {
				if sub.Pic != "" {
					netimage.Image(c, sub.Pic, netimage.Options{MaxSide: 160}).Size(64, 64).Radius(12)
				} else {
					ui.Box(c).Size(64, 64).Radius(12).Background(t.Surface).Center().Children(func() {
						ui.Text(c, firstRune(sub.Name)).FontSize(24).TextColor(t.TextMuted)
					})
				}
				ui.Text(c, sub.Name).FontSize(12).SingleLine().Ellipsis("…")
			})
		}).Grow(1).Padding(0, 16, 24, 8).Gap(8)
	})
}

func (a *App) searchView(c *ui.Context, s site.Site, st *siteState) {
	ui.Row(c).Padding(4, 24, 16).Gap(8).AlignItems(ui.Center).Children(func() {
		if ui.SearchField(c.Key("q-"+s.ID()), &st.query).Placeholder("搜索" + s.Name() + "直播间").Width(320).Radius(pillRadius).Submitted() {
			q := strings.TrimSpace(st.query)
			if q != "" {
				st.searched = q
				st.search = newRoomList(func(ctx context.Context, page int) (site.RoomPage, error) {
					return s.Search(ctx, q, page)
				})
			}
		}
		ui.Spacer(c)
		ui.TextInput(c.Key("rid-"+s.ID()), &st.roomID).Placeholder("房间号").Width(140).Radius(pillRadius).PaddingX(14)
		if pill(ui.PrimaryButton(c.Key("open-rid"), "打开房间")).Disabled(strings.TrimSpace(st.roomID) == "").Clicked() {
			id := strings.TrimSpace(st.roomID)
			a.openRoom(s, site.Room{ID: id, Title: id, User: id})
		}
	})
	if st.search == nil {
		ui.Column(c).Grow(1).Center().Children(func() {
			emptyNote(c, "输入关键词后按回车搜索，或在右边填房间号直接打开")
		})
		return
	}
	a.rooms(c, s, st.search)
}

func firstRune(s string) string {
	for _, r := range s {
		return string(r)
	}
	return ""
}
