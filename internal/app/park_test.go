package app

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

type fakeParker struct {
	fakeManaged
	parks, opens int
}

func (f *fakeParker) park()         { f.parks++ }
func (f *fakeParker) unparkPaused() { f.opens++ }

// What 后台自动暂停 paused lets its player go after parkAfter, once; seen
// before that, or played by hand, it keeps it.
func TestHiddenPlayerLetGo(t *testing.T) {
	a := &App{autoPause: true}
	m := &fakeParker{fakeManaged: fakeManaged{id: "m", canPause: true, plays: true}}
	t0 := time.Now()
	out, in := sights(nil, m), sights(map[managed]bool{m: true}, m)

	a.applySight(out, t0)
	a.applySight(out, t0.Add(parkAfter-time.Second))
	a.applySight(in, t0.Add(parkAfter-time.Second))
	a.applySight(out, t0.Add(parkAfter))
	a.applySight(out, t0.Add(parkAfter+time.Second))
	if m.parks != 0 {
		t.Fatal("let go of before parkAfter")
	}
	a.applySight(out, t0.Add(2*parkAfter))
	a.applySight(out, t0.Add(3*parkAfter))
	if m.parks != 1 {
		t.Fatalf("let go of %d times, want once", m.parks)
	}
	a.applySight(in, t0.Add(3*parkAfter))
	if !m.plays {
		t.Fatal("in sight again, it does not play")
	}

	a.applySight(out, t0)
	m.setPlaying(true)
	a.applySight(out, t0.Add(parkAfter))
	a.applySight(out, t0.Add(2*parkAfter))
	if m.parks != 1 {
		t.Fatal("played by hand out of sight, it was let go of")
	}
}

// waitingVOD's streams come only as their asker gives up.
type waitingVOD struct{ hudVOD }

func (waitingVOD) Stream(ctx context.Context, _, _ string, _ int) (vod.Stream, error) {
	<-ctx.Done()
	return vod.Stream{}, ctx.Err()
}
func (waitingVOD) ReportProgress(context.Context, string, string, time.Duration) error { return nil }

// parkableWindow is a video at 1:00, at 1080P picked in the bar, the next
// opened ahead.
func parkableWindow(t *testing.T) (*videoWindow, *streamPlayer) {
	v := vod.Video{ID: "v1", Title: "一"}
	ahead := fakePlayer(true)
	vw := &videoWindow{app: &App{}, st: &vodState{p: waitingVOD{hudVOD{id: "bilibili"}}}, key: "k", video: v, volume: 1, speed: 1,
		detail: &vod.Detail{Video: v, Parts: []vod.Part{{ID: "p1"}}}, stream: vod.Stream{Quality: vod.Quality{ID: 80, Name: "1080P"}},
		player: fakePlayer(true), ctx: context.Background(), post: func(func()) {},
		swipe: &swipeQueue{list: fixedList([]vod.Video{v}), ready: map[string]*readyVideo{"v2": {pl: ahead}}}}
	t.Cleanup(vw.stop)
	return vw, ahead
}

// A video let go of closes its players, still says it is paused, and
// opens again where it was, at the definition it had.
func TestParkKeepsPlace(t *testing.T) {
	vw, ahead := parkableWindow(t)
	pl := vw.player
	vw.park()
	if vw.player != nil || !pl.closed || !ahead.closed {
		t.Fatalf("still open: player %v ahead %v", !pl.closed, !ahead.closed)
	}
	if vw.parked == nil || *vw.parked != (parkedVideo{quality: 80, at: time.Minute}) {
		t.Fatalf("noted %+v", vw.parked)
	}
	if !vw.pausable() || vw.playing() || vw.state() != "已暂停" {
		t.Fatalf("pausable %v playing %v state %q", vw.pausable(), vw.playing(), vw.state())
	}
	vw.togglePlay()
	if vw.parked != nil || vw.cancel == nil || vw.status == "" {
		t.Fatal("played, it does not open again")
	}
}

// Paused by hand after it was let go of, it opens in sight and stays paused.
func TestParkedPausedByHand(t *testing.T) {
	vw, _ := parkableWindow(t)
	vw.park()
	vw.unparkPaused()
	if vw.parked != nil || vw.cancel == nil {
		t.Fatal("in sight, it does not open")
	}
	vw.play(fakePlayer(true), 0, time.Minute)
	if !vw.player.Paused() {
		t.Fatal("paused by hand, it plays")
	}
	vw.loadFrom(0, 0, 0, 0, false)
	vw.play(fakePlayer(true), 0, 0)
	if vw.player.Paused() {
		t.Fatal("what opens next stays paused too")
	}
}

// The browser's swipe page lets its player go once the browser is out of
// sight long, does not open it again as it builds there, and does in sight.
func TestHiddenBrowserLetsSwipeGo(t *testing.T) {
	vw, _ := parkableWindow(t)
	a := vw.app
	a.autoPause = true
	l := vw.swipe.list
	sw := &swipePane{a: a, st: vw.st, list: l, gen: l.gen, vw: vw}
	vw.embed, vw.st.swipe = sw, sw
	a.vods = []*vodState{vw.st}
	vw.player.paused = false

	a.mainSight(false)
	if sw.release == nil {
		t.Fatal("out of sight, its player is never let go of")
	}
	build := func() {
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(appTheme)
			ui.Row(c).Fill().Children(func() { a.swipeView(c, vw.st, l) })
		}, hudTestW, 720)
		tt.Frame()
	}
	build()
	if sw.release == nil {
		t.Fatal("built out of sight, it is kept")
	}
	sw.release.Stop()
	sw.letGo()
	build()
	if vw.player != nil || vw.parked == nil || !sw.released {
		t.Fatal("built out of sight, it opened again")
	}
	a.mainSight(true)
	build()
	if vw.parked != nil || sw.released || vw.cancel == nil {
		t.Fatal("in sight again, it does not open")
	}
}
