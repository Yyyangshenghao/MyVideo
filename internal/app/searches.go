package app

// 搜索: each platform's own page of searches, a tab beside its others. Its
// queries are kept, latest first, in searches.json (data, as history.json,
// not settings), by platform and by kind — rooms or videos; what each
// found stays while the app runs, to go back to.

import (
	"context"
	"encoding/json"
	"log"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/site"
	"myvideo/internal/vod"
)

// searchLogMax is how many queries a platform keeps of each kind.
const searchLogMax = 12

// searchLog is the queries searched, latest first, by searchKey. A nil
// *searchLog keeps nothing.
type searchLog struct {
	path    string // "" keeps it in memory
	queries map[string][]string
}

// searchKey is where the queries of p's rooms (live) or videos are kept.
func searchKey(p *platform, live bool) string {
	if live {
		return p.id + "/live"
	}
	return p.id + "/video"
}

func loadSearchLog(path string) *searchLog {
	l := &searchLog{path: path}
	if readJSON(path, &l.queries) != nil {
		l.queries = nil
	}
	return l
}

func searchLogPath() string {
	dir := dataDir("")
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "searches.json")
}

func (l *searchLog) list(key string) []string {
	if l == nil {
		return nil
	}
	return l.queries[key]
}

// note puts q first of key's queries.
func (l *searchLog) note(key, q string) {
	if l == nil {
		return
	}
	qs := slices.DeleteFunc(slices.Clone(l.queries[key]), func(s string) bool { return s == q })
	qs = append([]string{q}, qs...)
	if len(qs) > searchLogMax {
		qs = qs[:searchLogMax]
	}
	l.set(key, qs)
}

func (l *searchLog) remove(key, q string) {
	if l == nil {
		return
	}
	l.set(key, slices.DeleteFunc(slices.Clone(l.queries[key]), func(s string) bool { return s == q }))
}

func (l *searchLog) set(key string, qs []string) {
	if l.queries == nil {
		l.queries = map[string][]string{}
	}
	if len(qs) == 0 {
		delete(l.queries, key)
	} else {
		l.queries[key] = qs
	}
	l.save()
}

func (l *searchLog) save() {
	if l.path == "" {
		return
	}
	b, err := json.MarshalIndent(l.queries, "", "  ")
	if err == nil {
		err = writeFileAtomic(l.path, b)
	}
	if err != nil {
		log.Printf("myvideo: searches: %v", err)
	}
}

// searchNow searches q anew on p, rooms (live) or videos, and shows it.
func (a *App) searchNow(p *platform, live bool, q string) {
	if live {
		delete(a.state(p.live).searches, q)
	} else {
		delete(p.vod.searches, q)
		a.forgetFound(p, q)
	}
	a.showSearchOf(p, live, q)
}

// showSearchOf shows p's 搜索 at q, with what it found when it was last
// searched in this run, and puts q first of its queries.
func (a *App) showSearchOf(p *platform, live bool, q string) {
	if p.vod != nil {
		p.vod.aids.dismiss(q) // what is searched needs no 联想
	}
	if live {
		search, st := p.searchRooms(), a.state(p.live)
		l := st.searches[q]
		if l == nil {
			l = newRoomList(func(ctx context.Context, page int) (site.RoomPage, error) { return search(ctx, q, page) })
			if st.searches == nil {
				st.searches = map[string]*roomList{}
			}
			st.searches[q] = l
		}
		st.query, st.searched, st.search = q, q, l
	} else {
		st, vp := p.vod, p.vod.p
		l := st.searches[q]
		if l == nil {
			search := searchVideosOf(vp)
			l = newVideoList(func(ctx context.Context, cursor string) (vod.Page, error) { return search(ctx, q, cursor) })
			if st.searches == nil {
				st.searches = map[string]*videoList{}
			}
			st.searches[q] = l
		}
		st.query, st.searched, st.search, st.author = q, q, l, nil
		st.feed = len(vp.Feeds())
	}
	a.searchLog.note(searchKey(p, live), q)
	p.showSearch(live)
}

