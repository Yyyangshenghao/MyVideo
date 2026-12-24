package app

import (
	"math"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// managed is a player in a window of its own, as the browser's 播放窗口
// panel lists and controls it, whatever its platform.
type managed interface {
	window() *mygo.Window
	platformID() string
	name() string  // what plays
	state() string // who, and how it plays, under the name
	pausable() bool
	playing() bool
	setPlaying(on bool)
	isMuted() bool
	setMute(m bool)
	opened() int   // the order the windows opened in
	live() bool    // a live room, not a video
	cover() string // the picture of what plays, "" none
}

var (
	iconWindows      = svgIcon(`<rect x="3.5" y="7.5" width="13" height="10" rx="2"/><path d="M7.5 4.5h11a2 2 0 0 1 2 2v8"/>`)
	iconTile         = svgIcon(`<rect x="4" y="4" width="7" height="7" rx="1.5"/><rect x="13" y="4" width="7" height="7" rx="1.5"/><rect x="4" y="13" width="7" height="7" rx="1.5"/><rect x="13" y="13" width="7" height="7" rx="1.5"/>`)
	iconHome         = svgIcon(`<path d="M4.5 11L12 4.5l7.5 6.5"/><path d="M6.5 9.5v9h11v-9"/><path d="M10 18.5v-5h4v5"/>`)
	iconRowsCompact  = svgIcon(`<path d="M4 6.5h16M4 12h16M4 17.5h16"/>`)
	iconRowsDetailed = svgIcon(`<rect x="3.5" y="4.5" width="7" height="6" rx="1.2"/><rect x="3.5" y="13.5" width="7" height="6" rx="1.2"/><path d="M13.5 6.5h7M13.5 9h4.5M13.5 15.5h7M13.5 18h4.5"/>`)
	iconSolo         = svgIcon(`<path d="M4.5 14v-2a7.5 7.5 0 0 1 15 0v2"/><rect x="3.5" y="13.5" width="4" height="6" rx="1.5"/><rect x="16.5" y="13.5" width="4" height="6" rx="1.5"/>`)
)

// managedWindows is the players in windows of their own, oldest first.
func (a *App) managedWindows() []managed {
	var ms []managed
	for _, pw := range a.players {
		if pw.win != nil && !pw.win.IsDestroyed() {
			ms = append(ms, pw)
		}
	}
	for _, vw := range a.videos {
		if vw.win != nil && !vw.win.IsDestroyed() {
			ms = append(ms, vw)
		}
	}
	for _, st := range a.vods {
		if sw := st.swipeWin; sw != nil && sw.own != nil && !sw.own.IsDestroyed() {
			ms = append(ms, sw)
		}
	}
	sort.Slice(ms, func(i, j int) bool { return ms[i].opened() < ms[j].opened() })
	return ms
}

// track notes m's window as opened, for the panel; with 声音独占 on, the
// window that comes to the front is the one heard.
func (a *App) track(m managed) int {
	devAdd(devWindows, 1)
	a.openSeq++
	a.focused(m.window()) // the new window is the one in front
	a.watchSight(m.window())
	m.window().OnFocus(func() {
		a.lastPlayer = m
		if a.soloAudio {
			a.solo(m)
		}
		a.economize()
	})
	a.lastPlayer = m // the new window is the one in front
	if a.soloAudio {
		a.solo(m)
	}
	a.economize()
	a.windowsChanged()
	return a.openSeq
}

// untrack forgets m as its window closes.
func (a *App) untrack(m managed) {
	devAdd(devWindows, -1)
	if a.lastPlayer == m {
		a.lastPlayer = nil
	}
	delete(a.windowStates, m)
	a.trimSoon()
	if a.win != nil && !a.win.IsDestroyed() {
		a.win.Update(func() { // once m is gone from a.players: one room left plays as chosen
			a.economize()
			a.checkSight() // what it covered plays again
		})
	}
	a.windowsChanged()
}

// playerClosed brings the browser back as the last player window (刷视频窗口
// included) closes, with 关闭播放窗口后打开主窗口 on. One replaced by a
// click is not the last: its successor is open already.
func (a *App) playerClosed() {
	if !a.returnMain || a.quitting || len(a.managedWindows()) > 0 {
		return
	}
	a.showMain()
}

// windowsChanged redraws the browser for the count on its button and the panel.
func (a *App) windowsChanged() {
	if a.win != nil && !a.win.IsDestroyed() {
		a.win.Invalidate()
	}
}

// watch redraws the panel when m's state changed since its last frame.
func (a *App) watch(m managed) {
	if a.windowStates == nil {
		a.windowStates = map[managed]string{}
	}
	s := m.state() + "|" + strconv.FormatBool(m.playing()) + strconv.FormatBool(m.isMuted()) + "|" + m.name()
	if a.windowStates[m] != s {
		a.windowStates[m] = s
		if a.shows(overlayWindows) {
			a.windowsChanged()
		}
	}
}

// solo mutes every player but m.
func (a *App) solo(m managed) {
	for _, o := range a.managedWindows() {
		o.setMute(o != m)
	}
}

func (a *App) setSolo(on bool) {
	a.soloAudio = on
	a.savePrefs()
	if on && a.lastPlayer != nil && !a.lastPlayer.window().IsDestroyed() {
		a.solo(a.lastPlayer)
	}
}

func windowsPlaying(ms []managed) bool {
	for _, m := range ms {
		if m.playing() {
			return true
		}
	}
	return false
}

func windowsMuted(ms []managed) bool {
	for _, m := range ms {
		if !m.isMuted() {
			return false
		}
	}
	return true
}

// toggleAllPlaying pauses every player window when one plays, else plays them all on.
func (a *App) toggleAllPlaying() { a.togglePlaying(a.managedWindows()) }

// togglePlaying pauses ms when one plays, else plays them all on.
func (a *App) togglePlaying(ms []managed) {
	on := !windowsPlaying(ms)
	for _, m := range ms {
		if m.pausable() {
			m.setPlaying(on)
		}
	}
	a.handled(ms, on)
	a.windowsChanged()
}

// toggleAllMuted mutes every player window, or lets them all be heard
// when all are muted.
func (a *App) toggleAllMuted() { a.toggleMuted(a.managedWindows()) }

// toggleMuted mutes ms, or lets them all be heard when all are muted.
func (a *App) toggleMuted(ms []managed) {
	if len(ms) == 0 {
		return
	}
	mute := !windowsMuted(ms)
	if mute && a.soloAudio {
		a.setSolo(false) // all muted is not one heard
	}
	for _, m := range ms {
		m.setMute(mute)
	}
	a.windowsChanged()
}

// bringUp shows m's window in front.
func bringUp(m managed) {
	w := m.window()
	if w.IsMinimized() {
		w.Restore()
	}
	w.Show()
	w.Focus()
}

// tileWindows lays ms out in a grid over the work area of the browser's
// display, as many columns as rows or one more.
func (a *App) tileWindows(ms []managed) {
	if len(ms) == 0 {
		return
	}
	area := mygo.Screen.DisplayMatching(a.win.Bounds()).WorkArea
	cols := int(math.Ceil(math.Sqrt(float64(len(ms)))))
	rows := (len(ms) + cols - 1) / cols
	w, h := area.Width/cols, area.Height/rows
	for i, m := range ms {
		win := m.window()
		if win.IsFullScreen() {
			win.SetFullScreen(false)
		}
		if win.IsMinimized() {
			win.Restore()
		}
		if win.IsMaximized() {
			win.Unmaximize()
		}
		row, col := i/cols, i%cols
		win.SetBounds(mygo.Rectangle{X: area.X + col*w, Y: area.Y + row*h, Width: w, Height: h})
		win.ShowInactive()
	}
}

// windowsButton is the way to the 播放窗口 panel at the top right, with
// how many are open.
func (a *App) windowsButton(c *ui.Context) {
	t := c.Theme()
	n := len(a.managedWindows())
	ui.Box(c.Key("windows-btn")).Size(34, 34).Shrink(0).Children(func() {
		if iconPill(c.Key("windows"), iconWindows, "播放窗口（"+windowsShortcut()+"）", false).Clicked() {
			a.toggleOverlay(overlayWindows)
		}
		if n > 0 {
			ui.Box(c).Absolute().Top(-3).Right(-3).Height(16).MinWidth(16).Padding(0, 4).Radius(8).
				Background(accentFill(t).rest).Center().Children(func() {
				ui.Text(c, strconv.Itoa(n)).FontSize(10).FontWeight(700).FontFeatures("tnum").TextColor(t.AccentText).SingleLine()
			})
		}
	})
}

func windowsShortcut() string {
	if ui.Cmd == ui.Super {
		return "⇧⌘P"
	}
	return "Ctrl+Shift+P"
}

// iconCloseAll is a window crossed out, as a bare × in the panel's corner
// would read as closing the panel.
var iconCloseAll = chromeIcon(`<rect x="3.5" y="5" width="17" height="14" rx="3"/><path d="M9.5 9.5l5 5M14.5 9.5l-5 5"/>`)

// panelButton is a 28px round button in the panel: on is a setting turned
// on, near white as DESIGN.md has what is done.
func panelButton(c *ui.Context, icon *ui.SVG, label string, on bool) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Size(28, 28).Radius(14).Shrink(0).Cursor(ui.CursorPointer).Label(label).Tooltip(label).Transition(hoverFade)
	bg, fg := t.SurfacePressed.Alpha(0), t.TextMuted
	switch {
	case on:
		bg, fg = accentFill(t).rest, t.AccentText
	case b.Hovered():
		bg, fg = t.SurfacePressed, t.Text
	}
	return b.Background(bg).TextColor(fg).Center().Children(func() {
		ui.Icon(c, icon).Size(15, 15)
	})
}

