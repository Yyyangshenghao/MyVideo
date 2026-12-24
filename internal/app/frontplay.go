package app

import (
	"time"

	"github.com/egoist/mygo"
)

// 后台自动暂停 (设置 › 窗口): what cannot be seen does not play. A player
// window minimized, or hidden whole behind other windows (any app's, where
// the system tells: macOS), pauses; one in sight plays on, with its sound,
// tiled beside the one in front or partly covered. The window last in front
// of the app's own plays on, covered by the app's others or partly by
// another app's: the one watched while working in another app; covered
// whole by another app's, it pauses too. A video pauses at once; a live
// room after liveHiddenFor, so that going through the windows does not
// reconnect them, and stops loading and recording (直播回看) altogether,
// to play the room as it is on its return. What it paused plays again in
// sight; what was paused by hand stays paused, and one played by hand out
// of sight plays on until it was seen.

// liveHiddenFor is how long a live room is out of sight before it pauses,
// as 后台直播省流 waits before it saves.
const liveHiddenFor = saverAfter

// sightEvery is how often the windows are looked at while any is open:
// what covers a window, another app's, tells it nothing. Each look is a few
// properties of a few windows.
const sightEvery = time.Second

// sightState is what 后台自动暂停 keeps.
type sightState struct {
	auto     map[managed]bool      // paused by it, to play again in sight
	autoAt   map[managed]time.Time // since when, till its player is let go of (parker)
	byHand   map[managed]bool      // played by hand out of sight: left playing until seen
	hidden   map[managed]time.Time // since when each playing live room is out of sight
	mainHid  bool                  // it paused the browser's swipe pages
	focusSeq int
	focus    map[*mygo.Window]int // the order the app's windows came to the front in
	tick     *time.Timer
}

// sight is whether a player window can be seen.
type sight struct {
	m    managed
	seen bool
}

// backgroundPauser is a player that pauses for being out of sight other
// than by hand: a live room lets go of its recording too.
type backgroundPauser interface{ pauseInBackground() }

// parker is a player that can let its player go while out of sight, to
// open again where it was as it plays on.
type parker interface {
	park()
	// unparkPaused opens one let go of and paused by hand since (全部暂停),
	// in sight again: paused where it was.
	unparkPaused()
}

// parkAfter is how long what 后台自动暂停 paused keeps its player, to play
// on at once: after it the player goes. Paused, one holds its decoder's
// pictures and what it read ahead, some 75 MB at 1080p.
const parkAfter = swipeRelease

// park lets go of the video's player and those opened ahead, noting where
// it was and at which definition for unpark.
func (vw *videoWindow) park() {
	if vw.swipe != nil {
		vw.swipe.closeWarm()
	}
	if pl := vw.player; pl != nil {
		at := pl.Position()
		if pl.Ended() {
			at = 0
		}
		vw.report(true)
		vw.parked = &parkedVideo{quality: vw.qualityID(), at: at}
	}
	vw.stop()
	vw.closeRoom()
	vw.app.trimSoon()
}

// parkedVideo is what a video let go of out of sight plays on from.
type parkedVideo struct {
	quality int
	at      time.Duration
}

// unpark opens a video park let go of where it was, and says whether it
// was let go of.
func (vw *videoWindow) unpark() bool {
	p := vw.parked
	if p == nil {
		return false
	}
	vw.load(vw.part, p.quality, p.at)
	return true
}

func (vw *videoWindow) unparkPaused() {
	if vw.unpark() {
		vw.startPaused = true
	}
}

// qualityID is the definition showing, as load takes it.
func (vw *videoWindow) qualityID() int {
	if id := vw.stream.Quality.ID; id != 0 {
		return id
	}
	return pinnedAuto
}

// park lets go of the swipe window's player.
func (sw *swipePane) park() {
	if sw.vw != nil {
		sw.vw.park()
	}
}

func (sw *swipePane) unparkPaused() {
	if sw.vw != nil {
		sw.vw.unparkPaused()
	}
}

