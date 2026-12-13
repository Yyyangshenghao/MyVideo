package app

import (
	"testing"
	"time"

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
