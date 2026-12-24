package app

// 搜索's tabs, where a platform's search finds more than videos (B 站,
// 抖音): 综合 · 视频 · 番剧影视 · 直播 · 用户, as the platform's own search
// page. 综合 is what the platform's own ranking puts atop the videos for
// the query (an uploader with their latest videos, seasons, rooms on air;
// often nothing), then the videos; each of the others is all of its kind,
// and 视频 sorts and keeps lengths as the platform's filters do.

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	netimage "myvideo/internal/pics"
	"myvideo/internal/site"
	"myvideo/internal/vod"
)

type searchTab int

const (
	tabAll searchTab = iota
	tabVideos
	tabSeasons
	tabLive
	tabUsers
)

var searchTabNames = map[searchTab]string{tabAll: "综合", tabVideos: "视频", tabSeasons: "番剧影视", tabLive: "直播", tabUsers: "用户"}

// searchFound is what a query found on a platform's videos beyond the
// list of its videos (vodState.searches): its seasons, its accounts, its
// videos under each filter asked, and where 综合 is scrolled.
type searchFound struct {
	seasons  *videoList
	users    *userList
	filtered map[vod.SearchFilter]*videoList
	rows     ui.ListState
	top      *topList // 综合's cards atop the videos, where the platform ranks them
}

// userList is the accounts a search found, a page at a time.
type userList struct {
	pager[vod.User]
	fetch   func(ctx context.Context, cursor string) (vod.UserPage, error)
	next    string
	started bool
	grid    ui.GridState
}

func (l *userList) more() bool { return !l.started || l.next != "" }

// settled reports whether l's first page is in, or failed.
func (l *userList) settled() bool { return l.started && !l.loading }

func (a *App) loadUsers(l *userList) {
	if !l.more() {
		return
	}
	cursor, next := l.next, ""
	l.pager.fetch(a.win.Update, func(u vod.User) string { return u.ID }, func(ctx context.Context) ([]vod.User, error) {
		pg, err := l.fetch(ctx, cursor)
		next = pg.Next
		return pg.Users, err
	}, func(added int, err error) {
		l.started = true
		if err == nil {
			l.next = next
			if added == 0 {
				l.next = "" // a page of only those shown would load forever
			}
		}
	})
}

// searchTabs is the tabs of p's 搜索, in order; nil for a platform whose
// search finds only one kind, or only videos.
func searchTabs(p *platform) []searchTab {
	if p.vod == nil {
		return nil
	}
	tabs := []searchTab{tabAll, tabVideos}
	if _, ok := p.vod.p.(vod.SeasonSearcher); ok {
		tabs = append(tabs, tabSeasons)
	}
	if p.live != nil {
		tabs = append(tabs, tabLive)
	}
	if _, ok := p.vod.p.(vod.UserSearcher); ok {
		tabs = append(tabs, tabUsers)
	}
	if len(tabs) == 2 {
		return nil
	}
	return tabs
}

// searchTabOf is the tab p's 搜索 shows: 直播 while it searches rooms.
func searchTabOf(p *platform) searchTab {
	if p.liveSearch {
		return tabLive
	}
	return p.vod.tab
}

// chooseTab shows tab t of p's 搜索, at the query shown before: the rooms
// and the videos keep queries of their own, and the tab carries it over.
func (a *App) chooseTab(p *platform, t searchTab) {
	if t == tabLive {
		if q := p.vod.searched; q != "" {
			a.showSearchOf(p, true, q)
		} else {
			p.showSearch(true)
		}
		return
	}
	p.vod.tab = t
	if !p.liveSearch {
		return
	}
	if q := a.state(p.live).searched; q != "" && q != p.vod.searched {
		a.showSearchOf(p, false, q)
		return
	}
	p.showSearch(false)
}

