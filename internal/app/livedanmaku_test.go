package app

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myvideo/internal/site"
)

func TestLiveDanmakuLanes(t *testing.T) {
	d := newLiveDanmaku(&danmakuPrefs{})
	now := time.Now()
	for range 4 { // the fourth waits for the first lane to clear
		d.add(site.Danmaku{Text: "x"}, now)
	}
	d.add(site.Danmaku{Text: "x"}, now.Add(danmakuScroll))
	d.texts.begin(d.style, danmakuSize, 1)
	d.place(d.flying, 3, 800, danmakuScroll)
	for i, want := range []int{0, 1, 2, 0, 0} {
		if got := d.flying[i].lane; got != want {
			t.Fatalf("comment %d: lane %d, want %d", i, got, want)
		}
	}
	if w := d.flying[3].wait; w <= 0 || w > danmakuWait(danmakuScroll) {
		t.Fatalf("the fourth waits %v, want a moment", w)
	}
	if w := d.flying[4].wait; w != 0 {
		t.Fatalf("one after the lane cleared waits %v", w)
	}
}

// With every lane busy longer than danmakuWait, a comment is dropped rather
// than piled on another.
func TestPlaceScrollingDrops(t *testing.T) {
	slots := make([]scrollSlot, 3)
	for i := range slots {
		slots[i] = scrollSlot{w: 400, lane: laneUnset} // long: its lane clears after a third of its crossing
	}
	placeScrolling(slots, 2, 800, danmakuScroll, 0)
	if slots[0].lane != 0 || slots[1].lane != 1 || slots[2].lane != laneDropped {
		t.Fatalf("lanes %d %d %d, want 0 1 dropped", slots[0].lane, slots[1].lane, slots[2].lane)
	}
}

