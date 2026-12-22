package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/media"
	"myvideo/internal/vod"
)

// readyLayers has every layer ready for display, as a video opened ahead
// is before its layer is ever placed in the window.
func readyLayers(t *testing.T) {
	old := layerReady
	layerReady = func(*media.Layer) bool { return true }
	t.Cleanup(func() { layerReady = old })
}

// A video opened ahead is ready for display before its layer is placed in
// sight: handed over by a swipe, its cover stays over it until the layer
// has been in sight a while, not only until it says it is ready, which
// showed the layer's black a frame or more as the cover went (the swipe
// flashed black).
func TestSwipeHandoverKeepsCoverUntilLayerSettles(t *testing.T) {
	readyLayers(t)
	crop, origin := coverServer(t)
	v := vod.Video{ID: "v2", Title: "下一条", Cover: crop, Poster: origin}
	l := &videoList{}
	l.items = []vod.Video{{ID: "v1"}, v}
	pl := &streamPlayer{live: &fakeLive{dur: time.Minute}, vod: true, native: true, paused: true, layer: &media.Layer{}}
	vw := &videoWindow{app: &App{}, st: &vodState{p: hudVOD{id: "douyin"}}, key: "k", video: v, volume: 1, speed: 1,
		player: pl, detail: &vod.Detail{Video: v}, swipe: &swipeQueue{list: l, idx: 1, ready: map[string]*readyVideo{}}}
	const w, h = 480, 800
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() { vw.stage(c) })
	}, w, h)

	// Ready, but not yet placed in sight.
	if px, ok := centerRed(tt, w, h); !ok {
		t.Fatalf("a ready layer not yet in sight shows %v, not the cover", px)
	}
	// Just placed: its picture is still on its way.
	pl.placedAt = time.Now()
	if px, ok := centerRed(tt, w, h); !ok {
		t.Fatalf("a layer just placed shows %v, not the cover", px)
	}
	// In sight long enough: the cover goes.
	pl.placedAt = time.Now().Add(-layerSettle - time.Millisecond)
	tt.Frame()
	if !pl.pictureShown() {
		t.Fatal("a settled, ready layer is not taken to show its picture")
	}
	if _, ok := centerRed(tt, w, h); ok {
		t.Fatal("the cover stays over a settled picture")
	}
}

// A layer hidden as another plays (end) settles anew when it shows again:
// going back to a video kept paused, its cover covers the layer's return.
func TestHiddenLayerSettlesAgain(t *testing.T) {
	readyLayers(t)
	pl := &streamPlayer{live: &fakeLive{dur: time.Minute}, vod: true, native: true, layer: &media.Layer{},
		placedAt: time.Now().Add(-time.Minute)}
	if !pl.pictureShown() {
		t.Fatal("settled layer not shown")
	}
	s := &nativeSurface{player: pl}
	s.begin(nil) // a frame where another plays, or none
	s.end()
	if !pl.placedAt.IsZero() || pl.pictureShown() {
		t.Fatalf("hidden layer still taken to show its picture: placed %v", pl.placedAt)
	}
}

func TestLayerSettled(t *testing.T) {
	now := time.Now()
	for _, c := range []struct {
		at   time.Time
		want bool
	}{
		{time.Time{}, false},
		{now, false},
		{now.Add(-layerSettle / 2), false},
		{now.Add(-layerSettle), true},
		{now.Add(-time.Second), true},
	} {
		if got := layerSettled(c.at, now); got != c.want {
			t.Errorf("placed %v ago: %v, want %v", now.Sub(c.at), got, c.want)
		}
	}
}