// windowsPanel is 播放窗口: every player window, whichever its platform,
// to pause, mute, bring up or close, one by one or all at once; right is
// the panel's distance from the window's right edge.
func (a *App) windowsPanel(c *ui.Context, right float32) {
	if !a.shows(overlayWindows) {
		return
	}
	t := c.Theme()
	all := a.managedWindows()
	var ps []*platform // the platforms playing, in the switcher's order
	for _, p := range a.platforms {
		if slices.ContainsFunc(all, func(m managed) bool { return m.platformID() == p.id }) {
			ps = append(ps, p)
		}
	}
	if !slices.ContainsFunc(ps, func(p *platform) bool { return p.id == a.windowsPlatform }) {
		a.windowsPlatform = "" // none of it left
	}
	var ms []managed // those shown, which the buttons over them act on
	for _, m := range all {
		if (a.windowsKind == watchLive && !m.live()) || (a.windowsKind == watchVideos && m.live()) ||
			(a.windowsPlatform != "" && m.platformID() != a.windowsPlatform) {
			continue
		}
		ms = append(ms, m)
	}
	ui.Box(c.Key("windows-backdrop")).Absolute().Top(0).Left(0).Right(0).Bottom(0).ZIndex(44).
		HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown {
				a.closeOverlay(overlayWindows)
				return true
			}
			return false
		})
	_, h := c.Size()
	width := float32(400)
	if a.windowsDetailed {
		width = 480 // the covers take what the titles had
	}
	ui.Column(c.Key("windows-panel")).Absolute().Top(48).Right(right).Width(width).Padding(6).Gap(2).Radius(14).
		Background(inksOf(c).pop).Border(1, t.Border).Shadow(0, 8, 24, 0, inksOf(c).shadow).ZIndex(45).
		TransformOrigin(0.9, 0).Transition(menuMotion).Children(func() {
		ui.Row(c).Padding(6, 6, 6, 10).Gap(2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "播放窗口").FontSize(15).FontWeight(700)
			ui.Text(c, strconv.Itoa(len(ms))).FontSize(13).TextColor(inksOf(c).faint).FontFeatures("tnum").MarginLeft(6)
			ui.Spacer(c)
			if len(ms) == 0 {
				return
			}
			anyPlaying, allMuted := windowsPlaying(ms), windowsMuted(ms)
			icon, label := iconPause, "全部暂停"
			if !anyPlaying {
				icon, label = iconPlay, "全部继续"
			}
			if panelButton(c.Key("all-play"), icon, label, false).Clicked() {
				a.togglePlaying(ms)
			}
			icon, label = iconMuted, "全部静音"
			if allMuted {
				icon, label = iconVolume, "全部取消静音"
			}
			if panelButton(c.Key("all-mute"), icon, label, false).Clicked() {
				a.toggleMuted(ms)
			}
			if panelButton(c.Key("solo"), iconSolo, "声音独占：只有最前面的窗口出声", a.soloAudio).Clicked() {
				a.setSolo(!a.soloAudio)
			}
			if panelButton(c.Key("tile"), iconTile, "平铺所有窗口", false).Clicked() {
				a.closeOverlay(overlayWindows)
				a.tileWindows(ms)
			}
			if panelButton(c.Key("all-close"), iconCloseAll, "全部关闭", false).Clicked() {
				for _, m := range ms {
					m.window().Close()
				}
			}
		})
		if len(all) == 0 {
			ui.Text(c, "还没有打开的播放窗口").FontSize(13).TextColor(t.TextMuted).Padding(10, 10, 14)
			return
		}
		ui.Row(c).Padding(0, 6, 4, 4).Gap(4).AlignItems(ui.Center).Children(func() {
			sortSwitch(c, "windows-kind", &a.windowsKind, watchKinds...)
			ui.Spacer(c)
			if len(ps) > 1 {
				platformPicker(c, "wp", &a.windowsPlatform, ps)
			}
			icon, label := iconRowsDetailed, "详细列表"
			if a.windowsDetailed {
				icon, label = iconRowsCompact, "紧凑列表"
			}
			if panelButton(c.Key("windows-density"), icon, label, false).Clicked() {
				a.windowsDetailed = !a.windowsDetailed
				a.savePrefs()
			}
		})
		ui.Box(c).Height(1).Margin(0, 6, 4).Background(t.Border)
		if len(ms) == 0 {
			ui.Text(c, "没有符合的窗口").FontSize(13).TextColor(t.TextMuted).Padding(10, 10, 14)
			return
		}
		ui.Scroll(c.Key("windows-list")).MaxHeight(max(160, h-170)).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				for _, m := range ms {
					a.windowRow(c, m)
				}
			})
		})
	})
}

