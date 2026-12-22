package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// sights is each of ms seen or not, as seen says.
func sights(seen map[managed]bool, ms ...managed) []sight {
	ss := make([]sight, len(ms))
	for i, m := range ms {
		ss[i] = sight{m: m, seen: seen[m]}
	}
	return ss
}

// A video out of sight pauses at once and plays again in sight; one in
// sight (tiled beside the one in front) plays on.
func TestAutoPauseVideoOutOfSight(t *testing.T) {
	a := &App{autoPause: true}
	hid := &fakeManaged{id: "hid", canPause: true, plays: true}
	tiled := &fakeManaged{id: "tiled", canPause: true, plays: true}
	now := time.Now()

	a.applySight(sights(map[managed]bool{tiled: true}, hid, tiled), now)
	if hid.plays || !tiled.plays {
		t.Fatalf("out of sight playing %v, in sight playing %v: want paused, playing", hid.plays, tiled.plays)
	}
	a.applySight(sights(map[managed]bool{hid: true, tiled: true}, hid, tiled), now)
	if !hid.plays {
		t.Fatal("what it paused does not play again in sight")
	}
}

// What was paused by hand stays paused in sight; what was played by hand
// out of sight plays on until seen.
func TestAutoPauseLeavesHandsAlone(t *testing.T) {
	a := &App{autoPause: true}
	byHand := &fakeManaged{id: "hand", canPause: true}
	m := &fakeManaged{id: "m", canPause: true, plays: true}
	now := time.Now()
	out := sights(nil, byHand, m)
	in := sights(map[managed]bool{byHand: true, m: true}, byHand, m)

	a.applySight(out, now)
	a.applySight(in, now)
	if byHand.plays {
		t.Fatal("a video paused by hand played as it came in sight")
	}

	a.applySight(out, now)
	m.setPlaying(true) // 播放窗口's play, out of sight
	a.applySight(out, now)
	a.applySight(out, now)
	if !m.plays {
		t.Fatal("played by hand out of sight, it was paused again")
	}
	a.applySight(in, now)
	a.applySight(out, now)
	if m.plays {
		t.Fatal("seen and out of sight again, it plays on")
	}
}

// A live room pauses once out of sight for liveHiddenFor, not as the
// windows are gone through; seen meanwhile, it waits anew.
func TestAutoPauseLiveWaits(t *testing.T) {
	a := &App{autoPause: true}
	room := &fakeManaged{id: "room", canPause: true, plays: true, isLive: true}
	t0 := time.Now()
	out, in := sights(nil, room), sights(map[managed]bool{room: true}, room)

	a.applySight(out, t0)
	a.applySight(out, t0.Add(liveHiddenFor-time.Second))
	if !room.plays {
		t.Fatal("live room paused before liveHiddenFor")
	}
	a.applySight(in, t0.Add(liveHiddenFor-time.Second))
	a.applySight(out, t0.Add(liveHiddenFor))
	a.applySight(out, t0.Add(liveHiddenFor+time.Second))
	if !room.plays {
		t.Fatal("seen in between, the room did not wait anew")
	}
	a.applySight(out, t0.Add(2*liveHiddenFor+time.Second))
	if room.plays {
		t.Fatal("live room out of sight for liveHiddenFor still plays")
	}
	a.applySight(in, t0.Add(3*liveHiddenFor))
	if !room.plays {
		t.Fatal("live room does not play again in sight")
	}
}

// Turned off, what it paused plays again, and nothing more pauses.
func TestAutoPauseOff(t *testing.T) {
	a := &App{autoPause: true}
	m := &fakeManaged{id: "m", canPause: true, plays: true}
	a.applySight(sights(nil, m), time.Now())
	a.autoPause = false
	a.applySight(sights(nil, m), time.Now())
	if !m.plays {
		t.Fatal("turned off, what it paused stays paused")
	}
	a.applySight(sights(nil, m), time.Now())
	if !m.plays {
		t.Fatal("turned off, it still pauses")
	}
}

// A live room paused for being out of sight lets go of its recording, to
// play the room as it is on its return, not on from where it paused.
func TestLivePauseInBackgroundStopsRecording(t *testing.T) {
	pw, rec, q := shiftWindow(t)
	pw.pauseInBackground()
	q.wait()
	if !pw.paused || pw.player != nil || !rec.closed || pw.shift != nil || !pw.pausedAt.IsZero() {
		t.Fatalf("paused %v player %v recording closed %v pausedAt %v", pw.paused, pw.player, rec.closed, pw.pausedAt)
	}
	if _, ok := pw.resumeAt(); ok {
		t.Fatal("played again, it would replay from the pause")
	}
}

