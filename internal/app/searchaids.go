package app

// What 搜索 offers beside its search, where the platform's videos have it:
// while nothing is searched, what is watched there now and its 热搜; in the
// empty search, a hot word to search with a bare Enter (热词提示); while a
// query is typed, the words its own search box completes it with (联想).

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

const (
	hotTTL      = 10 * time.Minute // how long 热搜 holds before it is asked again
	hotRetry    = 30 * time.Second // how soon after failing
	suggestWait = 250 * time.Millisecond
	suggestMax  = 10
)

// searchAids is a platform's 热搜 and 联想, as 搜索 last read them.
type searchAids struct {
	hot     []vod.HotWord
	hotErr  error
	hotAt   time.Time // when 热搜 was last asked
	hotBusy bool

	sugAsked string   // the query last asked about
	sugFor   string   // the query sugs complete
	sugs     []string // what the platform completes sugFor with
	sugGen   atomic.Int64

	selFor string // the query sel and closed are of
	sel    int    // the 联想 chosen with ↑↓, -1 none
	closed bool   // Esc closed 联想
}

func hotSearcher(st *vodState) (vod.HotSearcher, bool) {
	if st == nil {
		return nil, false
	}
	h, ok := st.p.(vod.HotSearcher)
	return h, ok
}

// loadHot asks for 热搜, unless it is fresh or being asked; force asks
// even so.
func (a *App) loadHot(st *vodState, force bool) {
	h, ok := hotSearcher(st)
	if !ok || st.aids.hotBusy {
		return
	}
	ax := &st.aids
	since := time.Since(ax.hotAt)
	if !force && !ax.hotAt.IsZero() && (ax.hotErr == nil && since < hotTTL || ax.hotErr != nil && since < hotRetry) {
		return
	}
	ax.hotBusy, ax.hotAt = true, time.Now()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		hs, err := h.HotSearch(ctx)
		a.win.Update(func() {
			ax.hotBusy, ax.hotErr = false, err
			if err == nil {
				ax.hot, ax.hotAt = hs, time.Now()
			}
		})
	}()
}

// hintEvery is how long 热词提示 shows one word before the next.
const (
	hintEvery = 6 * time.Second
	hintWords = 10 // it goes round the hottest this many
)

// hotHint is the word of 热搜 the empty search suggests now, as the
// platforms' own search boxes do: the hottest few in turn, hintEvery each.
func (a *App) hotHint(c *ui.Context, st *vodState) string {
	if _, ok := hotSearcher(st); !ok {
		return ""
	}
	a.loadHot(st, false)
	hs := st.aids.hot
	if len(hs) == 0 {
		return ""
	}
	now, every := time.Now().UnixNano(), int64(hintEvery)
	c.After(time.Duration(every - now%every)) // the next word's turn
	return hintAt(hs, now/every)
}

// hintAt is the word of hs 热词提示 shows in turn n.
func hintAt(hs []vod.HotWord, n int64) string {
	return hs[n%int64(min(len(hs), hintWords))].Word
}

