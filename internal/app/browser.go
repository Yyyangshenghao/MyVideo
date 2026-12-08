package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"myvideo/internal/site"
	"myvideo/internal/vod"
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
	empty   string // what an empty list says, if not the default
}

func newRoomList(fetch func(ctx context.Context, page int) (site.RoomPage, error)) *roomList {
	return &roomList{fetch: fetch, more: true, seen: map[string]bool{}}
}

// siteState is what the browser shows of one site.
type siteState struct {
	recommend *roomList
	followed  *roomList // nil until shown, and again for another account
	followAs  string    // the account followed lists
	cats      []site.Category
	catsErr   error
	catsBusy  bool
	cat       int
	sub       *site.SubCategory
	area      *roomList
	query     string
	searched  string
	search    *roomList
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
	a.frame++
	defer a.swipesOutOfSight()
	if sw := a.fullSwipe(); sw != nil {
		c.OnWindowShortcut(0, ui.KeyEscape, sw.toggleFull)
		ui.Column(c).Fill().Background(colSidebar).Children(func() {
			a.swipeView(c, sw.st, sw.list)
		})
		a.verifyView(c)
		return
	}
	t := c.Theme()
	p := a.cur
	// The title bar is hidden: this row is where the window drags. On
	// macOS the switcher starts after the traffic lights.
	left, right := leadingInset(c)+8, float32(24)
	if ownControls {
		left, right = 20, 8 // the window's buttons sit at the right corner
	}
	a.platformShortcuts(c)
	ui.Column(c).Fill().Background(t.Background).Children(func() {
		ui.Row(c).Height(52).Shrink(0).Padding(0, right, 0, left).Gap(12).AlignItems(ui.Center).DragWindow().Children(func() {
			a.platformPill(c)
			ui.Spacer(c)
			a.searchBox(c, p)
			a.accountButton(c)
			windowControls(c, a.win)
		})
		a.pageChips(c, p)
		a.pageView(c, p)
	})
	a.platformMenu(c, left)
	a.manageSheet(c)
	a.loginSheet(c)
	a.verifyView(c)
}

// pageChips are the platform's pages under the title bar: its feeds of
// videos, then its live rooms and their areas.
func (a *App) pageChips(c *ui.Context, p *platform) {
	names := p.pageNames()
	if len(names) < 2 {
		return
	}
	ui.Row(c).Wrap().Shrink(0).Padding(4, 24, 16-cardPadTop).Gap(8).AlignItems(ui.Center).Children(func() {
		split := -1
		if p.vod != nil && p.live != nil {
			split = p.feeds() // the live pages, after the videos
		}
		if chips(c, "pages-"+p.id, &p.page, split, names...) {
			if p.vod != nil {
				p.vod.author = nil
			}
			if p.page == p.followPage() {
				a.state(p.live).followed = nil // who is live has changed since
			}
		}
	})
}

// pageView is the page of p that shows.
func (a *App) pageView(c *ui.Context, p *platform) {
	nf := p.feeds()
	switch {
	case p.page < nf:
		p.vod.feed = p.page
		a.vodView(c, p.vod)
	case p.page >= p.pageCount() && !p.liveSearch && p.vod != nil:
		p.vod.feed = nf // vodView shows what the search found
		a.vodView(c, p.vod)
	case p.page >= p.pageCount():
		a.searchView(c, p, a.state(p.live))
	case p.page == nf:
		a.rooms(c, p.live, a.state(p.live).recommend)
	case p.page == p.followPage():
		a.followView(c, p)
	default:
		a.areas(c, p.live, a.state(p.live))
	}
}

// followView is the rooms the platform's account follows, live first;
// signed out, it asks to sign in.
func (a *App) followView(c *ui.Context, p *platform) {
	st := a.state(p.live)
	auth := p.auth()
	var acct vod.Account
	signed := auth == nil
	if auth != nil {
		acct, signed = auth.Account()
	}
	if !signed {
		st.followed = nil
		emptyState(c, "follow-login", iconEmptyLogin, "登录"+p.name+"后才能看「关注」", func() {
			if pill(ui.PrimaryButton(c.Key("follow-login-"+p.id), "扫码登录")).Clicked() {
				a.loginTo(p)
			}
		})
		return
	}
	if st.followed == nil || st.followAs != acct.ID {
		f := p.follows()
		st.followed, st.followAs = newRoomList(f.Followed), acct.ID
		st.followed.empty = "还没有关注的主播"
	}
	a.rooms(c, p.live, st.followed)
}