// windowRow is one player window: its platform, what plays and how, and
// its controls; the row brings the window up.
func (a *App) windowRow(c *ui.Context, m managed) {
	t := c.Theme()
	key := "win-" + strconv.Itoa(m.opened())
	b := ui.ButtonBase(c.Key(key)).Row().Padding(8, 6, 8, 10).Gap(10).Radius(10).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("切到 " + m.name()).Transition(hoverFade)
	bg := t.SurfaceHover.Alpha(0)
	if b.Hovered() {
		bg = t.SurfaceHover
	}
	if a.windowsDetailed {
		b.Padding(6)
	}
	b.Background(bg).Children(func() {
		p := a.platformFor(m.platformID())
		if a.windowsDetailed {
			mediaThumb(c, m.cover(), m.live(), -1)
			ui.Column(c).Grow(1).Shrink(1).Gap(3).Children(func() {
				ui.Text(c, m.name()).FontSize(13).FontWeight(700).MaxLines(2).Ellipsis("…")
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					if p != nil {
						platformLogo(c, p, 14)
					}
					ui.Text(c, m.state()).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Shrink(1)
				})
			})
		} else {
			if p != nil {
				platformLogo(c, p, 28)
			}
			ui.Column(c).Grow(1).Shrink(1).Gap(2).Children(func() {
				ui.Text(c, m.name()).FontSize(13).FontWeight(700).SingleLine().Ellipsis("…")
				ui.Text(c, m.state()).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
			})
		}
		icon, label := iconPause, "暂停"
		if !m.playing() {
			icon, label = iconPlay, "继续播放"
		}
		if panelButton(c.Key(key+"-play"), icon, label, false).Disabled(!m.pausable()).Clicked() {
			m.setPlaying(!m.playing())
		}
		icon, label = iconVolume, "静音"
		if m.isMuted() {
			icon, label = iconMuted, "取消静音"
		}
		if panelButton(c.Key(key+"-mute"), icon, label, false).Clicked() {
			m.setMute(!m.isMuted())
		}
		if panelButton(c.Key(key+"-close"), iconClear, "关闭窗口", false).Clicked() {
			m.window().Close()
		}
	})
	if b.Clicked() {
		bringUp(m)
	}
}

