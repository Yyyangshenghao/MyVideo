package app

import (
	"testing"
	"time"

	"myvideo/internal/site"
)

func TestLiveDanmakuLanes(t *testing.T) {
	d := newLiveDanmaku(&danmakuPrefs{})
	now := time.Now()
	for i := range 3 {
		d.add(site.Danmaku{Text: "x"}, now)
		if got := d.flying[i].lane; got != i {
			t.Fatalf("comment %d at once: lane %d, want %d", i, got, i)
		}
	}
	d.add(site.Danmaku{Text: "x"}, now.Add(danmakuScroll))
	if got := d.flying[3].lane; got != 0 {
		t.Fatalf("after the first lane cleared: lane %d, want 0", got)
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