// forgetSearch takes q out of p's queries and what it found; when it
// showed, the next query shows, or none.
func (a *App) forgetSearch(p *platform, live bool, q string) {
	key := searchKey(p, live)
	qs := a.searchLog.list(key)
	i := slices.Index(qs, q)
	a.searchLog.remove(key, q)
	var shown *string
	if live {
		st := a.state(p.live)
		delete(st.searches, q)
		shown = &st.searched
		if st.searched == q {
			st.search, st.searched = nil, ""
		}
	} else {
		delete(p.vod.searches, q)
		delete(p.vod.found, q)
		shown = &p.vod.searched
		if p.vod.searched == q {
			p.vod.search, p.vod.searched = nil, ""
		}
	}
	if *shown == "" {
		if rest := a.searchLog.list(key); len(rest) > 0 && i >= 0 {
			a.showSearchOf(p, live, rest[min(i, len(rest)-1)])
		}
	}
}

// clearSearches forgets every query of p's of the kind.
func (a *App) clearSearches(p *platform, live bool) {
	if a.searchLog != nil {
		a.searchLog.set(searchKey(p, live), nil)
	}
	if live {
		st := a.state(p.live)
		st.searches, st.search, st.searched = nil, nil, ""
		return
	}
	p.vod.searches, p.vod.search, p.vod.searched, p.vod.found = nil, nil, "", nil
}

// openSearch shows p's 搜索, of what the page showing lists, with the
// focus in its search (⌘F).
func (a *App) openSearch(p *platform) {
	if p == nil {
		return
	}
	if p.page < p.pageCount() {
		p.showSearch(p.onLive())
	}
	if p.vod != nil {
		p.vod.author = nil
		p.vod.feed = p.feeds()
	}
	a.searchFocus = true
}

// submitQuery searches what p's 搜索 holds, or opens the link pasted.
func (a *App) submitQuery(p *platform, live bool, q string) {
	q = strings.TrimSpace(q)
	if q == "" || a.openLink(q) { // a room's or a video's link, of any platform
		return
	}
	a.searchNow(p, live, q)
}

// searchMaxW is how wide 搜索's search grows.
const searchMaxW = 560

// searchPage is p's 搜索: its search, which kind it searches when p has
// rooms and videos, the queries searched lately as chips, and what the
// one chosen found.
func (a *App) searchPage(c *ui.Context, p *platform) {
	t := c.Theme()
	live := p.onLive()
	key := searchKey(p, live)
	qs := a.searchLog.list(key)
	searched := p.vod.searchedOf(live)
	if live {
		searched = a.state(p.live).searched
	}
	_, hot := hotSearcher(p.vod)
	var query *string
	what := p.name + "直播间或房间号"
	if live {
		query = &a.state(p.live).query
	} else {
		query, what = &p.vod.query, p.name+"视频，或粘贴链接"
	}
	placeholder, hint := "搜索"+what, ""
	if hot && strings.TrimSpace(*query) == "" {
		if hint = a.hotHint(c, p.vod); hint != "" {
			placeholder = "大家都在搜：" + hint
		}
	}
	ui.Column(c).Shrink(0).Padding(4, 24, 14).Gap(14).Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MaxWidth(searchMaxW).MinWidth(200).Children(func() {
				f := ui.SearchField(c.Key("search-field-"+key), query).Placeholder(placeholder).Label("搜索" + p.name).
					Height(44).FontSize(15).Radius(pillRadius).Bind(&a.searchField)
				if a.searchFocus {
					a.searchFocus = false
					a.searchField.SelectAll()
				}
				picked := a.suggestDrop(c, f, p, live, query, qs)
				if f.Submitted() {
					switch {
					case picked != "":
						*query = picked // the 联想 chosen with ↑↓
					case strings.TrimSpace(*query) == "" && hint != "":
						*query = hint // 热词提示: an empty search searches the word it shows
					}
					a.submitQuery(p, live, *query)
				}
			})
			if tabs := searchTabs(p); tabs != nil {
				a.searchTabBar(c, p, tabs)
			} else if p.live != nil && p.vod != nil {
				kind := 0
				if live {
					kind = 1
				}
				if sortSwitch(c, "search-kind-"+p.id, &kind, "视频", "直播") {
					p.liveSearch = kind == 1
				}
			}
			ui.Spacer(c)
			if searched != "" {
				if live && digits(searched) {
					s := p.live
					a.playOnClick(iconPill(c.Key("open-rid"), iconEnter, "打开房间 "+searched, true), func() {
						a.openRoom(s, site.Room{ID: searched, Title: searched, User: searched})
					})
				}
			}
		})
		if len(qs) == 0 && !(hot && searched != "") {
			return
		}
		ui.Row(c).Gap(10).AlignItems(ui.Start).Children(func() {
			aidLabel(c, "最近")
			ui.Row(c.Key("search-chips-" + key)).Wrap().Grow(1).Shrink(1).Gap(8).AlignItems(ui.Center).Children(func() {
				if hot {
					a.hotChip(c, p, live, searched == "")
				}
				for _, q := range qs {
					a.searchChip(c, p, live, q, q == searched)
				}
				if len(qs) == 0 {
					return
				}
				b := ui.ButtonBase(c.Key("search-clear-"+key)).Height(30).Padding(0, 10).Radius(pillRadius).
					Cursor(ui.CursorPointer).Label("清空搜索记录").Tooltip("清空搜索记录").Transition(hoverFade).Center()
				ink := colFaint
				if b.Hovered() {
					ink = t.Text
				}
				b.TextColor(ink).Children(func() { ui.Icon(c, iconTrash).Size(15, 15) })
				if b.Clicked() {
					a.clearSearches(p, live)
				}
			})
		})
	})
	switch {
	case searched == "" && hot:
		a.discoverPage(c, p, live)
	case searched == "" && live:
		emptyState(c, "live-search-hint", iconEmptySearch, "输入关键词或房间号，按回车搜索"+p.name+"直播间")
	case searched == "":
		emptyState(c, "vod-search-hint", iconEmptySearch, "输入关键词，按回车搜索"+p.name+"视频；粘贴视频或番剧链接会直接打开")
	case live:
		a.rooms(c, p.live, a.state(p.live).search)
	case searchTabs(p) != nil:
		a.searchTabView(c, p)
	default:
		a.videoGrid(c, p.vod, p.vod.search)
	}
}

