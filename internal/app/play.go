package app

// Where a player opens: in place of the window last in front, or in a
// window of its own.

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// windowToReplace is the player window what opens now takes the place
// of: the one last in front, unless a click opens windows of their own
// (multiWindow) or this one does (forceNew); nil for none.
func (a *App) windowToReplace() managed {
	if m := a.inPlace; m != nil && !m.window().IsDestroyed() {
		return m
	}
	if a.multiWindow || a.forceNew {
		return nil
	}
	if m := a.lastPlayer; m != nil && !m.window().IsDestroyed() && replaceable(m) {
		return m
	}
	ms := a.managedWindows()
	for i := len(ms) - 1; i >= 0; i-- {
		if replaceable(ms[i]) {
			return ms[i]
		}
	}
	return nil
}

// replaceable says whether a click may close m for what it opens: 刷视频窗口
// stays, as clicks there go on in the window.
func replaceable(m managed) bool {
	_, swipe := m.(*swipePane)
	return !swipe
}

// inPlaceOf has o open the window where old's is, as large; nil old
// leaves o as it is.
func inPlaceOf(old managed, o mygo.WindowOptions) mygo.WindowOptions {
	if old == nil || old.window().IsDestroyed() {
		return o
	}
	if ow := old.window(); !ow.IsFullScreen() && !ow.IsMaximized() {
		b := ow.Bounds()
		o.Position, o.Width, o.Height = &mygo.Point{X: b.X, Y: b.Y}, b.Width, b.Height
	}
	return o
}

// takePlace closes old's window for w, which opened where it was (inPlaceOf),
// maximizing w or taking it to full screen as old's was.
func takePlace(old managed, w *mygo.Window) {
	if old == nil {
		return
	}
	ow := old.window()
	if ow.IsDestroyed() || ow == w {
		return
	}
	switch {
	case ow.IsFullScreen():
		w.SetFullScreen(true)
	case ow.IsMaximized():
		w.Maximize()
	}
	ow.Close()
}

// playOnClick makes el open a player with open, as every click leading to
// one does: a click in place of the player window last in front, ⌘-click
// (Ctrl elsewhere) or a middle click in a window of its own; with
// multiWindow on (设置 › 播放), any click does. Opens not of a click, as a
// notification's or a pasted link's, are as a click.
func (a *App) playOnClick(el ui.Element, open func()) ui.Element {
	inNew := func() { a.openNew(open) }
	return el.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Button != 2 {
			return false
		}
		if ev.Kind == ui.InputPointerUp && !ev.Canceled {
			inNew()
		}
		return ev.Kind == ui.InputPointerDown || ev.Kind == ui.InputPointerUp
	}).OnClick(func() {
		if el.ClickModifiers()&ui.Cmd != 0 {
			inNew()
			return
		}
		open()
	})
}

// openNew runs open with the player it opens in a window of its own.
func (a *App) openNew(open func()) {
	a.forceNew = true
	defer func() { a.forceNew = false }()
	open()
}

// playCard is playOnClick for what plays a room or a video, with a menu of
// the same ways to open it on the right button, and the copying of its
// page's link ("" for none), then what more adds.
func (a *App) playCard(el ui.Element, link string, open func(), more ...func(m *ui.Menu)) ui.Element {
	a.playOnClick(el, open)
	return el.ContextMenu(func(m *ui.Menu) {
		if m.Item("播放").Chosen() {
			open()
		}
		if !a.multiWindow && m.Item("在新窗口播放").Chosen() {
			a.openNew(open)
		}
		if link != "" {
			m.Separator()
			if m.Item("复制链接").Chosen() {
				copyText(link)
			}
		}
		for _, f := range more {
			m.Separator()
			f(m)
		}
	})
}

// roomURL is the page of room id on platform site, "" if unknown.
func roomURL(site, id string) string {
	switch site {
	case "douyin":
		return "https://live.douyin.com/" + id
	case "bilibili":
		return "https://live.bilibili.com/" + id
	case "huya":
		return "https://www.huya.com/" + id
	}
	return ""
}