// searchBox is the search in the title bar: of rooms while the platform
// shows live rooms, else of its videos.
func (a *App) searchBox(c *ui.Context, p *platform) {
	if !p.onLive() {
		vs := p.vod
		if ui.SearchField(c.Key("vq-"+p.id), &vs.query).Placeholder("搜索" + p.name + "视频，或粘贴链接").
			Label("搜索视频").Width(280).Radius(pillRadius).Submitted() {
			a.submitSearch(vs)
			if vs.feed >= p.feeds() {
				p.showSearch(false)
				vs.author = nil
			}
		}
		return
	}
	s, st := p.live, a.state(p.live)
	if ui.SearchField(c.Key("q-"+p.id), &st.query).Placeholder("搜索" + p.name + "直播间或房间号").
		Label("搜索直播间").Width(280).Radius(pillRadius).Submitted() {
		q := strings.TrimSpace(st.query)
		if q == "" {
			return
		}
		st.searched = q
		st.search = newRoomList(func(ctx context.Context, page int) (site.RoomPage, error) {
			return s.Search(ctx, q, page)
		})
		p.showSearch(true)
	}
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
	if len(l.rooms) == 0 && l.err == nil && (l.loading || l.more) {
		a.more(l)
		skeletonGrid(c, fmt.Sprintf("skel-%p", l), roomText)
		return
	}
	if len(l.rooms) == 0 {
		key := fmt.Sprintf("empty-%p", l)
		switch {
		case l.err != nil:
			emptyState(c, key, iconEmptyError, l.err.Error(), func() {
				if pill(ui.Button(c.Key("retry"), "重试")).Clicked() {
					l.reset()
					a.more(l)
				}
			})
		case l.loading || l.more:
			a.more(l)
			ui.Column(c.Key(key)).Grow(1).Center().Children(func() { ui.Spinner(c) })
		case l.empty != "":
			emptyState(c, key, iconEmptyLive, l.empty)
		default:
			emptyState(c, key, iconEmptyLive, "这里暂时没有开播的直播间")
		}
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
	cardGrid(c, ui.GridView(c.Key(fmt.Sprintf("grid-%p", l)), &l.grid, n, cardMin, cardRowHeight(c, roomText), func(i int) {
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
	}))
}

func (a *App) roomCard(c *ui.Context, s site.Site, r site.Room) {
	t := c.Theme()
	card, hovered := coverCard(c, r.Title)
	card.OnClick(func() { a.openRoom(s, r) }).Children(func() {
		ui.Box(c).AspectRatio(16.0 / 9).Radius(6).Clip().Background(t.Surface).MarginBottom(6).Children(func() {
			cover(c, r.Cover, hovered)
			if r.Offline {
				offlineBadge(c).Absolute().Left(6).Bottom(6)
			} else {
				liveBadge(c, count(r.Online)).Absolute().Left(6).Bottom(6)
			}
			coverPlay(c, hovered)
		})
		ui.Text(c, r.Title).FontSize(14).FontWeight(700).SingleLine().Ellipsis("…")
		ui.Text(c, r.User).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
	})
}

func (a *App) areas(c *ui.Context, s site.Site, st *siteState) {
	t := c.Theme()
	if st.cats == nil {
		if st.catsErr != nil {
			emptyState(c, "cats-err", iconEmptyError, st.catsErr.Error(), func() {
				if pill(ui.Button(c.Key("cats-retry"), "重试")).Clicked() {
					st.catsErr = nil
				}
			})
			return
		}
		ui.Column(c.Key("cats-wait")).Grow(1).Center().Gap(10).Children(func() {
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
		ui.Row(c).Padding(4, 24, 16-cardPadTop).Gap(16).AlignItems(ui.Center).Children(func() {
			if backPill(c.Key("back"), "全部分区").Clicked() {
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
	ui.Row(c).Grow(1).Basis(0).MinHeight(0).Clip().AlignItems(ui.Stretch).Children(func() {
		ui.Scroll(c.Key("cat-list")).Width(148).Shrink(0).Padding(cardPadTop, 8, 16, 16).Gap(2).Children(func() {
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
				var pic ui.Element
				if sub.Pic != "" {
					pic = netimage.Image(c, sub.Pic, netimage.Options{MaxSide: 160}).Size(64, 64).Radius(12)
				} else {
					pic = ui.Box(c).Size(64, 64).Radius(12).Background(t.Surface).Center().Children(func() {
						ui.Text(c, firstRune(sub.Name)).FontSize(24).TextColor(t.TextMuted)
					})
				}
				z := float32(1)
				if tile.Hovered() {
					z = 1.08
				}
				z = pic.AnimateTo("zoom", z, coverZoom)
				pic.Scale(z, z)
				ui.Text(c, sub.Name).FontSize(12).SingleLine().Ellipsis("…")
			})
		}).Grow(1).Padding(cardPadTop, 16, 24, 8).Gap(8)
	})
}

// searchView is what the search in the title bar found; a number is
// also a room to open.
func (a *App) searchView(c *ui.Context, p *platform, st *siteState) {
	s := p.live
	if st.search == nil {
		emptyState(c, "live-search-hint", iconEmptySearch, "在右上角输入关键词或房间号，按回车搜索")
		return
	}
	q := st.searched
	ui.Row(c).Padding(4, 24, 16-cardPadTop).Gap(16).AlignItems(ui.Center).Children(func() {
		pageTitle(c, "搜索“"+q+"”").Shrink(1)
		if clearSearch(c, "clear-live").Clicked() {
			st.query = ""
			p.closeSearch()
		}
		if digits(q) {
			if pill(ui.PrimaryButton(c.Key("open-rid"), "打开房间 "+q)).Clicked() {
				a.openRoom(s, site.Room{ID: q, Title: q, User: q})
			}
		}
	})
	a.rooms(c, s, st.search)
}

// digits reports whether s is a number, as a room's.
func digits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

func firstRune(s string) string {
	for _, r := range s {
		return string(r)
	}
	return ""
}
