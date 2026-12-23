package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	netimage "myvideo/internal/pics"
	"myvideo/internal/site"
	"myvideo/internal/vod"
)

// roomList is a list of rooms read a page at a time, by number.
type roomList struct {
	pager[site.Room]
	fetch func(ctx context.Context, page int) (site.RoomPage, error)
	page  int
	more  bool
	empty string // what an empty list says, if not the default

	sections bool         // 关注 / 历史: under 特别关注, 直播中 and 未开播
	oneArea  bool         // one area's rooms: their area goes without saying
	followed bool         // the account's followed: they need no mark of it
	rows     ui.ListState // the sections' scroll

	// Kept fresh (keepFresh): read again once stale old (0 for never on
	// its own), and swapped in wherever it is scrolled if anywhere, else
	// with its first room in view.
	stale        time.Duration
	anywhere     bool
	readAt       time.Time   // when its first page was read last
	due          bool        // to be read again as it next shows (expire)
	revalidating bool        // read again in the background now
	fresh        *freshRooms // read again, waiting to be swapped in
	topInView    bool        // its first room showed in the last frame
}

func newRoomList(fetch func(ctx context.Context, page int) (site.RoomPage, error)) *roomList {
	l := &roomList{fetch: fetch, more: true}
	l.pager.reset()
	return l
}

// siteState is what the browser shows of one site.
type siteState struct {
	recommend *roomList
	followed  *roomList // nil until shown, and again for another account
	followAs  string    // the account followed lists
	watched   *roomList // the rooms watched lately, as followed
	watchedAs string
	cats      []site.Category
	catsErr   error
	catsBusy  bool
	cat       int
	sub       *site.SubCategory
	area      *roomList
	query     string
	searched  string
	search    *roomList
	searches  map[string]*roomList // what each query searched in this run found
}

func (a *App) state(s site.Site) *siteState {
	st := a.sites[s.ID()]
	if st == nil {
		st = &siteState{recommend: newRoomList(s.Recommend)}
		st.recommend.stale = recommendPageFresh
		a.sites[s.ID()] = st
	}
	return st
}

// more loads l's next page.
func (a *App) more(l *roomList) {
	if !l.more {
		return
	}
	page, hasMore := l.page+1, false
	l.pager.fetch(a.win.Update, func(r site.Room) string { return r.ID }, func(ctx context.Context) ([]site.Room, error) {
		p, err := l.fetch(ctx, page)
		hasMore = p.HasMore
		return p.Rooms, err
	}, func(added int, err error) {
		if err != nil {
			l.more = false
			return
		}
		l.page = page
		if page == 1 {
			l.readAt = time.Now()
		}
		preloadCovers(roomCovers(l.items[len(l.items)-added:]), page > 1)
		// A page of only rooms already shown would load forever.
		l.more = hasMore && added > 0
	})
}

func roomCovers(rs []site.Room) []string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = r.Cover
	}
	return out
}

// settled reports whether l was read, as far as it shows, rooms or none:
// not being read, nor failed.
func (l *roomList) settled() bool {
	return l.err == nil && !l.loading && (len(l.items) > 0 || !l.more)
}

func (l *roomList) reset() {
	l.pager.reset()
	l.page, l.more = 0, true
	l.fresh, l.due = nil, false // what was read again before is older than what comes now
}

func (a *App) view(c *ui.Context) {
	devFrame("主窗口")
	a.fitContent(c, browserLeast)
	centerLights(c, a.win, titleBarH)
	a.frame++
	defer a.swipesOutOfSight()
	// The root is clear for the swipe page's picture layer (native.go), the
	// window's background painted around it; what it holds takes appTheme.
	c.SetTheme(playerTheme)
	a.surface.begin(a.win)
	defer a.surface.end()
	a.surface.off = a.login != nil || a.verify != nil // their web pages sit under the layer
	full, bg := a.fullSwipe(), appTheme.Background
	if full != nil {
		bg = colSidebar
	}
	a.surface.background(c, bg)
	id := ""
	switch {
	case full != nil:
		id = full.st.p.ID()
	case a.cur != nil:
		id = a.cur.id
	}
	ui.Themed(c, themeFor(id)).Fill().Background(ui.Transparent).Children(func() { a.browserView(c, full) })
}

