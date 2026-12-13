package app

import (
	"testing"
	"time"

	"myvideo/internal/site"
)

func TestLiveDanmakuLanes(t *testing.T) {
	d := newLiveDanmaku(&danmakuPrefs{})
	now := time.Now()
	for range 4 { // the fourth finds every lane busy and is not piled on one
		d.add(site.Danmaku{Text: "x"}, now)
	}
	d.add(site.Danmaku{Text: "x"}, now.Add(danmakuScroll))
	d.place(d.flying, 3, 800, danmakuSize, danmakuScroll)
	for i, want := range []int{0, 1, 2, laneDropped, 0} {
		if got := d.flying[i].lane; got != want {
			t.Fatalf("comment %d: lane %d, want %d", i, got, want)
		}
	}
}

func TestDanmakuFollows(t *testing.T) {
	const w, s = 800, danmakuScroll
	for _, c := range []struct {
		name   string
		dt     time.Duration
		w0, w1 float32
		want   bool
	}{
		{"at once", 0, 100, 100, false},
		{"long one not yet clear of the edge", s / 10, 400, 100, false},
		{"short one clear, same width", s / 5, 100, 100, true},
		{"much longer one would catch up", s / 5, 100, 600, false},
		{"after it is gone", s, 100, 600, true},
	} {
		if got := follows(0, c.w0, c.dt, c.w1, w, s); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestPlaceScrollingKeepsLanes(t *testing.T) {
	slots := []scrollSlot{{at: 0, w: 100, lane: 2}, {at: 0, w: 100, lane: laneUnset}}
	placeScrolling(slots, 3, 800, danmakuScroll)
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