// suggest asks, a moment after the typing stops, what the platform
// completes q with.
func (a *App) suggest(st *vodState, q string) {
	ax := &st.aids
	if q == ax.sugAsked {
		return
	}
	ax.sugAsked = q
	gen := ax.sugGen.Add(1)
	s, ok := st.p.(vod.Suggester)
	if !ok || q == "" {
		return
	}
	go func() {
		time.Sleep(suggestWait)
		if ax.sugGen.Load() != gen {
			return // typed on
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		ss, err := s.Suggest(ctx, q)
		if err != nil {
			return
		}
		ss = suggestions(ss, q)
		a.win.Update(func() {
			if ax.sugAsked == q {
				ax.sugFor, ax.sugs = q, ss
			}
		})
	}()
}

// suggestions are at most suggestMax of ss, without q itself or repeats.
func suggestions(ss []string, q string) []string {
	var out []string
	seen := map[string]bool{q: true}
	for _, s := range ss {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		if out = append(out, s); len(out) == suggestMax {
			break
		}
	}
	return out
}

// suggestMine is how many of the queries kept the 联想 list leads with.
const suggestMine = 3

// suggestItems are what the 联想 list offers for q: the queries kept that
// hold it, then what the platform completes it with, none twice.
func suggestItems(q string, mine, sugs []string) (items []string, kept int) {
	seen := map[string]bool{q: true}
	lq := strings.ToLower(q)
	for _, s := range mine {
		if kept < suggestMine && !seen[s] && strings.Contains(strings.ToLower(s), lq) {
			seen[s] = true
			items = append(items, s)
			kept++
		}
	}
	for _, s := range sugs {
		if len(items) < suggestMax && !seen[s] {
			seen[s] = true
			items = append(items, s)
		}
	}
	return items, kept
}

// suggestDrop is 联想 under the search while a query is typed in it: the
// queries kept that hold it (with a clock), then the platform's own
// completions, what is typed faint in each. ↑↓ choose one, Enter (which
// the caller hears) searches it, Esc closes the list till the query
// changes; a press in the list leaves the focus in the search. picked is
// the one chosen, "" for what is typed.
func (a *App) suggestDrop(c *ui.Context, f ui.Element, p *platform, live bool, query *string, mine []string) (picked string) {
	st := p.vod
	if st == nil {
		return ""
	}
	ax := &st.aids
	q := strings.TrimSpace(*query)
	a.suggest(st, q)
	if q != ax.selFor {
		ax.selFor, ax.sel, ax.closed = q, -1, false
	}
	var sugs []string
	if ax.sugFor == q {
		sugs = ax.sugs
	}
	items, kept := suggestItems(q, mine, sugs)
	// The list is built while hidden too: MyGo gives the focus back to
	// the field an overlay opened from once the overlay goes, so a click
	// elsewhere, which hides it, would put the focus, and it, right back.
	show := q != "" && len(items) > 0 && !ax.closed && f.Focused()
	if show {
		ax.sel = min(ax.sel, len(items)-1)
		f.OnShortcut(0, ui.KeyDown, func() { ax.sel = min(ax.sel+1, len(items)-1) })
		f.OnShortcut(0, ui.KeyUp, func() { ax.sel = max(ax.sel-1, -1) })
		f.OnShortcut(0, ui.KeyEscape, func() { ax.closed = true })
	} else {
		items = nil
	}
	t := c.Theme()
	w := a.searchField.Bounds(c).W
	if w <= 0 {
		w = searchMaxW
	}
	ui.Overlay(c, func() { // above the page, which would paint over it
		ui.Column(c.Key("suggest-drop-"+p.id)).AttachTo(f, ui.AnchorBottomLeft, ui.AnchorTopLeft).MarginTop(6).
			Width(w).Padding(6).Gap(2).Radius(14).Background(t.Surface).Border(1, t.Border).Hidden(!show).
			Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.5)).Label("搜索联想").KeepFocus().Children(func() {
			for i, s := range items {
				b := ui.ButtonBase(c.Key("sug:"+s)).Row().Height(36).Padding(0, 12).Gap(10).Radius(8).AlignItems(ui.Center).
					Cursor(ui.CursorPointer).Label("联想 " + s).Transition(hoverFade)
				switch {
				case b.Pressed():
					b.Background(t.SurfacePressed)
				case i == ax.sel || b.Hovered():
					b.Background(t.SurfaceHover)
				}
				icon := iconEmptySearch
				if i < kept {
					icon = iconRecent
				}
				b.Children(func() {
					ui.Icon(c, icon).Size(15, 15).TextColor(t.TextMuted).Shrink(0)
					suggestText(c, s, q)
				})
				if b.Clicked() {
					*query = s
					a.submitQuery(p, live, s)
				}
			}
		})
	})
	if show && ax.sel >= 0 {
		return items[ax.sel]
	}
	return ""
}

// dismiss closes 联想 till q, just searched, changes.
func (ax *searchAids) dismiss(q string) {
	ax.selFor, ax.sel, ax.closed = strings.TrimSpace(q), -1, true
}

// suggestText is s with q, where it starts s, faint and the rest in ink,
// as the platforms' own lists set what they complete apart.
func suggestText(c *ui.Context, s, q string) {
	t := c.Theme()
	ui.Row(c).Grow(1).Shrink(1).MinWidth(0).Children(func() {
		rest := s
		if q != "" && len(s) >= len(q) && strings.EqualFold(s[:len(q)], q) {
			ui.Text(c, s[:len(q)]).FontSize(14).TextColor(t.TextMuted).SingleLine().Shrink(0)
			rest = s[len(q):]
		}
		ui.Text(c, rest).FontSize(14).FontWeight(700).TextColor(t.Text).SingleLine().Shrink(1).MinWidth(0).Ellipsis("…")
	})
}