// A room in a window of its own. Pausing a live room lets go of its
// stream; playing on reads it anew, at the live edge.

func (pw *playerWindow) window() *mygo.Window { return pw.win }
func (pw *playerWindow) platformID() string   { return pw.site.ID() }
func (pw *playerWindow) opened() int          { return pw.seq }
func (pw *playerWindow) pausable() bool       { return pw.player != nil || pw.paused }
func (pw *playerWindow) playing() bool        { return pw.player != nil }
func (pw *playerWindow) isMuted() bool        { return pw.muted }
func (pw *playerWindow) live() bool           { return true }

func (pw *playerWindow) cover() string {
	if pw.detail != nil && pw.detail.Cover != "" {
		return pw.detail.Cover
	}
	return pw.room.Cover
}

func (pw *playerWindow) name() string {
	if pw.detail != nil && pw.detail.Title != "" {
		return pw.detail.Title
	}
	if pw.room.Title != "" {
		return pw.room.Title
	}
	return pw.title()
}

func (pw *playerWindow) state() string {
	user := pw.room.User
	if pw.detail != nil && pw.detail.User != "" {
		user = pw.detail.User
	}
	s := "正在进入…"
	switch {
	case pw.err != nil:
		s = humanErr(pw.err)
	case pw.paused:
		s = "已暂停"
	case pw.offline:
		s = "未开播，开播后自动播放"
	case pw.player != nil && pw.behind > 0:
		s = "回看 -" + clock(pw.behind)
	case pw.player != nil && pw.saving:
		s = "直播中（后台省流）"
	case pw.player != nil:
		s = "直播中"
	case pw.status != "":
		s = pw.status
	}
	return user + " · " + s
}