func TestDanmakuClearAt(t *testing.T) {
	const w, s = 800, danmakuScroll
	for _, c := range []struct {
		name   string
		w0, w1 float32
		want   time.Duration // after the first set off
	}{
		// The first must move its width and the gap clear of the edge.
		{"same width", 100, 100, s * (100 + danmakuGap) / 900},
		// The second, longer and so faster, must not catch the first up.
		{"much longer second", 100, 600, s * 600 / 1400},
	} {
		got := clearAt(&scrollSlot{start: time.Second, w: c.w0}, c.w1, w, s) - time.Second
		if d := got - c.want; d < -time.Millisecond || d > time.Millisecond {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestPlaceScrollingKeepsLanes(t *testing.T) {
	slots := []scrollSlot{{at: 0, w: 100, lane: 2}, {at: 0, w: 100, lane: laneUnset}}
	placeScrolling(slots, 3, 800, danmakuScroll, 0)
	if slots[0].lane != 2 || slots[1].lane != 0 {
		t.Fatalf("lanes %d, %d; want 2 kept and 0", slots[0].lane, slots[1].lane)
	}
}

func TestLiveDanmakuCap(t *testing.T) {
	d := newLiveDanmaku(&danmakuPrefs{})
	now := time.Now()
	for i := range liveDanmakuMax + 10 {
		d.add(site.Danmaku{Text: string(rune('a' + i%26))}, now)
	}
	if len(d.flying) != liveDanmakuMax {
		t.Fatalf("%d in flight, want %d", len(d.flying), liveDanmakuMax)
	}
}

// A busy room past liveDanmakuMax must not cut off those already crossing
// the picture halfway: the newcomer, or one not yet on screen, gives way.
func TestLiveDanmakuCapKeepsThoseOnScreen(t *testing.T) {
	d := newLiveDanmaku(&danmakuPrefs{})
	now := time.Now()
	for i := range liveDanmakuMax {
		d.add(site.Danmaku{Text: fmt.Sprint("on screen ", i)}, now)
		d.flying[i].lane = i // as paint placed it, crossing now
	}
	first := d.flying[0].id
	d.add(site.Danmaku{Text: "late"}, now.Add(time.Second))
	if d.flying[0].id != first || len(d.flying) != liveDanmakuMax {
		t.Fatalf("one on screen was cut off for a newcomer")
	}
	d.flying[5].lane = laneUnset // not yet on screen: it gives way
	d.add(site.Danmaku{Text: "later"}, now.Add(time.Second))
	if d.flying[0].id != first || d.flying[len(d.flying)-1].Text != "later" {
		t.Fatalf("the one not yet on screen did not give way")
	}
	d.addMine("mine", nil, now.Add(time.Second)) // one's own always flies
	if d.flying[len(d.flying)-1].Text != "mine" || len(d.flying) != liveDanmakuMax {
		t.Fatalf("one's own was left out")
	}
}

// One dropped for want of a lane is let go of at once, not kept taking up
// room in flight until its time is up.
func TestLiveDanmakuPrunesDropped(t *testing.T) {
	d := newLiveDanmaku(&danmakuPrefs{})
	now := time.Now()
	d.add(site.Danmaku{Text: "x"}, now)
	d.flying[0].lane = laneDropped
	d.prune(now)
	if len(d.flying) != 0 {
		t.Fatalf("a dropped one is still in flight")
	}
}

type frameAsks struct {
	gpu     bool
	display bool
	rate    float32
}

func (f *frameAsks) AnimationFrame()                { f.display = true }
func (f *frameAsks) AnimationFrameRate(fps float32) { f.rate = fps }
func (f *frameAsks) Accelerated() bool              { return f.gpu }

// On a GPU, flying danmaku are drawn at each of the display's refreshes,
// not capped at 60 a second, at which they judder across a 120 Hz display;
// drawn in memory, where each frame costs the CPU, at 60.
func TestDanmakuDrawnAtDisplayRate(t *testing.T) {
	gpu := frameAsks{gpu: true}
	askDanmakuFrame(&gpu)
	if !gpu.display || gpu.rate != 0 {
		t.Fatalf("on a GPU, asked for frames at %v a second, want the display's", gpu.rate)
	}
	var mem frameAsks
	askDanmakuFrame(&mem)
	if mem.display || mem.rate != dmMemoryFrameRate {
		t.Fatalf("in memory, asked for the display's frames %v, at %v a second; want %v", mem.display, mem.rate, dmMemoryFrameRate)
	}
}

// One's own, sent past liveDanmakuMax, takes the place of the oldest but
// the one held under the pointer, which stays, its bar still on it.
func TestLiveDanmakuMineKeepsHeld(t *testing.T) {
	d := newLiveDanmaku(&danmakuPrefs{})
	now := time.Now()
	for i := range liveDanmakuMax {
		d.add(site.Danmaku{Text: fmt.Sprint("on screen ", i)}, now)
		d.flying[i].lane = i
	}
	held, next := d.flying[0].id, d.flying[1].id
	d.hov.on, d.hov.held = true, stillKey{-1, held}
	d.addMine("mine", nil, now)
	if d.flying[0].id != held {
		t.Fatal("the one held was let go of for one's own")
	}
	if slices.ContainsFunc(d.flying, func(f flyingDanmaku) bool { return f.id == next }) {
		t.Fatal("the oldest but the one held stayed: nothing made room")
	}
}

// Even when all in flight are one's own but the one held, the one held
// stays: the oldest of one's own makes room.
func TestLiveDanmakuMineKeepsHeldAmongMine(t *testing.T) {
	d := newLiveDanmaku(&danmakuPrefs{})
	now := time.Now()
	d.add(site.Danmaku{Text: "held"}, now)
	for i := range liveDanmakuMax - 1 {
		d.addMine(fmt.Sprint("mine ", i), nil, now)
	}
	for i := range d.flying {
		d.flying[i].lane = i
	}
	held := d.flying[0].id
	d.hov.on, d.hov.held = true, stillKey{-1, held}
	d.addMine("one more", nil, now)
	if d.flying[0].id != held || len(d.flying) != liveDanmakuMax || d.flying[len(d.flying)-1].Text != "one more" {
		t.Fatal("the one held was let go of, or one's own left out")
	}
}

// Danmaku keep clear of the HUD's top bar, so clicking its title or
// buttons never catches a comment; every lane still fits in the picture.
func TestDanmakuLanesClearHUDTop(t *testing.T) {
	r := ui.Rect{X: 0, Y: 10, W: 800, H: 450}
	for _, st := range []*danmakuPrefs{{}, {Area: 1}, {Area: 1, Scale: 1.5}} {
		lanes := st.lanes(r.H)
		if y := st.laneY(r, 0, lanes); y < r.Y+danmakuTop {
			t.Fatalf("%+v: lane 0 at %v, inside the top %v", st, y-r.Y, danmakuTop)
		}
		if end := st.laneY(r, lanes-1, lanes) + st.lane(); end > r.Y+r.H {
			t.Fatalf("%+v: %d lanes end at %v, past %v", st, lanes, end-r.Y, r.H)
		}
	}
}