// browserView is the browser's content: full, the swipe page filling it.
func (a *App) browserView(c *ui.Context, full *swipePane) {
	if sw := full; sw != nil {
		c.OnWindowShortcut(0, ui.KeyEscape, sw.toggleFull)
		ui.Column(c).Fill().Children(func() {
			a.swipeView(c, sw.st, sw.list)
		})
		a.verifyView(c)
		return
	}
	p := a.cur
	// The title bar is hidden: this row is where the window drags. On
	// macOS the switcher starts after the traffic lights.
	left, right := leadingInset(c)+8, float32(24)
	if ownControls {
		left, right = 20, 8 // the window's buttons sit at the right corner
	}
	a.platformShortcuts(c)
	a.browserKeys(c)
	ui.Column(c).Fill().Children(func() {
		a.topBar(c, p, left, right)
		if p.inMine() {
			a.mineHeader(c, p)
		}
		a.pageView(c, p)
	})
	a.platformMenu(c, left)
	a.windowsPanel(c, right)
	a.followsPanel(c, right)
	a.historyPanel(c, right)
	a.minePanel(c, right)
	a.settingsSheet(c)
	a.loginSheet(c)
	a.updateDialog(c)
	a.verifyView(c)
	a.toastView(c)
}

// The browser's top bar: the title row the window drags by, with the
// platform's pages (or, for a platform whose pages come in groups, its
// groups) as tabs in it, and for grouped pages a row of the group's pages
// under it. Neither row comes or goes, nor changes height, going from page
// to page of the groups: that moves the tabs' underline and the content,
// nothing else. 搜索, of no group, has no row of pages to keep a place for:
// under the title row it has the gap a platform without groups has, its
// search up where the chips would be rather than under an empty band.
const (
	titleBarH = 52
	subBarH   = 44 // its chips, 4 down, and 8 under them
)

// topBar is the bar over the browser's pages; left and right are the
// insets of the title row, clear of the window's buttons.
func (a *App) topBar(c *ui.Context, p *platform, left, right float32) {
	gs := p.pageGroups()
	grouped := len(gs) > 1
	ui.Column(c.Key("top-bar")).Shrink(0).Children(func() {
		ui.Row(c).Height(titleBarH).Shrink(0).Padding(0, right, 0, left).Gap(12).AlignItems(ui.Center).DragWindow().Children(func() {
			a.platformPill(c)
			if grouped {
				a.groupBar(c, p, gs)
			} else {
				a.pageTabs(c, p)
			}
			ui.Spacer(c)
			a.updateButton(c)
			a.followsButton(c)
			a.historyButton(c)
			a.windowsButton(c)
			a.accountButton(c)
			windowControls(c, a.win)
		})
		if grouped && !p.onSearch() {
			a.subBar(c, p, gs)
		} else {
			ui.Box(c).Height(16 - cardPadTop).Shrink(0)
		}
	})
}

// pageTabs are the pages of a platform whose pages come in no groups, as
// tabs in the title row: none chosen while a search shows.
func (a *App) pageTabs(c *ui.Context, p *platform) {
	names := p.pageNames()
	if len(names) < 2 {
		return
	}
	chosen := p.page
	if chosen >= len(names) {
		chosen = -1
	}
	if groupTabs(c, "pages-"+p.id, &chosen, names...) {
		p.page = chosen
		a.pageShown(p)
	}
}

// curGroup is the group of gs the page of p is in, and where in it: -1
// for a search's results, of no group.
func curGroup(p *platform, gs []pageGroup) (cur, sub int) {
	for i, g := range gs {
		for j, n := range g.pages {
			if n == p.page {
				return i, j
			}
		}
	}
	return -1, -1
}

// inMine says whether the page of p is one of 我的 (an uploader opened
// from it is not).
func (p *platform) inMine() bool {
	if p.vod != nil && p.vod.author != nil {
		return false
	}
	gs := p.pageGroups()
	cur, _ := curGroup(p, gs)
	return cur >= 0 && p.mineGroup(gs[cur])
}

// onSearch says whether 搜索 shows, or what it led to (an uploader opened
// from what it found).
func (p *platform) onSearch() bool { return p.page >= p.pageCount() }

// groupBar is the groups of p's pages as tabs in the title row; a group
// chosen comes back to the page last shown of it.
func (a *App) groupBar(c *ui.Context, p *platform, gs []pageGroup) {
	cur, _ := curGroup(p, gs)
	if cur >= 0 {
		if p.lastIn == nil {
			p.lastIn = map[string]int{}
		}
		p.lastIn[gs[cur].name] = p.page
	}
	names := make([]string, len(gs))
	for i, g := range gs {
		names[i] = g.name
	}
	chosen := cur
	if groupTabs(c, "groups-"+p.id, &chosen, names...) {
		g := gs[chosen]
		p.page = g.pages[0]
		if last, ok := p.lastIn[g.name]; ok {
			p.page = last
		}
		a.pageShown(p)
	}
}