func (pw *playerWindow) setPlaying(on bool) {
	switch {
	case on && pw.paused:
		if behind, ok := pw.resumeAt(); ok {
			pw.playBehind(behind)
		} else {
			pw.load(-1)
		}
	case !on && pw.player != nil:
		pw.dropPending()
		recording := pw.canShift()
		pw.pauseHere()
		pw.paused, pw.status = true, ""
		if recording { // the recording goes on: play on from here
			pw.pausedAt = time.Now()
		}
	}
	if pw.win != nil { // none in tests
		pw.win.Invalidate()
	}
}

func (pw *playerWindow) setMute(m bool) {
	if pw.muted == m {
		return
	}
	pw.muted = m
	if pw.player != nil {
		pw.player.SetMuted(m)
	}
	pw.win.Invalidate()
}

// A video in a window of its own.

func (vw *videoWindow) window() *mygo.Window { return vw.win }
func (vw *videoWindow) platformID() string   { return vw.st.p.ID() }
func (vw *videoWindow) opened() int          { return vw.seq }
func (vw *videoWindow) pausable() bool {
	return vw.player != nil || vw.album != nil || vw.parked != nil
}
func (vw *videoWindow) playing() bool {
	if vw.album != nil {
		return !vw.album.paused
	}
	return vw.player != nil && !vw.player.Paused() && !vw.player.Ended()
}
func (vw *videoWindow) isMuted() bool { return vw.muted }
func (vw *videoWindow) live() bool    { return false }

