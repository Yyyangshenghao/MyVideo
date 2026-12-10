package app

import (
	"testing"
	"time"

	"myvideo/internal/site"
	"myvideo/internal/vod"
)

func TestDanmakuBlocked(t *testing.T) {
	s := &danmakuPrefs{}
	for _, w := range []string{"剧透", "  ", "/^前方高能+$/", "/[/", "AD"} {
		s.addBlock(w)
	}
	if s.addBlock("剧透") || len(s.Block) != 4 {
		t.Fatalf("block words %q", s.Block)
	}
	for _, c := range []struct {
		text, user string
		want       bool
	}{
		{"不要剧透啊", "", true},
		{"前方高能", "", true},
		{"前方高能预警", "", false},
		{"看广告 ad", "", true},
		{"好看", "AD哥", true},
		{"好看", "", false},
	} {
		if got := s.blocked(c.text, c.user); got != c.want {
			t.Errorf("blocked(%q, %q) = %v", c.text, c.user, got)
		}
	}
	s.removeBlock("剧透")
	if s.blocked("剧透", "") {
		t.Error("removed word still blocks")
	}
}

func TestRepeats(t *testing.T) {
	ds := []vod.Danmaku{{At: 0, Text: "a"}, {At: time.Second, Text: "a"}, {At: 2 * time.Second, Text: "b"}, {At: 10 * time.Second, Text: "a"}}
	got := repeats(ds)
	want := []bool{false, true, false, false}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("repeats = %v, want %v", got, want)
		}
	}
}

func TestLiveMerge(t *testing.T) {
	st := &danmakuPrefs{Merge: true, Block: []string{"刷屏"}}
	d := newLiveDanmaku(st)
	now := time.Now()
	d.add(site.Danmaku{Text: "666"}, now)
	d.add(site.Danmaku{Text: "666"}, now.Add(time.Second))
	d.add(site.Danmaku{Text: "刷屏了"}, now)
	d.add(site.Danmaku{Text: "666"}, now.Add(6*time.Second))
	if len(d.flying) != 2 {
		t.Fatalf("flying %d, want 2", len(d.flying))
	}
}
