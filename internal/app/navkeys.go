package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// browserKeys are the browser's keys for its pages: ⌘F (⌘K) the search,
// ⌘R the page read anew, ⌘[ back to the page it came from.
func (a *App) browserKeys(c *ui.Context) {
	a.devKeys(c)
	if a.shows(overlaySettings) || a.login != nil {
		return
	}
	find := func() { a.searchField.SelectAll() }
	c.OnShortcut(ui.Cmd, ui.KeyF, find)
	c.OnShortcut(ui.Cmd, ui.KeyK, find)
	c.OnShortcut(ui.Cmd, ui.KeyR, a.refreshPage)
	c.OnShortcut(ui.Cmd, ui.KeyBracketLeft, a.goBack)
	c.OnShortcut(ui.Cmd|ui.Shift, ui.KeyF, a.globalFromBox)
}

// globalFromBox searches what the title bar's search holds on every
// platform (⌘⇧F); with nothing in it, it takes the focus first.
func (a *App) globalFromBox() {
	p := a.cur
	q := ""
	switch {
	case p == nil:
	case p.onLive():
		q = a.state(p.live).query
	case p.vod != nil:
		q = p.vod.query
	}
	if q = strings.TrimSpace(q); q == "" {
		a.searchField.SelectAll()
		a.toast("输入关键词后按 " + cmdName("⇧F") + " 在全部平台搜索")
		return
	}
	a.startGlobalSearch(q)
}

// refreshPage reads what the page showing lists anew, from its top.
func (a *App) refreshPage() {
	if a.globalOpen && a.global != nil {
		a.startGlobalSearch(a.global.query)
		return
	}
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
		l := p.vod.list(p.vod.p.Feeds()[p.page])
		l.reset()
		l.grid = ui.GridState{}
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
	if a.globalOpen {
		a.globalOpen = false
		return
	}
	p := a.cur
	if p == nil {
		return
	}
	switch {
	case p.vod != nil && p.vod.author != nil:
		p.vod.author = nil
	case p.page >= p.pageCount():
		if p.live != nil {
			a.state(p.live).query = ""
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