// A window is covered by one holding it whole, not by one beside it or
// over a part of it.
func TestCoveredBy(t *testing.T) {
	r := mygo.Rectangle{X: 100, Y: 100, Width: 400, Height: 300}
	for _, c := range []struct {
		name string
		over []mygo.Rectangle
		want bool
	}{
		{"none", nil, false},
		{"whole", []mygo.Rectangle{{X: 0, Y: 0, Width: 1000, Height: 800}}, true},
		{"same", []mygo.Rectangle{r}, true},
		{"tiled beside", []mygo.Rectangle{{X: 500, Y: 100, Width: 400, Height: 300}}, false},
		{"part", []mygo.Rectangle{{X: 0, Y: 0, Width: 300, Height: 800}}, false},
	} {
		if got := coveredBy(r, c.over); got != c.want {
			t.Errorf("%s: covered %v, want %v", c.name, got, c.want)
		}
	}
}

// 后台自动暂停 is on by default, and kept off once turned off.
func TestAutoPausePref(t *testing.T) {
	a := testApp(t)
	a.applyPrefs(prefs{})
	if !a.autoPause {
		t.Fatal("后台自动暂停 is off by default")
	}
	if a.currentPrefs().NoPause {
		t.Fatal("on, it is saved as off")
	}
	a.autoPause = false
	if pr := a.currentPrefs(); !pr.NoPause {
		t.Fatal("off, it is not saved as off")
	}
}

// 全部暂停 is by hand: what it auto-paused before stays paused in sight.
// 全部播放 out of sight is by hand too: nothing pauses before seen.
func TestAutoPauseAllByHand(t *testing.T) {
	a := &App{autoPause: true}
	front := &fakeManaged{id: "front", canPause: true, plays: true}
	hid := &fakeManaged{id: "hid", canPause: true, plays: true}
	now := time.Now()
	ms := []managed{front, hid}
	a.applySight(sights(map[managed]bool{front: true}, ms...), now)
	a.togglePlaying(ms) // 全部暂停
	a.applySight(sights(map[managed]bool{front: true, hid: true}, ms...), now)
	if hid.plays {
		t.Fatal("paused by 全部暂停, it played again as it came in sight")
	}
	a.applySight(sights(map[managed]bool{front: true}, ms...), now)
	a.togglePlaying(ms) // 全部播放
	a.applySight(sights(map[managed]bool{front: true}, ms...), now)
	if !hid.plays {
		t.Fatal("played by 全部播放 out of sight, it was paused again")
	}
}

// Turned off and on again, a live room waits liveHiddenFor anew.
func TestAutoPauseOffForgets(t *testing.T) {
	a := testApp(t)
	a.applyPrefs(prefs{}) // on by default
	room := &fakeManaged{id: "room", canPause: true, plays: true, isLive: true}
	t0 := time.Now()
	a.applySight(sights(nil, room), t0)
	a.setAutoPause(false)
	a.setAutoPause(true)
	a.applySight(sights(nil, room), t0.Add(liveHiddenFor+time.Second))
	if !room.plays {
		t.Fatal("turned on again, the room paused without waiting")
	}
	if len(a.vis.hidden) != 1 {
		t.Fatalf("hidden = %v", a.vis.hidden)
	}
}

// The browser's swipe page, paused as the browser went out of sight, does
// not play on as it builds while still out of sight, but on its return; a
// swipe window of its own plays on as it builds.
func TestMainSwipeWaitsForSight(t *testing.T) {
	a := &App{autoPause: true}
	sw := &swipePane{a: a, resume: true}
	a.vis.mainHid = true
	if sw.playsOn() {
		t.Fatal("the browser's swipe page plays on out of sight")
	}
	if own := (&swipePane{a: a, resume: true, own: &mygo.Window{}}); !own.playsOn() {
		t.Fatal("a swipe window of its own does not play on")
	}
	a.mainSight(true)
	if !sw.playsOn() {
		t.Fatal("back in sight, the swipe page does not play on")
	}
}

// A window covered whole by another app's is out of sight even when it is
// the app's window last in front; partly covered, it plays on.
func TestSeenAsFrontOccluded(t *testing.T) {
	never := func() bool { t.Fatal("own windows looked at"); return false }
	if seenAs(true, true, never) {
		t.Fatal("the window in front, covered whole by another app's, is seen")
	}
	if !seenAs(false, true, never) {
		t.Fatal("the window in front, not covered whole, is not seen")
	}
	if seenAs(false, false, func() bool { return true }) {
		t.Fatal("a window covered whole by the app's own later one is seen")
	}
	if !seenAs(false, false, func() bool { return false }) {
		t.Fatal("a window nothing covers is not seen")
	}
}