func (vw *videoWindow) cover() string {
	if vw.detail != nil && vw.detail.Cover != "" {
		return vw.detail.Cover
	}
	return vw.video.Cover
}

func (vw *videoWindow) name() string {
	if vw.detail != nil && vw.detail.Title != "" {
		return vw.detail.Title
	}
	return vw.video.Title
}

func (vw *videoWindow) state() string {
	s := "正在读取…"
	switch pl := vw.player; {
	case vw.err != nil:
		s = humanErr(vw.err)
	case vw.album != nil && vw.album.paused:
		s = "已暂停"
	case vw.album != nil:
		s = "播放中"
	case pl != nil && pl.Ended():
		s = "播放结束"
	case pl != nil && pl.Paused(), vw.parked != nil:
		s = "已暂停"
	case pl != nil:
		s = "播放中"
	case vw.status != "":
		s = vw.status
	}
	if who := vw.video.Author.Name; who != "" {
		return who + " · " + s
	}
	return s
}

func (vw *videoWindow) setPlaying(on bool) {
	if s := vw.album; s != nil {
		if on {
			s.play(s.now())
		} else {
			s.pause(s.now())
		}
		vw.win.Invalidate()
		return
	}
	pl := vw.player
	if pl == nil {
		if on && vw.unpark() {
			vw.win.Invalidate()
		}
		return
	}
	switch {
	case on && pl.Ended():
		pl.Seek(0)
		pl.Play()
	case on && pl.Paused():
		vw.playOn()
	case !on && !pl.Paused():
		vw.pausePlayer()
		vw.report(true)
	}
	vw.win.Invalidate()
}

func (vw *videoWindow) setMute(m bool) {
	if vw.muted == m {
		return
	}
	vw.muted = m
	if vw.player != nil {
		vw.player.SetMuted(m)
	}
	if s := vw.album; s != nil && s.music != nil {
		s.music.SetMuted(m)
	}
	vw.win.Invalidate()
}

// 刷视频窗口: what plays is its videoWindow, nil until the list has a video.

func (sw *swipePane) platformID() string { return sw.st.p.ID() }
func (sw *swipePane) opened() int        { return sw.seq }
func (sw *swipePane) live() bool         { return false }
func (sw *swipePane) pausable() bool     { return sw.vw != nil && sw.vw.pausable() }
func (sw *swipePane) playing() bool      { return sw.vw != nil && sw.vw.playing() }

func (sw *swipePane) isMuted() bool {
	if sw.vw == nil {
		return sw.a.sound.Muted
	}
	return sw.vw.isMuted()
}

func (sw *swipePane) setMute(m bool) {
	if sw.vw != nil {
		sw.vw.setMute(m)
	}
}

func (sw *swipePane) setPlaying(on bool) {
	if sw.vw != nil {
		sw.vw.setPlaying(on)
	}
}

func (sw *swipePane) cover() string {
	if sw.vw == nil {
		return ""
	}
	return sw.vw.cover()
}

func (sw *swipePane) name() string {
	if sw.vw != nil && sw.vw.name() != "" {
		return sw.vw.name()
	}
	return sw.st.p.Name() + " · 刷视频"
}

func (sw *swipePane) state() string {
	if sw.vw == nil {
		return "刷视频 · 正在获取推荐…"
	}
	return "刷视频 · " + sw.vw.state()
}