// searchVideosOf is how p searches its videos alone: without the seasons
// where its search mixes them in.
func searchVideosOf(vp vod.Provider) func(ctx context.Context, keyword, cursor string) (vod.Page, error) {
	if ss, ok := vp.(vod.SeasonSearcher); ok {
		return ss.SearchVideos
	}
	return vp.Search
}

// found is what q found beyond its videos, made when first asked.
func (st *vodState) foundOf(q string) *searchFound {
	if f := st.found[q]; f != nil {
		return f
	}
	f := &searchFound{filtered: map[vod.SearchFilter]*videoList{}}
	vp := st.p
	if ss, ok := vp.(vod.SeasonSearcher); ok {
		f.seasons = newVideoList(func(ctx context.Context, cursor string) (vod.Page, error) { return ss.SearchSeasons(ctx, q, cursor) })
		f.seasons.poster = true
	}
	if us, ok := vp.(vod.UserSearcher); ok {
		f.users = &userList{fetch: func(ctx context.Context, cursor string) (vod.UserPage, error) { return us.SearchUsers(ctx, q, cursor) }}
		f.users.reset()
	}
	if st.found == nil {
		st.found = map[string]*searchFound{}
	}
	st.found[q] = f
	return f
}

// videoTabList is the list 视频 shows: the search's own under the
// default filter, else one under st.filter.
func (st *vodState) videoTabList() *videoList {
	fs, ok := st.p.(vod.FilterSearcher)
	if !ok || st.filter == (vod.SearchFilter{}) || st.search == nil {
		return st.search
	}
	f, q, filter := st.foundOf(st.searched), st.searched, st.filter
	l := f.filtered[filter]
	if l == nil {
		l = newVideoList(func(ctx context.Context, cursor string) (vod.Page, error) {
			return fs.SearchFiltered(ctx, q, filter, cursor)
		})
		f.filtered[filter] = l
	}
	return l
}

// liveFound is the rooms q found on p's live site, without showing them
// as 直播's search: the list 直播 shows for q, once searched there.
func (a *App) liveFound(p *platform, q string) *roomList {
	st := a.state(p.live)
	if l := st.searches[q]; l != nil {
		return l
	}
	search := p.searchRooms()
	l := newRoomList(func(ctx context.Context, page int) (site.RoomPage, error) { return search(ctx, q, page) })
	if st.searches == nil {
		st.searches = map[string]*roomList{}
	}
	st.searches[q] = l
	return l
}

// forgetFound lets go of what q found on p beyond its videos, to be
// searched again.
func (a *App) forgetFound(p *platform, q string) {
	delete(p.vod.found, q)
	if p.live != nil {
		ls := a.state(p.live)
		delete(ls.searches, q)
		if ls.searched == q && ls.search != nil {
			ls.search = a.liveFound(p, q) // 直播 shows it anew too
		}
	}
}

// reloadSearchTab reads again what the tab showing found.
func (a *App) reloadSearchTab(p *platform) {
	st := p.vod
	switch searchTabOf(p) {
	case tabVideos:
		if l := st.videoTabList(); l != nil {
			l.reset()
			l.grid = ui.GridState{}
		}
	case tabSeasons:
		if l := st.foundOf(st.searched).seasons; l != nil {
			l.reset()
			l.grid = ui.GridState{}
		}
	case tabUsers:
		if l := st.foundOf(st.searched).users; l != nil {
			l.pager.reset()
			l.next, l.started, l.grid = "", false, ui.GridState{}
		}
	default: // 综合: all of it
		q := st.searched
		a.forgetFound(p, q)
		if l := st.search; l != nil {
			l.reset()
		}
	}
}

// searchTabBar is p's tabs beside its search, as chips: the same look as
// the chips of a group's pages, as both choose what the page shows.
func (a *App) searchTabBar(c *ui.Context, p *platform, tabs []searchTab) {
	names := make([]string, len(tabs))
	chosen := 0
	for i, t := range tabs {
		names[i] = searchTabNames[t]
		if t == searchTabOf(p) {
			chosen = i
		}
	}
	if chips(c, "search-tabs-"+p.id, &chosen, -1, names...) { // as the pages' chips, the same choice of what to show
		a.chooseTab(p, tabs[chosen])
	}
}