// subBar is the row under the title row: the pages of the group showing
// as chips, fading in over those of the group before. It keeps its height
// with nothing in it, for a group of one page.
func (a *App) subBar(c *ui.Context, p *platform, gs []pageGroup) {
	cur, sub := curGroup(p, gs)
	ui.Box(c.Key("sub-bar")).Height(subBarH).Shrink(0).Clip().Children(func() {
		if cur < 0 || len(gs[cur].pages) < 2 {
			return
		}
		g := gs[cur]
		ui.Row(c.Key("sub-bar-" + p.id + "-" + g.name)).Absolute().Left(24).Right(24).Top(4).Height(32).AlignItems(ui.Center).
			Transition(chipsEnter).Children(func() {
			if chips(c, "pages-"+p.id+"-"+g.name, &sub, -1, g.labels...) {
				p.page = g.pages[sub]
				a.pageShown(p)
			}
		})
	})
}

// pageShown readies the page of p just chosen: a feed shows its list
// rather than an uploader opened from it, and followed rooms and rooms
// watched are read again, as they will have changed since, shown as they
// were meanwhile (keepFresh).
func (a *App) pageShown(p *platform) {
	if p.vod != nil {
		p.vod.author = nil
		p.vod.discover.reroll()
	}
	st := a.state(p.live)
	switch p.page {
	case p.followPage():
		st.followed = expireOrDrop(st.followed)
	case p.historyPage():
		st.watched = expireOrDrop(st.watched)
	}
}

// expireOrDrop has l read again as it next shows, what it shows kept
// meanwhile; one whose read failed is dropped, read anew as it shows, as
// its error says nothing worth keeping.
func expireOrDrop(l *roomList) *roomList {
	if l == nil || l.err != nil {
		return nil
	}
	l.expire()
	return l
}

// refreshable is the list of videos the page of p shows, when it is a
// feed's grid a refresh can read anew; nil otherwise.
func (a *App) refreshable(p *platform) *videoList {
	if p.vod == nil || p.page >= p.feeds() || p.vod.author != nil {
		return nil
	}
	f := p.vod.p.Feeds()[p.page]
	if f.Swipe {
		return nil
	}
	if f.NeedsLogin && p.vod.auth != nil {
		if _, ok := p.vod.auth.Account(); !ok {
			return nil
		}
	}
	return p.vod.list(f)
}

// refreshCorner shows page with a refresh button in its bottom right
// corner, light and see-through, half there: it comes out in full as the
// pointer comes near.
func refreshCorner(c *ui.Context, reset func(), page func()) {
	const zoneW, zoneH = 160, 120 // how near the corner the pointer brings it out
	box := ui.Column(c.Key("refresh-corner")).Grow(1).Basis(0).MinHeight(0)
	x, y, over := box.PointerPosition()
	b := box.Bounds()
	near := over && x >= b.W-zoneW && y >= b.H-zoneH
	box.Children(func() {
		page()
		btn := ui.ButtonBase(c.Key("feed-refresh")).Absolute().Right(24).Bottom(24).ZIndex(10).
			Size(36, 36).Radius(18).Cursor(ui.CursorPointer).Label("刷新").Tooltip("刷新（" + cmdName("R") + "）").Transition(hoverFade)
		shown := float32(0.4)
		if near {
			shown = 1
		}
		shown = btn.AnimateTo("shown", shown, ui.Animation{Duration: 180 * time.Millisecond})
		bg := ui.RGBA(255, 255, 255, 0.12)
		switch {
		case btn.Pressed():
			bg = ui.RGBA(255, 255, 255, 0.28)
		case btn.Hovered():
			bg = ui.RGBA(255, 255, 255, 0.2)
		}
		btn.Background(bg).Border(1, ui.RGBA(255, 255, 255, 0.18)).TextColor(colOnMedia).
			Opacity(shown).Translate(0, (1-shown)*8).Center().Children(func() {
			ui.Icon(c, iconReload).Size(18, 18)
		})
		if btn.Clicked() {
			reset() // and back to the top
		}
	})
}