// pauseInBackground pauses the room, loading and recording nothing more:
// in sight again it plays the room as it is.
func (pw *playerWindow) pauseInBackground() {
	pw.setPlaying(false)
	pw.dropRecording()
	pw.pausedAt = time.Time{}
}

// focused notes w as come to the front.
func (a *App) focused(w *mygo.Window) {
	if w == nil {
		return
	}
	if a.vis.focus == nil {
		a.vis.focus = map[*mygo.Window]int{}
	}
	a.vis.focusSeq++
	a.vis.focus[w] = a.vis.focusSeq
}

// watchSight looks at the windows again as w comes to the front, is
// minimized or comes back, and notes w gone as it closes.
func (a *App) watchSight(w *mygo.Window) {
	if w == nil {
		return
	}
	w.OnFocus(func() { a.focused(w); a.checkSight() })
	w.OnMinimize(a.checkSight)
	w.OnRestore(a.checkSight)
	w.OnShow(a.checkSight)
	w.OnHide(a.checkSight)
	w.OnClosed(func() { delete(a.vis.focus, w) })
}

// checkSight pauses what cannot be seen and plays again what it paused
// that can, and looks again in sightEvery while windows are open.
func (a *App) checkSight() {
	if a.win == nil || a.win.IsDestroyed() || !a.autoPause && len(a.vis.auto) == 0 && !a.vis.mainHid {
		return
	}
	ms := a.managedWindows()
	front := a.frontWindow(ms)
	ss := make([]sight, 0, len(ms))
	for _, m := range ms {
		ss = append(ss, sight{m: m, seen: a.inSight(m.window(), front, ms)})
	}
	a.applySight(ss, time.Now())
	a.mainSight(a.inSight(a.win, front, ms))
	if a.autoPause && (len(ms) > 0 || a.mainSwiping() || a.vis.mainHid) {
		a.sightSoon()
	}
}

// sightSoon has checkSight look again in sightEvery.
func (a *App) sightSoon() {
	if a.vis.tick != nil {
		return
	}
	a.vis.tick = time.AfterFunc(sightEvery, func() {
		if a.win == nil || a.win.IsDestroyed() {
			return
		}
		// On the main thread without drawing the browser anew.
		mygo.RunOnMain(func() {
			a.vis.tick = nil
			a.checkSight()
		})
	})
}

// frontWindow is the app's window last in front: the browser's or a
// player's.
func (a *App) frontWindow(ms []managed) *mygo.Window {
	front, best := a.win, a.vis.focus[a.win]
	for _, m := range ms {
		if w := m.window(); a.vis.focus[w] > best {
			front, best = w, a.vis.focus[w]
		}
	}
	return front
}

// inSight is whether w can be seen: not minimized or hidden, not covered
// whole by another app's window (where the system tells), and, but for the
// window in front, not by one of the app's that came to the front later.
func (a *App) inSight(w, front *mygo.Window, ms []managed) bool {
	if w == nil || w.IsDestroyed() || !w.IsVisible() || w.IsMinimized() {
		return false
	}
	return seenAs(windowOccluded(w), w == front || w.IsAlwaysOnTop(), func() bool {
		r, seq := w.Bounds(), a.vis.focus[w]
		over := make([]mygo.Rectangle, 0, len(ms)+1)
		for _, o := range append([]*mygo.Window{a.win}, windowsOf(ms)...) {
			if o != w && o != nil && !o.IsDestroyed() && a.vis.focus[o] > seq && o.IsVisible() && !o.IsMinimized() {
				over = append(over, o.Bounds())
			}
		}
		return coveredBy(r, over)
	})
}

// seenAs is whether a window shown can be seen: not covered whole by
// another app's window (occluded, where the system tells), even the one in
// front; over the app's own windows (in front, or 小窗 置顶), or else not
// covered whole by one of them that came to the front later.
func seenAs(occluded, overOwn bool, coveredByOwn func() bool) bool {
	if occluded {
		return false
	}
	return overOwn || !coveredByOwn()
}

func windowsOf(ms []managed) []*mygo.Window {
	ws := make([]*mygo.Window, 0, len(ms))
	for _, m := range ms {
		ws = append(ws, m.window())
	}
	return ws
}

