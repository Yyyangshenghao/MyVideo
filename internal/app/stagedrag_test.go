package app

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

const dragPageH = 720

// dragVOD is a platform that takes the progress reported and does nothing.
type dragVOD struct{ hudVOD }

func (dragVOD) ReportProgress(context.Context, string, string, time.Duration) error { return nil }

// dragPage is the swipe page's pages, the first a video paused at 1:00 of
// 5:00 and the second a room (which opens nothing in a test), scrolled as
// the browser's are, settling as they do.
func dragPage(t *testing.T) (*videoWindow, *swipePane, *ui.Tester) {
	v := vod.Video{ID: "v1", Title: "视频", Author: vod.Author{Name: "作者"}}
	l := &videoList{}
	l.items = []vod.Video{v, {ID: "v2", LiveRoom: "9"}}
	a := &App{}
	sw := &swipePane{a: a, h: dragPageH}
	vw := &videoWindow{app: a, st: &vodState{p: dragVOD{hudVOD{id: "douyin"}}}, key: "k", video: v, volume: 1, speed: 1,
		detail: &vod.Detail{Video: v}, player: fakePlayer(true), ctx: context.Background(), embed: sw,
		swipe: &swipeQueue{list: l, ready: map[string]*readyVideo{}}}
	sw.vw = vw
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Scroll(c.Key("swipe-scroll")).Fill().ScrollSnap(ui.SnapMandatory).TrackScroll(&sw.scroll).Scrollbars(false).Children(func() {
			ui.Row(c.Key("sp-v1")).Height(dragPageH).Shrink(0).SnapAlign(ui.Start).AlignItems(ui.Stretch).Children(func() {
				if vw.swipe.idx == 0 {
					vw.stage(c)
				}
			})
			ui.Box(c.Key("sp-v2")).Height(dragPageH).Shrink(0).SnapAlign(ui.Start)
		})
		sw.settle(c)
	}, hudTestW, dragPageH)
	tt.Frame()
	return vw, sw, tt
}

// drag presses at (x0, y0) and drags to (x1, y1) in steps, a frame each.
func drag(tt *ui.Tester, x0, y0, x1, y1 float32) {
	tt.Press(x0, y0)
	for k := float32(1); k <= 4; k++ {
		tt.Move(x0+(x1-x0)*k/4, y0+(y1-y0)*k/4)
		tt.Frame()
	}
	tt.Release(x1, y1)
	tt.Frame()
}

// A drag up the video pulls the next one in with the pointer, and let go
// far enough, plays it, as ↓ and the wheel do; the release pauses nothing.
func TestSwipeDragUp(t *testing.T) {
	vw, sw, tt := dragPage(t)
	pl := vw.player
	tt.Press(600, 500)
	tt.Move(600, 450)
	tt.Frame()
	tt.Move(600, 400)
	tt.Frame()
	if y := sw.scroll.Y; y < 90 || y > 110 {
		t.Fatalf("dragged 100 up, the page is at %v", y)
	}
	tt.Move(600, 200)
	tt.Frame()
	tt.Release(600, 200)
	tt.Frame()
	if vw.swipe.idx != 1 {
		t.Fatalf("dragged 300 up: at %d, want the next", vw.swipe.idx)
	}
	if !pl.Paused() || vw.drag.on || sw.dragging {
		t.Fatalf("the release went on as a click (paused %v), or the drag lingers", pl.Paused())
	}
}

// A short drag, or one up past the first video, goes back; a press that
// does not move still plays and pauses.
func TestSwipeDragBack(t *testing.T) {
	vw, sw, tt := dragPage(t)
	drag(tt, 600, 400, 600, 360)
	if vw.swipe.idx != 0 || sw.dragging {
		t.Fatalf("a short drag went to %d", vw.swipe.idx)
	}
	drag(tt, 600, 200, 600, 600)
	if vw.swipe.idx != 0 {
		t.Fatalf("a drag down from the first went to %d", vw.swipe.idx)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if y := sw.scroll.Y; y != 0 {
		t.Fatalf("the page rests at %v, not back at 0", y)
	}
	tt.ClickAt(600, 400)
	tt.Frame()
	if vw.player.Paused() {
		t.Fatal("a click no longer plays")
	}
}

// A drag across the video seeks it, as ← → do: the stage's width a
// stageSeekSpan's worth, on the release.
func TestSwipeDragSeeks(t *testing.T) {
	vw, _, tt := dragPage(t)
	drag(tt, 300, 400, 300+hudTestW/3, 400)
	want := time.Minute + stageSeekSpan/3
	if got := vw.player.Position(); got < want-time.Second || got > want+time.Second {
		t.Fatalf("dragged a third across: at %v, want about %v", got, want)
	}
	if vw.swipe.idx != 0 || !vw.player.Paused() {
		t.Fatal("a drag across stepped or played")
	}
	drag(tt, 1200, 400, 40, 400)
	drag(tt, 1200, 400, 40, 400)
	if got := vw.player.Position(); got != 0 {
		t.Fatalf("dragged back past the start: at %v, want 0", got)
	}
}

// A double click on the video goes full screen; two drags in quick
// succession, or a drag and a click, do not.
func TestStageDoubleClick(t *testing.T) {
	fulls := 0
	defer func(f func(*videoWindow)) { toggleStageFull = f }(toggleStageFull)
	toggleStageFull = func(*videoWindow) { fulls++ }
	vw, _, tt := dragPage(t)
	drag(tt, 300, 400, 300+hudTestW/4, 400)
	drag(tt, 300, 400, 300+hudTestW/4, 400)
	tt.ClickAt(600, 400)
	tt.Frame()
	if fulls != 0 {
		t.Fatalf("drags and a click after one went full screen %d times", fulls)
	}
	tt.Advance(time.Second)
	tt.ClickAt(600, 400)
	tt.ClickAt(600, 400)
	tt.Frame()
	if fulls != 1 {
		t.Fatalf("a double click went full screen %d times, want once", fulls)
	}
	_ = vw
}

// A click on a control over the stage, whose release the stage does not
// get, leaves no drag behind: the pointer moving after it, no button
// down, moves nothing.
func TestStageClickOnControlLeavesNoDrag(t *testing.T) {
	vw, sw, tt := dragPage(t)
	tt.Move(600, 400) // the HUD shows
	tt.Frame()
	r, ok := tt.Find("播放（空格）")
	if !ok {
		t.Fatal("no play button on the stage")
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.ClickAt(x, y)
	tt.Frame()
	for k := float32(1); k <= 4; k++ {
		tt.Move(x, y-80*k)
		tt.Frame()
	}
	if vw.drag.on || sw.dragging || sw.scroll.Y != 0 {
		t.Fatalf("no button down, yet a drag: on %v, page dragging %v at %v", vw.drag.on, sw.dragging, sw.scroll.Y)
	}
}