// searchFilterBar is 视频's sorts and lengths, where the platform has them.
func (a *App) searchFilterBar(c *ui.Context, p *platform) {
	fs, ok := p.vod.p.(vod.FilterSearcher)
	if !ok {
		return
	}
	st := p.vod
	pick := func(key string, opts []vod.SearchOption, id *string) {
		chosen := 0
		names := make([]string, len(opts))
		for i, o := range opts {
			names[i] = o.Name
			if o.ID == *id {
				chosen = i
			}
		}
		if sortSwitch(c, key, &chosen, names...) {
			*id = opts[chosen].ID
		}
	}
	ui.Row(c).Padding(0, 24, 6).Gap(12).Wrap().AlignItems(ui.Center).Children(func() {
		pick("search-sort-"+p.id, fs.SearchSorts(), &st.filter.Sort)
		ui.Box(c).Size(1, 14).Background(c.Theme().Border)
		pick("search-len-"+p.id, fs.SearchDurations(), &st.filter.Duration)
	})
}

// searchTabView is what the tab of p's 搜索 showing found.
func (a *App) searchTabView(c *ui.Context, p *platform) {
	st := p.vod
	switch searchTabOf(p) {
	case tabVideos:
		a.searchFilterBar(c, p)
		a.videoGrid(c, st, st.videoTabList())
	case tabSeasons:
		a.videoGrid(c, st, st.foundOf(st.searched).seasons)
	case tabUsers:
		a.userGrid(c, p, st.foundOf(st.searched).users)
	default:
		a.searchAllView(c, p)
	}
}

// ---- 综合 ----

// topList is 综合's cards, read once, and lists of what they hold for the
// player to go on through: each uploader's videos, and the seasons.
type topList struct {
	pager[vod.Top]
	fetch   func(ctx context.Context) ([]vod.Top, error)
	author  func(ctx context.Context, id, cursor string) (vod.Page, error) // an uploader's videos, to fill their row
	started bool
	videos  map[string]*videoList // an uploader's, by their ID
	seasons *videoList
}

func (l *topList) settled() bool { return l.started && !l.loading }

func topKey(t vod.Top) string {
	switch {
	case t.User != nil:
		return "u:" + t.User.ID
	case t.Season != nil:
		return "s:" + t.Season.ID
	case t.Room != nil:
		return "r:" + t.Room.LiveRoom
	}
	return ""
}

func (a *App) loadTop(l *topList) {
	if l.started {
		return
	}
	l.started = true
	l.pager.fetch(a.win.Update, topKey, l.fetch, func(int, error) {
		l.videos = map[string]*videoList{}
		l.seasons = newVideoList(nil)
		l.seasons.started = true
		for _, t := range l.items {
			switch {
			case t.User != nil:
				l.videos[t.User.ID] = topUserVideos(t.User, l.author)
			case t.Season != nil:
				l.seasons.items = append(l.seasons.items, t.Season.Video)
			}
		}
	})
}

// topUserVideos is the list of u's videos 综合 shows: those it brought,
// then, read when the row has room for more, their latest from their page.
func topUserVideos(u *vod.TopUser, author func(ctx context.Context, id, cursor string) (vod.Page, error)) *videoList {
	id := u.ID
	vl := newVideoList(func(ctx context.Context, cursor string) (vod.Page, error) {
		if author == nil {
			return vod.Page{}, nil
		}
		return author(ctx, id, cursor)
	})
	vl.items = append([]vod.Video(nil), u.Videos...)
	for _, v := range vl.items {
		vl.seen[v.ID] = true
	}
	return vl
}