// coveredBy is whether one of over holds r whole.
func coveredBy(r mygo.Rectangle, over []mygo.Rectangle) bool {
	for _, o := range over {
		if o.X <= r.X && o.Y <= r.Y && o.X+o.Width >= r.X+r.Width && o.Y+o.Height >= r.Y+r.Height {
			return true
		}
	}
	return false
}

// applySight pauses the players out of sight and plays again those it
// paused in sight; off, it plays again all it paused.
func (a *App) applySight(ss []sight, now time.Time) {
	st := &a.vis
	if st.auto == nil {
		st.auto, st.byHand, st.hidden = map[managed]bool{}, map[managed]bool{}, map[managed]time.Time{}
		st.autoAt = map[managed]time.Time{}
	}
	open := make(map[managed]bool, len(ss))
	for _, s := range ss {
		m := s.m
		open[m] = true
		if s.seen || !a.autoPause {
			delete(st.byHand, m)
			delete(st.hidden, m)
			if st.auto[m] {
				delete(st.auto, m)
				if !m.playing() {
					m.setPlaying(true)
				}
			} else if p, ok := m.(parker); ok {
				p.unparkPaused()
			}
			continue
		}
		switch {
		case st.byHand[m]:
		case st.auto[m]:
			if m.playing() { // played by hand where it cannot be seen
				delete(st.auto, m)
				st.byHand[m] = true
			} else if since, ok := st.autoAt[m]; ok && now.Sub(since) >= parkAfter {
				delete(st.autoAt, m) // once
				if p, ok := m.(parker); ok {
					p.park()
				}
			}
		case !m.playing() || !m.pausable():
			delete(st.hidden, m)
		case m.live():
			since, ok := st.hidden[m]
			if !ok {
				st.hidden[m] = now
				continue
			}
			if now.Sub(since) < liveHiddenFor {
				continue
			}
			delete(st.hidden, m)
			fallthrough
		default:
			if bp, ok := m.(backgroundPauser); ok {
				bp.pauseInBackground()
			} else {
				m.setPlaying(false)
			}
			st.auto[m], st.autoAt[m] = true, now
		}
	}
	for _, mp := range []map[managed]bool{st.auto, st.byHand} {
		for m := range mp {
			if !open[m] {
				delete(mp, m)
			}
		}
	}
	for m := range st.autoAt {
		if !st.auto[m] {
			delete(st.autoAt, m)
		}
	}
	for m := range st.hidden {
		if !open[m] {
			delete(st.hidden, m)
		}
	}
}

// mainSwiping is whether a swipe page of the browser plays.
func (a *App) mainSwiping() bool {
	for _, st := range a.vods {
		if sw := st.swipe; sw != nil && sw.vw != nil && sw.vw.playing() {
			return true
		}
	}
	return false
}

// mainSight pauses the browser's swipe pages as it goes out of sight; they
// play on as they show again (swipePane.resume), the browser drawn anew.
func (a *App) mainSight(seen bool) {
	if seen || !a.autoPause {
		if a.vis.mainHid {
			a.vis.mainHid = false
			if a.win != nil {
				a.win.Invalidate()
			}
		}
		return
	}
	for _, st := range a.vods {
		sw := st.swipe
		if sw == nil || sw.vw == nil || !sw.vw.playing() {
			continue
		}
		sw.hide(true)
		sw.vw.closeAhead()
		sw.releaseLater()
		a.vis.mainHid = true
	}
}

// setAutoPause turns 后台自动暂停 on or off: off, what it paused plays again.
func (a *App) setAutoPause(on bool) {
	a.autoPause = on
	a.savePrefs()
	a.checkSight()
	if !on {
		clear(a.vis.byHand)
		clear(a.vis.hidden)
	}
}

// handled notes ms played or paused by hand (全部播放 / 全部暂停): paused,
// none plays again for coming in sight; played, none pauses before seen.
func (a *App) handled(ms []managed, playing bool) {
	for _, m := range ms {
		delete(a.vis.auto, m)
		if playing && a.vis.byHand != nil {
			a.vis.byHand[m] = true
		}
	}
}