// searchedOf is the query of st's search showing, "" for the rooms (live)
// a vodState does not search, or a nil st.
func (st *vodState) searchedOf(live bool) string {
	if st == nil || live {
		return ""
	}
	return st.searched
}

// searchChip is q among p's queries: near white while it shows, a click
// shows it, and its × (under the pointer, or while it shows) forgets it.
func (a *App) searchChip(c *ui.Context, p *platform, live bool, q string, chosen bool) {
	t := c.Theme()
	b := ui.ButtonBase(c.Key("search-q:"+q)).Row().Height(30).Padding(0, 6, 0, 14).Gap(4).Radius(pillRadius).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("搜索 " + q).Role(ui.RoleTab).AccessSelected(chosen).Transition(hoverFade)
	hovered := b.Hovered()
	bg, ink, xink := t.Surface, t.Text, t.TextMuted
	switch {
	case chosen:
		bg, ink, xink = t.Accent, t.AccentText, t.AccentText.Alpha(0.6)
	case b.Pressed():
		bg = t.SurfacePressed
	case hovered:
		bg = t.SurfaceHover
	}
	removed := false
	b.Background(bg).Children(func() {
		w := 400
		if chosen {
			w = 700
		}
		ui.Text(c, q).FontSize(13).FontWeight(w).TextColor(ink).SingleLine().MaxWidth(220).Ellipsis("…")
		x := ui.ButtonBase(c.Key("search-x:"+q)).Size(20, 20).Radius(10).Shrink(0).Cursor(ui.CursorPointer).
			Label("删除搜索记录 " + q).Tooltip("删除")
		show := hovered || chosen
		if x.Hovered() {
			x.Background(ink.Alpha(0.12))
			xink = ink
		}
		if !show {
			xink = xink.Alpha(0)
		}
		x.TextColor(xink).Center().Children(func() {
			ui.Icon(c, iconClear).Size(11, 11)
		})
		removed = show && x.Clicked()
	})
	switch {
	case removed:
		a.forgetSearch(p, live, q)
	case b.Clicked() && !chosen:
		a.showSearchOf(p, live, q)
	}
}