// topOf is f's list of 综合's cards, where p's platform ranks them.
func (st *vodState) topOf(q string, f *searchFound) *topList {
	if f.top != nil {
		return f.top
	}
	ts, ok := st.p.(vod.TopSearcher)
	if !ok {
		return nil
	}
	f.top = &topList{fetch: func(ctx context.Context) ([]vod.Top, error) { return ts.SearchTop(ctx, q) }, author: st.p.AuthorVideos}
	f.top.reset()
	return f.top
}

type allKind int

const (
	rowUser       allKind = iota // an uploader atop
	rowUserVideos                // their latest videos
	rowSeasons                   // seasons, a few to a row
	rowRooms                     // rooms on air, a row of cards
	rowVideoHead                 // 视频, under cards atop
	rowVideos                    // the videos, cols to a row
)

// allRow is a row of 综合: of the cards atop from top on (n of them), or
// of the videos from `from`.
type allRow struct {
	kind allKind
	top  int
	n    int
	from int
}

// allRows lays 综合 out: the cards atop in the platform's order — an
// uploader then a row of their videos, seasons seasonCols to a row, rooms
// cols to a row — then, under a heading when there were any, the videos
// cols to a row.
func allRows(tops []vod.Top, seasonCols, cols, videos int) []allRow {
	var rows []allRow
	for i := 0; i < len(tops); {
		t := tops[i]
		switch {
		case t.User != nil:
			rows = append(rows, allRow{kind: rowUser, top: i, n: 1})
			if len(t.User.Videos) > 0 {
				rows = append(rows, allRow{kind: rowUserVideos, top: i, n: 1})
			}
			i++
			continue
		case t.Season != nil:
			n := run(tops[i:], seasonCols, func(t vod.Top) bool { return t.Season != nil })
			rows = append(rows, allRow{kind: rowSeasons, top: i, n: n})
			i += n
		default:
			n := run(tops[i:], cols, func(t vod.Top) bool { return t.Room != nil })
			rows = append(rows, allRow{kind: rowRooms, top: i, n: n})
			i += n
		}
	}
	if len(rows) > 0 && videos > 0 {
		rows = append(rows, allRow{kind: rowVideoHead})
	}
	for i := 0; i < videos; i += cols {
		rows = append(rows, allRow{kind: rowVideos, from: i})
	}
	return rows
}

// run is how many of the first, up to most, are like the first.
func run(ts []vod.Top, most int, like func(vod.Top) bool) int {
	n := 0
	for n < len(ts) && n < most && like(ts[n]) {
		n++
	}
	return max(n, 1)
}

// seasonCols is how many seasons' cards a row of 综合 holds in width w.
func seasonCols(w float32) int {
	if w >= 980 {
		return 2
	}
	return 1
}