// aidLabel names a row of chips under the search, as 最近.
func aidLabel(c *ui.Context, s string) {
	ui.Text(c, s).FontSize(12).FontWeight(700).TextColor(colFaint).Height(30).Shrink(0).Padding(8, 2, 0, 4)
}

// hotChip is the chip ahead of 最近 that shows 热搜 in place of what a
// query found.
func (a *App) hotChip(c *ui.Context, p *platform, live bool, chosen bool) {
	t := c.Theme()
	b := ui.ButtonBase(c.Key("hot-chip-"+p.id)).Row().Height(30).Padding(0, 14, 0, 10).Gap(6).Radius(pillRadius).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(p.name + "热搜").Role(ui.RoleTab).AccessSelected(chosen).Transition(hoverFade)
	bg, ink, w := t.Surface, t.Text, 400
	switch {
	case chosen:
		bg, ink, w = t.Accent, t.AccentText, 700
	case b.Pressed():
		bg = t.SurfacePressed
	case b.Hovered():
		bg = t.SurfaceHover
	}
	b.Background(bg).Children(func() {
		ui.Icon(c, iconTrend).Size(14, 14).TextColor(ink)
		ui.Text(c, "热搜").FontSize(13).FontWeight(w).TextColor(ink).SingleLine()
	})
	if b.Clicked() && !chosen {
		a.showHot(p, live)
	}
}

// showHot shows 热搜 in 搜索, the queries kept.
func (a *App) showHot(p *platform, live bool) {
	if live {
		st := a.state(p.live)
		st.search, st.searched = nil, ""
	} else {
		p.vod.search, p.vod.searched = nil, ""
	}
	a.loadHot(p.vod, false)
}

// discoverPage is 搜索 while nothing is searched, where the platform has
// 热搜: what is watched there now as covers (大家都在看, one of its feeds),
// and beside them a card of 热搜, a click on a word searching it, of the
// kind 搜索 searches.
func (a *App) discoverPage(c *ui.Context, p *platform, live bool) {
	st := p.vod
	a.loadHot(st, false)
	ui.Row(c.Key("discover-" + p.id)).Grow(1).AlignItems(ui.Stretch).Transition(pageEnter).Children(func() {
		if i, ok := discoverFeed(st); ok {
			f := st.p.Feeds()[i]
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
				ui.Row(c).Height(34).Gap(10).AlignItems(ui.Center).Padding(0, cardPadX+8, 0, cardPadX+8).Children(func() {
					ui.Text(c, "大家都在看").FontSize(16).FontWeight(700).SingleLine()
					ui.Text(c, p.name+" · "+f.Name).FontSize(12).TextColor(c.Theme().TextMuted).SingleLine()
					ui.Spacer(c)
					if iconPill(c.Key("discover-more-"+p.id), iconEnter, "查看全部"+f.Name, false).Clicked() {
						a.globalOpen = false
						p.page = i
						a.pageShown(p)
					}
				})
				a.videoGrid(c, st, discoverList(st, f))
			})
		} else {
			ui.Spacer(c)
		}
		a.hotCard(c, p, live)
	})
}

// discoverFeed is the feed 大家都在看 shows: 热门 where there is one, else
// the first anyone may read in a grid of 16:9 covers.
func discoverFeed(st *vodState) (int, bool) {
	fs := st.p.Feeds()
	first := -1
	for i, f := range fs {
		if f.Swipe || f.NeedsLogin || f.Poster || f.Portrait || f.Ranked || f.Group == "我的" {
			continue
		}
		if f.Name == "热门" {
			return i, true
		}
		if first < 0 {
			first = i
		}
	}
	return first, first >= 0
}

// discoverList is f's list, the one its own page shows.
func discoverList(st *vodState, f vod.Feed) *videoList {
	if st.feeds == nil {
		st.feeds = map[string]*videoList{}
	}
	return st.list(f)
}

// hotCardW is how wide the card of 热搜 is.
const hotCardW = 320

