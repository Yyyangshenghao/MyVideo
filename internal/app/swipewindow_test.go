package app

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// swipeWindow is a swiping window of its own, as an uploader's video opens
// in, at the second of a list of rooms (which open nothing in a test).
func swipeWindow(t *testing.T) (*videoWindow, *ui.Tester) {
	var vs []vod.Video
	for _, id := range []string{"v1", "v2", "v3", "v4"} {
		vs = append(vs, vod.Video{ID: id, LiveRoom: "9", Title: id, Author: vod.Author{Name: "作者"}})
	}
	l := fixedList(vs)
	a := &App{}
	st := &vodState{p: dragVOD{hudVOD{id: "douyin"}}}
	vw := &videoWindow{app: a, st: st, key: "k", video: vs[1], volume: 1, speed: 1, detail: &vod.Detail{Video: vs[1]},
		player: fakePlayer(true), ctx: context.Background(), swipe: &swipeQueue{list: l, idx: 1, ready: map[string]*readyVideo{}}}
	vw.paged = &swipePane{a: a, st: st, vw: vw}
	tt := ui.NewTester(vw.view, hudTestW, 720)
	settleFrames(tt)
	return vw, tt
}

func settleFrames(tt *ui.Tester) {
	for range 40 {
		tt.Advance(25 * time.Millisecond)
		tt.Frame()
	}
}

// Wherever there is a video before and after, the wheel and a touchpad go
// there, as on the swipe page: one a gesture, both ways.
func TestSwipeWindowScrolls(t *testing.T) {
	vw, tt := swipeWindow(t)
	if vw.swipe.idx != 1 || vw.paged.scroll.Y != 720 {
		t.Fatalf("opened at %d, scrolled to %v", vw.swipe.idx, vw.paged.scroll.Y)
	}
	tt.Wheel(600, 300, 0, 100)
	settleFrames(tt)
	if vw.swipe.idx != 2 || vw.video.ID != "v3" {
		t.Fatalf("a notch down went to %d (%s), want 2", vw.swipe.idx, vw.video.ID)
	}
	tt.Wheel(600, 300, 0, -100)
	settleFrames(tt)
	if vw.swipe.idx != 1 {
		t.Fatalf("a notch up went to %d, want 1", vw.swipe.idx)
	}
}

// ↑ ↓ scroll the pages along with them, and a list that shrank under the
// window leaves it playing.
func TestSwipeWindowKeysAndShrunkList(t *testing.T) {
	vw, tt := swipeWindow(t)
	tt.Key(0, ui.KeyDown)
	settleFrames(tt)
	if vw.swipe.idx != 2 || vw.paged.scroll.Y != 2*720 {
		t.Fatalf("↓ went to %d, the pages at %v", vw.swipe.idx, vw.paged.scroll.Y)
	}
	vw.swipe.list.items = nil
	tt.Move(500, 300)
	tt.Frame()
	if _, ok := tt.Find("全屏（F）"); !ok {
		t.Fatal("the window lost its video with the list")
	}
}