// searchAllView is 综合: the platform's cards atop, once they are in (so
// they do not push the videos down when they come), then the videos,
// read on as it scrolls. A platform that ranks none shows the videos.
func (a *App) searchAllView(c *ui.Context, p *platform) {
	st := p.vod
	q, l := st.searched, st.search
	if l == nil {
		return
	}
	f := st.foundOf(q)
	top := st.topOf(q, f)
	if top == nil {
		a.videoGrid(c, st, l)
		return
	}
	a.loadTop(top)
	if !top.settled() {
		if len(l.items) == 0 && l.err == nil && l.more() {
			a.loadVideos(l) // the two at once
		}
		skeletonGrid(c, fmt.Sprintf("search-all-skel-%p", f), videoText)
		return
	}
	if len(top.items) == 0 { // the platform put nothing atop
		a.videoGrid(c, st, l)
		return
	}
	w, _ := c.Size()
	cols := gridCols(c, cardMin)
	// An uploader's row atop: as many as a row holds, read on for while
	// it has room; the videos under it leave out those it shows.
	shown := map[string]bool{}
	for _, t := range top.items {
		if t.User == nil {
			continue
		}
		vl := top.videos[t.User.ID]
		if len(vl.items) < cols && vl.err == nil && vl.more() {
			a.loadVideos(vl)
		}
		for _, v := range vl.items[:min(cols, len(vl.items))] {
			shown[v.ID] = true
		}
	}
	var vids []int
	for i, v := range l.items {
		if !shown[v.ID] {
			vids = append(vids, i)
		}
	}
	rows := allRows(top.items, seasonCols(w), cols, len(vids))
	tail := len(rows)
	f.rows.Key = func(i int) any {
		if i >= tail {
			return "tail"
		}
		r := rows[i]
		switch r.kind {
		case rowVideoHead:
			return "vh"
		case rowVideos:
			return fmt.Sprintf("v:%d:%s", cols, l.items[vids[r.from]].ID)
		}
		return fmt.Sprintf("%d:%d:%s", r.kind, r.n, topKey(top.items[r.top]))
	}
	cardGrid(c, func() ui.Element {
		return ui.List(c.Key(fmt.Sprintf("search-all-%p", f)), &f.rows, tail+1, func(i int) {
			if i >= tail {
				if len(l.items) == 0 && l.err == nil && (l.loading || l.more()) {
					a.loadVideos(l)
					skeletonGrid(c, "search-all-vskel", videoText)
					return
				}
				a.listTail(c, st, l, "没有更多视频了")
				return
			}
			r := rows[i]
			tops := top.items[r.top : r.top+r.n]
			switch r.kind {
			case rowUser:
				a.topUserHead(c, p, tops[0].User)
			case rowUserVideos:
				vl := top.videos[tops[0].User.ID]
				allCells(c, cols, min(cols, len(vl.items)), func(k int) { a.videoCard(c, st, vl, vl.items[k], 0) })
			case rowSeasons:
				sc := seasonCols(w)
				allCells(c, sc, len(tops), func(k int) { a.topSeasonCard(c, st, top.seasons, tops[k].Season) })
			case rowRooms:
				allCells(c, cols, len(tops), func(k int) { a.roomCard(c, p.live, nil, topRoom(*tops[k].Room)) })
			case rowVideoHead:
				ui.Row(c).Padding(18, 8, 4).Children(func() {
					ui.Text(c, "视频").FontSize(16).FontWeight(700).SingleLine()
				})
			default:
				allCells(c, cols, min(cols, len(vids)-r.from), func(k int) { a.videoCard(c, st, l, l.items[vids[r.from+k]], 0) })
			}
		})
	})
}

// topRoom is a room on air 综合 put atop, as the live site's rooms are.
func topRoom(v vod.Video) site.Room {
	return site.Room{ID: v.LiveRoom, Title: v.Title, Cover: v.Cover, User: v.Author.Name, Avatar: v.Author.Avatar, Online: v.Views, Area: v.Reason}
}

// allCells is a row of cols cells, the first n holding card(k).
func allCells(c *ui.Context, cols, n int, card func(k int)) {
	ui.Row(c).Gap(cardGap).Children(func() {
		for k := range cols {
			ui.Column(c.Key(fmt.Sprint("cell-", k))).Grow(1).Basis(0).MinWidth(0).Children(func() {
				if k < n {
					card(k)
				}
			})
		}
	})
}