// pageView is the page of p that shows.
func (a *App) pageView(c *ui.Context, p *platform) {
	nf := p.feeds()
	switch {
	case p.page < nf:
		p.vod.feed = p.page
		if l := a.refreshable(p); l != nil {
			f := p.vod.p.Feeds()[p.page]
			refreshCorner(c, func() { p.vod.refreshFeed(f) }, func() { a.vodView(c, p.vod) })
			return
		}
		a.vodView(c, p.vod)
	case p.page >= p.pageCount() && !p.liveSearch && p.vod != nil && p.vod.author != nil:
		p.vod.feed = nf
		a.vodView(c, p.vod) // an uploader opened from what the search found
	case p.page >= p.pageCount():
		if p.vod != nil {
			p.vod.feed = nf
		}
		a.searchPage(c, p)
	case p.page == nf:
		a.rooms(c, p.live, a.state(p.live).recommend)
	case p.page == p.followPage():
		a.followView(c, p)
	case p.page == p.historyPage():
		a.historyView(c, p)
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
			if iconPill(c.Key("follow-login-"+p.id), iconQR, "扫码登录", true).Clicked() {
				a.loginTo(p)
			}
		})
		return
	}
	if st.followed == nil || st.followAs != acct.ID {
		f := p.follows()
		st.followed, st.followAs = newRoomList(f.Followed), acct.ID
		st.followed.empty = "还没有关注的主播"
		st.followed.sections, st.followed.followed = true, true
		st.followed.stale, st.followed.anywhere = followPageFresh, true
	}
	a.rooms(c, p.live, st.followed)
}