// hotCard is 热搜 as a card down the right of 搜索: its name and a
// refresh, then the words ranked, under a scroll of their own.
func (a *App) hotCard(c *ui.Context, p *platform, live bool) {
	st := p.vod
	ax := &st.aids
	t := c.Theme()
	ui.Column(c).Width(hotCardW).Shrink(0).Padding(cardPadTop, 24, 24, 0).Children(func() {
		ui.Column(c.Key("hot-card-"+p.id)).Grow(1).Shrink(1).MinHeight(0).Radius(12).Background(t.Surface).Padding(12, 6, 8).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(0, 4, 6, 10).Children(func() {
				ui.Icon(c, iconTrend).Size(18, 18).TextColor(t.Text)
				ui.Text(c, p.name+"热搜").FontSize(15).FontWeight(700).SingleLine()
				ui.Spacer(c)
				if iconPill(c.Key("hot-refresh-"+p.id), iconRefresh, "刷新热搜", false).Clicked() {
					a.loadHot(st, true)
				}
			})
			switch {
			case len(ax.hot) == 0 && ax.hotBusy:
				hotSkeleton(c, p.id)
			case len(ax.hot) == 0:
				msg := "暂时没有热搜"
				if ax.hotErr != nil {
					msg = "热搜没取到：" + humanErr(ax.hotErr)
				}
				ui.Column(c).Padding(24, 12).AlignItems(ui.Center).Children(func() {
					emptyNote(c, msg).FontSize(12).MaxLines(3).Ellipsis("…")
				})
			default:
				hs := ax.hot
				// Douyin's first word is pinned, without heat, ahead of the ranked.
				pinned := len(hs) > 1 && hs[0].Heat == 0 && hs[1].Heat > 0
				ui.Scroll(c.Key("hot-list-" + p.id)).Grow(1).Shrink(1).MinHeight(0).Gap(2).Children(func() {
					for i, h := range hs {
						rank := i + 1
						if pinned {
							rank = i // 0: the pinned
						}
						a.hotRow(c, p, live, h, rank)
					}
				})
			}
		})
	})
}

// hotRow is one word of 热搜: its place (the first three on near white,
// the rest faint; 0 is the pinned), the word, and its heat.
func (a *App) hotRow(c *ui.Context, p *platform, live bool, h vod.HotWord, rank int) {
	t := c.Theme()
	b := ui.ButtonBase(c.Key(fmt.Sprintf("hot:%d:%s", rank, h.Word))).Row().Height(38).Padding(0, 10).Gap(10).Radius(8).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("搜索 " + h.Word).Tooltip(h.Word).Transition(hoverFade)
	switch {
	case b.Pressed():
		b.Background(t.SurfacePressed)
	case b.Hovered():
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Row(c).Size(22, 22).Shrink(0).Radius(6).Center().Children(func() {
			switch {
			case rank == 0:
				ui.Icon(c, iconPin).Size(14, 14).TextColor(t.Text)
			case rank <= 3:
				ui.Row(c).Fill().Radius(6).Background(t.Accent).Center().Children(func() {
					ui.Text(c, fmt.Sprint(rank)).FontSize(13).FontWeight(700).FontFeatures("tnum").TextColor(t.AccentText).SingleLine()
				})
			default:
				ui.Text(c, fmt.Sprint(rank)).FontSize(13).FontWeight(700).FontFeatures("tnum").TextColor(colFaint).SingleLine()
			}
		})
		w := 400
		if rank <= 3 {
			w = 700
		}
		ui.Text(c, h.Word).FontSize(13).FontWeight(w).TextColor(t.Text).Grow(1).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")
		if h.Heat > 0 {
			ui.Text(c, count(h.Heat)).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted).Shrink(0).SingleLine()
		}
	})
	if b.Clicked() {
		a.searchNow(p, live, h.Word)
	}
}

// hotSkeleton stands for 热搜's rows while they load.
func hotSkeleton(c *ui.Context, id string) {
	t := c.Theme()
	ui.Column(c.Key("hot-skeleton-" + id)).Gap(2).IgnoreInput(true).Label("正在加载").Children(func() {
		for range 10 {
			ui.Row(c).Height(38).Padding(0, 10).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(22, 22).Radius(6).Background(t.SurfaceHover)
				ui.Box(c).Height(12).Grow(1).MaxWidth(180).Radius(4).Background(t.SurfaceHover)
			})
		}
	})
}

var iconRecent = svgIcon(`<circle cx="12" cy="12" r="8.5"/><path d="M12 7.5V12l3 2"/>`)

var iconTrend = svgIcon(`<path d="M3 17l6-6 4 4 8-8"/><path d="M14 7h7v7"/>`)