// topUserHead is an uploader 综合 put atop: avatar, name, followers,
// videos and what the platform verified them as, as wide as they are; a
// click opens their page, and 直播中, when on air, their room.
func (a *App) topUserHead(c *ui.Context, p *platform, u *vod.TopUser) {
	t := c.Theme()
	ui.Row(c).Padding(12, 0, 2).Children(func() {
		head := ui.Row(c.Key("top-user-"+u.ID)).Shrink(1).MinWidth(0).Padding(8, 20, 8, 8).Gap(14).AlignItems(ui.Center).Radius(12).
			Cursor(ui.CursorPointer).Label(u.Name + " 的主页").Tooltip("查看TA的主页").Transition(hoverFade)
		bg := t.SurfaceHover.Alpha(0)
		if head.Hovered() {
			bg = t.SurfaceHover
		}
		a.playOnClick(head.Background(bg), func() { a.showAuthor(p.vod, u.Author) }).Children(func() {
			ui.Box(c).Size(64, 64).Radius(32).Shrink(0).Clip().Background(t.Surface).Children(func() {
				if u.Avatar != "" {
					netPic(c, u.Avatar, netimage.Options{MaxSide: 192}).Fill()
				}
			})
			ui.Column(c).Shrink(1).MinWidth(0).Gap(6).Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, u.Name).FontSize(18).FontWeight(700).SingleLine().Ellipsis("…").Shrink(1)
					if u.LiveRoom != "" && p.live != nil {
						user := u.User
						b := ui.ButtonBase(c.Key("top-user-live-" + u.ID)).Radius(4).Cursor(ui.CursorPointer).Label("进入直播间").Tooltip("进入直播间")
						if b.Children(func() { liveBadge(c, "直播中") }).Clicked() {
							a.openUser(p, user)
						}
					}
				})
				line := userCounts(u.User)
				if u.Note != "" {
					line += "　" + u.Note
				}
				ui.Text(c, line).FontSize(13).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
			})
		})
	})
}

// topSeasonCard is a season 综合 put atop: its poster, then its kind and
// title, genres, when it aired and its episodes, its story, its rating,
// and the button that plays it; a click anywhere plays it too.
func (a *App) topSeasonCard(c *ui.Context, st *vodState, l *videoList, s *vod.TopSeason) {
	t := c.Theme()
	v := s.Video
	card, hovered := coverCard(c, v.Title)
	a.playCard(card, shareURL(st.p.ID(), v.ID), func() { a.openVideo(st, l, v) }).Children(func() {
		ui.Row(c).Gap(16).AlignItems(ui.Stretch).Children(func() {
			ui.Box(c).Width(132).AspectRatio(3.0 / 4).Shrink(0).Radius(8).Clip().Background(t.Surface).Children(func() {
				cover(c, v.Cover, hovered)
				if v.PubText != "" {
					mediaTag(c, v.PubText).Absolute().Right(6).Top(6)
				}
			})
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(6).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if s.Kind != "" {
						ui.Text(c, s.Kind).FontSize(11).FontWeight(700).TextColor(t.TextMuted).Padding(1, 5).Radius(4).
							Border(1, t.Border).SingleLine().Shrink(0)
					}
					ui.Text(c, v.Title).FontSize(17).FontWeight(700).SingleLine().Ellipsis("…").Shrink(1)
				})
				var meta []string
				for _, x := range []string{s.Styles, s.Aired, v.Reason} {
					if x != "" {
						meta = append(meta, x)
					}
				}
				ui.Text(c, strings.Join(meta, " · ")).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
				if s.Desc != "" {
					ui.Text(c, s.Desc).FontSize(12).LineHeight(1.5).TextColor(t.TextMuted).MaxLines(3).Ellipsis("…")
				}
				ui.Spacer(c)
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					iconPill(c.Key("top-season-play"), iconPlay, "立即观看", true).IgnoreInput(true)
					if v.Score != "" {
						ui.Row(c).Gap(1).AlignItems(ui.End).Children(func() {
							ui.Text(c, v.Score).FontSize(20).FontWeight(700).FontFeatures("tnum").SingleLine()
							ui.Text(c, "分").FontSize(12).FontWeight(700).MarginBottom(3).SingleLine()
						})
						if s.Raters > 0 {
							ui.Text(c, count(s.Raters)+"人评分").FontSize(12).TextColor(t.TextMuted).SingleLine()
						}
					}
				})
			})
		})
	})
}

// ---- accounts ----