// historyView is the rooms the platform's account watched lately; signed
// out, it asks to sign in.
func (a *App) historyView(c *ui.Context, p *platform) {
	st := a.state(p.live)
	auth := p.auth()
	var acct vod.Account
	signed := auth == nil
	if auth != nil {
		acct, signed = auth.Account()
	}
	if !signed {
		st.watched = nil
		emptyState(c, "history-login", iconEmptyLogin, "登录"+p.name+"后才能看「历史」", func() {
			if iconPill(c.Key("history-login-"+p.id), iconQR, "扫码登录", true).Clicked() {
				a.loginTo(p)
			}
		})
		return
	}
	if st.watched == nil || st.watchedAs != acct.ID {
		st.watched, st.watchedAs = newRoomList(p.histories().History), acct.ID
		st.watched.empty = "还没有看过的直播间"
		st.watched.sections, st.watched.anywhere = true, true
	}
	a.rooms(c, p.live, st.watched)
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
	if l.settled() {
		a.keepFresh(c, l)
	}
	if len(l.items) == 0 && l.err == nil && (l.loading || l.more) {
		a.more(l)
		skeletonGrid(c, fmt.Sprintf("skel-%p", l), roomText)
		return
	}
	if len(l.items) == 0 {
		key := fmt.Sprintf("empty-%p", l)
		switch {
		case l.err != nil:
			emptyState(c, key, iconEmptyError, humanErr(l.err), func() {
				if iconPill(c.Key("retry"), iconReload, "重试", false).Clicked() {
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
	if l.sections {
		a.roomSections(c, s, l)
		return
	}
	l.topInView = false // till its first room is built, below
	n := len(l.items)
	tail := l.more || l.err != nil
	if tail {
		n++
	}
	l.grid.Key = func(i int) any {
		if i < len(l.items) {
			return l.items[i].ID
		}
		return "tail"
	}
	cardGrid(c, func() ui.Element {
		return ui.GridView(c.Key(fmt.Sprintf("grid-%p", l)), &l.grid, n, gridMin(c, cardMin), cardRowHeight(c, roomText), func(i int) {
			if i >= len(l.items) {
				a.roomsTail(c, l)
				return
			}
			if card := a.roomCard(c, s, l, l.items[i]); i == 0 {
				l.topInView = card.InViewAmount(1) // all of it: at the top, not a sliver at the edge
			}
		})
	})
}

// roomsTail is the end of a list of rooms with more to read: it reads the
// next page as it shows, or offers to try again.
func (a *App) roomsTail(c *ui.Context, l *roomList) {
	ui.Column(c).Grow(1).Center().Padding(12, 0).Children(func() {
		if l.err != nil {
			if iconPill(c.Key("more-retry"), iconReload, "加载失败，重试", false).Clicked() {
				l.more, l.err = true, nil
				a.more(l)
			}
			return
		}
		a.more(l) // the tail shows: read the next page
		ui.Spinner(c)
	})
}

// roomRow is a row of a list of rooms in sections: a section's heading
// and how many rooms are under it, or the rooms of a row of cards, by
// their index in the list.
type roomRow struct {
	head  string
	n     int
	rooms []int
}

// roomSections are the sections a list of rooms shows in: 特别关注, then
// those on air, then those off air, each in the list's order.
var roomSections = []string{"特别关注", "直播中", "未开播"}

// roomSectionRows lays rs out as the headings of roomSections and rows of
// cols cards under each; special tells the rooms marked 特别关注. A
// section with no room has no heading.
func roomSectionRows(rs []site.Room, cols int, special func(site.Room) bool) []roomRow {
	in := make([][]int, len(roomSections))
	for i, r := range rs {
		k := 1
		switch {
		case special(r):
			k = 0
		case r.Offline:
			k = 2
		}
		in[k] = append(in[k], i)
	}
	var rows []roomRow
	for k, is := range in {
		if len(is) == 0 {
			continue
		}
		rows = append(rows, roomRow{head: roomSections[k], n: len(is)})
		for j := 0; j < len(is); j += cols {
			rows = append(rows, roomRow{rooms: is[j:min(j+cols, len(is))]})
		}
	}
	return rows
}

// roomSections shows l under the headings of roomSections, loading pages
// as it scrolls.
func (a *App) roomSections(c *ui.Context, s site.Site, l *roomList) {
	t := c.Theme()
	cols := gridCols(c, cardMin)
	rows := roomSectionRows(l.items, cols, func(r site.Room) bool { return a.followMark(s.ID(), r.ID) == markSpecial })
	n := len(rows)
	if l.more || l.err != nil {
		n++
	}
	l.rows.Key = func(i int) any {
		if i >= len(rows) {
			return "tail"
		}
		r := rows[i]
		if r.head != "" {
			return "h:" + r.head
		}
		return fmt.Sprintf("r:%d:%s", cols, l.items[r.rooms[0]].ID)
	}
	cardGrid(c, func() ui.Element {
		return ui.List(c.Key(fmt.Sprintf("sections-%p", l)), &l.rows, n, func(i int) {
			if i >= len(rows) {
				a.roomsTail(c, l)
				return
			}
			r := rows[i]
			if r.head != "" {
				ui.Row(c).Padding(i0(i, 4, 18), 8, 4).Gap(8).AlignItems(ui.Baseline).Children(func() {
					ui.Text(c, r.head).FontSize(16).FontWeight(700).SingleLine()
					ui.Text(c, fmt.Sprintf("%d 位主播", r.n)).FontSize(12).FontFeatures("tnum").TextColor(t.TextMuted).SingleLine()
				})
				return
			}
			ui.Row(c).Gap(cardGap).Children(func() {
				for k := 0; k < cols; k++ {
					ui.Column(c.Key(fmt.Sprint("cell-", k))).Grow(1).Basis(0).MinWidth(0).Children(func() {
						if k < len(r.rooms) {
							a.roomCard(c, s, l, l.items[r.rooms[k]])
						}
					})
				}
			})
		})
	})
}

// roomCard is a room of l (nil when of no list) as a card: its area in
// the cover's top left, whether the account follows the streamer in the
// top right, and its heat, or a darkened cover and 未开播 when off air.
func (a *App) roomCard(c *ui.Context, s site.Site, l *roomList, r site.Room) ui.Element {
	t := c.Theme()
	card, hovered := coverCard(c, r.Title)
	a.playOnClick(card, func() { a.openRoom(s, r) }).Children(func() {
		ui.Box(c).AspectRatio(16.0 / 9).Radius(6).Clip().Background(t.Surface).MarginBottom(roomCoverGap).Children(func() {
			cover(c, r.Cover, hovered)
			if r.Offline {
				ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(colOfflineDim).IgnoreInput(true)
			}
			// Over the cover's shade, as a video's counts: its heat after the
			// red dot (未开播 off air) and its area, no chips on the picture.
			coverShade(c)
			ui.Row(c).Absolute().Left(8).Right(8).Bottom(6).Gap(10).AlignItems(ui.Center).IgnoreInput(true).Children(func() {
				if r.Offline {
					coverText(c, "未开播").FontWeight(700)
				} else {
					ui.Row(c).Gap(5).AlignItems(ui.Center).Shrink(0).Children(func() {
						ui.Box(c).Size(6, 6).Radius(3).Background(colLive)
						coverText(c, count(r.Online)).FontWeight(700)
					})
				}
				ui.Box(c).Grow(1)
				if r.Area != "" && (l == nil || !l.oneArea) {
					coverText(c, r.Area).Shrink(1).Ellipsis("…")
				}
			})
			switch a.followMark(s.ID(), r.ID) {
			case markSpecial:
				followBadge(c, true).Absolute().Right(6).Top(6)
			case markFollowed:
				if l == nil || !l.followed {
					followBadge(c, false).Absolute().Right(6).Top(6)
				}
			}
			coverPlay(c, hovered)
		})
		title := t.Text
		if r.Offline {
			title = t.TextMuted
		}
		info := func() {
			ui.Text(c, r.Title).FontSize(14).FontWeight(700).TextColor(title).SingleLine().Ellipsis("…")
			ui.Text(c, r.User).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
		}
		if r.Avatar == "" {
			info()
			return
		}
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			// The circle holds the place while the avatar comes.
			ui.Box(c).Size(34, 34).Radius(17).Shrink(0).Clip().Background(t.Surface).Children(func() {
				avatarImage(c, r.Avatar, 34)
			})
			ui.Column(c).Grow(1).Shrink(1).Gap(2).Children(info)
		})
	})
	return card
}

// errNoCategories is a site's areas read with none in them: shown as an
// error with 重试, as a nil st.cats with no error would be read again at
// once, frame after frame.
var errNoCategories = errors.New("暂时没有分区")

// catsRead keeps what reading the site's areas gave.
func (st *siteState) catsRead(cats []site.Category, err error) {
	if err == nil && len(cats) == 0 {
		cats, err = nil, errNoCategories
	}
	st.cats, st.catsErr, st.catsBusy = cats, err, false
}

func (a *App) areas(c *ui.Context, s site.Site, st *siteState) {
	t := c.Theme()
	if st.cats == nil {
		if st.catsErr != nil {
			emptyState(c, "cats-err", iconEmptyError, humanErr(st.catsErr), func() {
				if iconPill(c.Key("cats-retry"), iconReload, "重试", false).Clicked() {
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
					ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
					defer cancel()
					cats, err := s.Categories(ctx)
					a.win.Update(func() { st.catsRead(cats, err) })
				}()
			}
		})
		return
	}
	if st.sub != nil {
		ui.Row(c).Padding(4, 24, 16-cardPadTop).Gap(16).AlignItems(ui.Center).Children(func() {
			if backPill(c.Key("back"), "返回全部分区").Clicked() {
				st.sub, st.area = nil, nil
			}
			if st.sub != nil {
				ui.Row(c).Gap(12).AlignItems(ui.Center).Shrink(1).Children(func() {
					areaIcon(c, *st.sub, 32)
					pageTitle(c, st.sub.Name).Shrink(1)
				})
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
		ui.GridView(c.Key("subs-"+st.cats[st.cat].ID), nil, len(subs), 184, 64, func(i int) {
			sub := subs[i]
			tile := ui.Row(c).Grow(1).Padding(10, 12).Gap(12).AlignItems(ui.Center).Radius(10).
				Cursor(ui.CursorPointer).Label(sub.Name).Background(t.Surface).Transition(hoverFade)
			if tile.Hovered() {
				tile.Background(t.SurfaceHover)
			}
			tile.OnClick(func() {
				st.sub = &sub
				st.area = newRoomList(func(ctx context.Context, page int) (site.RoomPage, error) {
					return s.CategoryRooms(ctx, sub, page)
				})
				st.area.oneArea = true
			}).Children(func() {
				pic := areaIcon(c, sub, 44)
				z := float32(1)
				if tile.Hovered() {
					z = 1.08
				}
				z = pic.AnimateTo("zoom", z, coverZoom)
				pic.Scale(z, z)
				ui.Text(c, sub.Name).FontSize(13).FontWeight(700).Grow(1).Shrink(1).SingleLine().Ellipsis("…")
			})
		}).Grow(1).Padding(cardPadTop, 24, 24, 8).Gap(8)
	})
}

// areaIcon is a sub-area's picture, size square; its first character
// while it has none.
func areaIcon(c *ui.Context, sub site.SubCategory, size float32) ui.Element {
	t := c.Theme()
	r := size * 0.24
	if sub.Pic != "" {
		return netPic(c, sub.Pic, netimage.Options{MaxSide: 2 * int(size)}).Size(size, size).Radius(r).Shrink(0)
	}
	return ui.Box(c).Size(size, size).Radius(r).Shrink(0).Background(t.SurfacePressed).Center().Children(func() {
		ui.Text(c, firstRune(sub.Name)).FontSize(size * 0.4).FontWeight(700).TextColor(t.TextMuted)
	})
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
