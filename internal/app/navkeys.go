package app

import (
	"github.com/egoist/mygo/ui"
)

// browserKeys are the browser's keys for its pages: ⌘F (⌘K) 搜索,
// ⌘R the page read anew, ⌘[ back to the page it came from.
func (a *App) browserKeys(c *ui.Context) {
	a.devKeys(c)
	if a.shows(overlaySettings) || a.login != nil {
		return
	}
	find := func() { a.openSearch(a.cur) }
	c.OnWindowShortcut(ui.Cmd, ui.KeyF, find)
	c.OnWindowShortcut(ui.Cmd, ui.KeyK, find)
	c.OnWindowShortcut(ui.Cmd, ui.KeyR, a.refreshPage)
	c.OnWindowShortcut(ui.Cmd, ui.KeyBracketLeft, a.goBack)
}

// refreshPage reads what the page showing lists anew, from its top.
func (a *App) refreshPage() {
	p := a.cur
	if p == nil {
		return
	}
	nf := p.feeds()
	if p.vod != nil {
		if ap := p.vod.author; ap != nil && p.page < nf {
			ap.videos.reset()
			return
		}
	}
	switch {
	case p.page < nf:
		p.vod.refreshFeed(p.vod.p.Feeds()[p.page])
	case p.page >= p.pageCount() && !p.liveSearch && p.vod != nil && p.vod.search != nil && searchTabs(p) != nil:
		a.reloadSearchTab(p)
	case p.page >= p.pageCount() && !p.liveSearch && p.vod != nil:
		if l := p.vod.search; l != nil {
			l.reset()
			l.grid = ui.GridState{}
		}
	case p.page >= p.pageCount():
		if l := a.state(p.live).search; l != nil {
			l.reset()
		}
	case p.page == nf:
		l := a.state(p.live).recommend
		l.reset()
		l.grid = ui.GridState{}
	case p.page == p.followPage():
		a.state(p.live).followed = nil
	case p.page == p.historyPage():
		a.state(p.live).watched = nil
	default: // 分区
		st := a.state(p.live)
		if st.area != nil {
			st.area.reset()
		} else if !st.catsBusy {
			st.cats, st.catsErr = nil, nil
		}
	}
}

// goBack leaves the page showing for the one it was opened from: an
// uploader's page for the list, an area's rooms for the areas, what a
// search found for the page before it.
func (a *App) goBack() {
	p := a.cur
	if p == nil {
		return
	}
	switch {
	case p.vod != nil && p.vod.author != nil:
		p.vod.author = nil
	case p.page >= p.pageCount():
		if p.live != nil {
			st := a.state(p.live)
			st.query = st.searched
		}
		p.closeSearch()
	case p.live != nil && p.page > p.feeds() && p.page != p.followPage() && p.page != p.historyPage():
		if st := a.state(p.live); st.sub != nil {
			st.sub, st.area = nil, nil
		}
	}
}

// cmdName is ⌘ and key as the tips write them: ⌘R, or Ctrl+R off macOS.
func cmdName(key string) string {
	if ui.Cmd == ui.Super {
		return "⌘" + key
	}
	return "Ctrl+" + key
}