const (
	userMin    = 176 // a user card's least width
	userAvatar = 88
	userText   = 44 // its name and counts
)

// userGrid is all the accounts l found, a page at a time.
func (a *App) userGrid(c *ui.Context, p *platform, l *userList) {
	t := c.Theme()
	if l == nil {
		return
	}
	key := fmt.Sprintf("users-%p", l)
	if len(l.items) == 0 {
		switch {
		case l.err != nil:
			emptyState(c, key, iconEmptyError, humanErr(l.err), func() {
				if iconPill(c.Key("users-retry"), iconReload, "重试", false).Clicked() {
					l.err = nil
					l.started = l.next != ""
				}
			})
		case l.loading || l.more():
			a.loadUsers(l)
			ui.Column(c.Key(key)).Grow(1).Center().Children(func() { ui.Spinner(c) })
		default:
			emptyState(c, key, iconEmptySearch, "没有找到用户")
		}
		return
	}
	n := len(l.items)
	if l.more() || l.err != nil {
		n++
	}
	l.grid.Key = func(i int) any {
		if i < len(l.items) {
			return l.items[i].ID
		}
		return "tail"
	}
	rowH := float32(8 + userAvatar + 10 + userText + 8)
	cardGrid(c, func() ui.Element {
		return ui.GridView(c.Key("ugrid-"+key), &l.grid, n, gridMin(c, userMin), rowH, func(i int) {
			if i >= len(l.items) {
				ui.Column(c).Grow(1).Center().Children(func() {
					if l.err != nil {
						ui.Text(c, humanErr(l.err)).FontSize(12).TextColor(t.TextMuted).MaxLines(2)
						if iconPill(c.Key("users-more-retry"), iconReload, "加载失败，重试", false).Clicked() {
							l.err = nil
						}
						return
					}
					a.loadUsers(l)
					ui.Spinner(c)
				})
				return
			}
			a.userCard(c, p, l.items[i])
		})
	})
}

// openUser opens the room u is on air in, or else their page.
func (a *App) openUser(p *platform, u vod.User) {
	if u.LiveRoom != "" && p.live != nil {
		a.openRoom(p.live, site.Room{ID: u.LiveRoom, Title: u.Name, User: u.Name, Avatar: u.Avatar})
		return
	}
	a.showAuthor(p.vod, u.Author)
}

// userCard is an account found: its avatar round, 直播中 on it when on
// air, then its name and how many follow it.
func (a *App) userCard(c *ui.Context, p *platform, u vod.User) {
	t := c.Theme()
	card, hovered := coverCard(c, u.Name)
	a.playOnClick(card.AlignItems(ui.Center), func() { a.openUser(p, u) }).Children(func() {
		ui.Box(c).Size(userAvatar, userAvatar).Shrink(0).MarginBottom(6).Children(func() {
			ui.Box(c).Fill().Radius(userAvatar / 2).Clip().Background(t.Surface).Children(func() {
				if u.Avatar != "" {
					cover(c, u.Avatar, hovered)
				}
			})
			if u.LiveRoom != "" && p.live != nil {
				ui.Row(c).Absolute().Left(0).Right(0).Bottom(-4).Justify(ui.Center).IgnoreInput(true).Children(func() {
					liveBadge(c, "直播中")
				})
			}
		})
		ui.Text(c, u.Name).FontSize(14).FontWeight(700).SingleLine().Ellipsis("…").MaxWidth(240)
		ui.Text(c, userCounts(u)).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…").MaxWidth(240)
	})
}

// userCounts is how many follow u, and how many videos u has.
func userCounts(u vod.User) string {
	var parts []string
	if u.Followers > 0 {
		parts = append(parts, count(u.Followers)+"粉丝")
	}
	if u.Videos > 0 {
		parts = append(parts, count(u.Videos)+"个视频")
	}
	if len(parts) == 0 {
		return "用户"
	}
	return strings.Join(parts, " · ")
}
