package app

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/site"
	"myvideo/internal/vod"
)

// segVOD serves danmaku segments of six minutes.
type segVOD struct{ vod.Provider }

func (segVOD) DanmakuSegmentLength() time.Duration { return 6 * time.Minute }

var dmWords = []string{"哈哈哈哈哈", "前方高能", "这波操作太秀了", "awsl", "666666", "名场面打卡", "泪目了家人们", "下次一定", "妙啊", "Hello 弹幕 test", "爷青回", "第一次见这么离谱的"}

// denseStyle is a busy room's settings: every lane full, some words
// blocked, one by a regular expression, and the heavy edge.
func denseStyle() *danmakuPrefs {
	return &danmakuPrefs{Edge: edgeHeavy, Block: []string{"剧透", "广告", "/^[0-9]{8,}$/", "加群", "代刷"}, Merge: true}
}

// BenchmarkVideoDanmakuFrame draws frames of a video with some 300
// danmaku in flight.
func BenchmarkVideoDanmakuFrame(b *testing.B) {
	rng := rand.New(rand.NewPCG(1, 2))
	var ds []vod.Danmaku
	for i := range 3000 {
		ds = append(ds, vod.Danmaku{At: time.Duration(i) * 40 * time.Millisecond, Mode: 1, Color: []uint32{0xFFFFFF, 0xFFE040, 0x66CCFF}[rng.IntN(3)],
			Text: fmt.Sprintf("%s %d", dmWords[rng.IntN(len(dmWords))], i%97)})
	}
	d := newDanmakuLayer(b.Context(), segVOD{}, "p", denseStyle(), func(f func()) { f() })
	d.segs[0], d.dups[0] = ds, repeats(ds)
	pos := 60 * time.Second
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Box(c).Fill().Children(func() { d.view(c, func() time.Duration { return pos }, func() bool { return true }, dmHost{}) })
	}, 1280, 720)
	tt.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	drawn := 0
	for range b.N {
		pos += 16 * time.Millisecond
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		drawn += len(d.hov.hits)
	}
	b.ReportMetric(float64(drawn)/float64(b.N), "drawn/frame")
}

// BenchmarkLiveDanmakuFrame draws frames of a live room's 120 in flight.
func BenchmarkLiveDanmakuFrame(b *testing.B) {
	rng := rand.New(rand.NewPCG(1, 2))
	d := newLiveDanmaku(denseStyle())
	now := time.Now()
	for i := range liveDanmakuMax {
		d.add(site.Danmaku{User: fmt.Sprint("u", i), Text: fmt.Sprintf("%s %d", dmWords[rng.IntN(len(dmWords))], i), Color: 0xFFFFFF},
			now.Add(-time.Duration(i)*50*time.Millisecond))
	}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Box(c).Fill().Children(func() { d.view(c, dmHost{}) })
	}, 1280, 720)
	tt.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	drawn, last := 0, time.Now()
	for range b.N {
		// The tester's clock keeps to the wall's, which the chat's times are on.
		now := time.Now()
		tt.Advance(now.Sub(last))
		last = now
		tt.Frame()
		drawn += len(d.hov.hits)
	}
	b.ReportMetric(float64(drawn)/float64(b.N), "drawn/frame")
}

// hitTexts are the texts of the danmaku the last frame drew.
func hitTexts(h *dmHover) []string {
	var out []string
	for _, x := range h.hits {
		out = append(out, x.text)
	}
	return out
}

// A block word added while a video plays hides its danmaku at once,
// though whether each shows is worked out once (shownIn).
func TestVideoDanmakuBlockAfterShown(t *testing.T) {
	st := &danmakuPrefs{}
	d := newDanmakuLayer(t.Context(), segVOD{}, "p", st, func(f func()) { f() })
	d.segs[0] = []vod.Danmaku{{At: time.Second, Mode: 1, Text: "剧透来了"}, {At: time.Second, Mode: 5, Text: "前方高能"}}
	d.dups[0] = repeats(d.segs[0])
	pos := 2 * time.Second
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Box(c).Fill().Children(func() { d.view(c, func() time.Duration { return pos }, func() bool { return true }, dmHost{}) })
	}, 640, 360)
	tt.Frame()
	if got := hitTexts(&d.hov); len(got) != 2 {
		t.Fatalf("drew %q, want both", got)
	}
	st.addBlock("剧透")
	pos += 16 * time.Millisecond
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	if got := hitTexts(&d.hov); len(got) != 1 || got[0] != "前方高能" {
		t.Fatalf("drew %q after blocking 剧透, want 前方高能 alone", got)
	}
}

// One sent from here goes into its segment with the marks of 合并重复弹幕
// following the danmaku they are of.
func TestDanmakuAddKeepsRepeats(t *testing.T) {
	d := newDanmakuLayer(t.Context(), segVOD{}, "p", &danmakuPrefs{}, func(f func()) { f() })
	d.segs[0] = []vod.Danmaku{{At: time.Second, Text: "x"}, {At: 3 * time.Second, Text: "x"}}
	d.dups[0] = repeats(d.segs[0])
	d.add(vod.Danmaku{At: 2 * time.Second, Text: "y"})
	if want := []bool{false, false, true}; !slices.Equal(d.dups[0], want) {
		t.Fatalf("repeats %v, want %v", d.dups[0], want)
	}
}

// A change of style shapes the danmaku again; the same style reuses them.
func TestDanmakuTextsRestyle(t *testing.T) {
	var ts dmTexts
	st := &danmakuPrefs{}
	ts.begin(st, 25, 1)
	small := ts.get("弹幕", 0xFFFFFF)
	ts.begin(st, 25, 1)
	if ts.get("弹幕", 0xFFFFFF) != small {
		t.Fatal("shaped again in the same style")
	}
	ts.begin(st, 50, 1)
	if big := ts.get("弹幕", 0xFFFFFF); big == small || big.w <= small.w {
		t.Fatalf("width %v at 50, %v at 25: want shaped again, wider", big.w, small.w)
	}
}

// In a live room, a block word added hides those already flying.
func TestLiveDanmakuBlockAfterCame(t *testing.T) {
	st := &danmakuPrefs{}
	d := newLiveDanmaku(st)
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Box(c).Fill().Children(func() { d.view(c, dmHost{}) })
	}, 640, 360)
	d.add(site.Danmaku{Text: "剧透来了"}, tt.Now().Add(-time.Second))
	tt.Frame()
	if len(d.hov.hits) != 1 {
		t.Fatalf("drew %q, want 剧透来了", hitTexts(&d.hov))
	}
	st.addBlock("剧透")
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	if len(d.hov.hits) != 0 {
		t.Fatalf("drew %q after blocking 剧透", hitTexts(&d.hov))
	}
}

// Playing through a gap with none flying, the layer asks for no frames
// but wakes in time for the next comment, as nothing else may wake the
// window, and flies it.
func TestVideoDanmakuWakesAfterGap(t *testing.T) {
	d := newDanmakuLayer(t.Context(), segVOD{}, "p", &danmakuPrefs{}, func(f func()) { f() })
	d.segs[0] = []vod.Danmaku{{At: 20 * time.Second, Mode: 1, Text: "终于来了"}}
	d.dups[0] = repeats(d.segs[0])
	cur := 10 * time.Second // the video plays on with the clock
	pos := func() time.Duration { return cur }
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Box(c).Fill().Children(func() { d.view(c, pos, func() bool { return true }, dmHost{}) })
	}, 640, 360)
	tt.Frame()
	if len(d.hov.hits) != 0 {
		t.Fatal("drew a comment 10 s early")
	}
	frames := 0
	for i := 0; i < 400 && len(d.hov.hits) == 0; i++ {
		// Frames only as the layer asks for them: no build does.
		tt.Advance(50 * time.Millisecond)
		cur += 50 * time.Millisecond
		if tt.FramePending() {
			tt.Frame()
			frames++
		}
	}
	if frames > 40 {
		t.Errorf("%d frames through a 10 s gap with none flying, want a few", frames)
	}
	if len(d.hov.hits) == 0 {
		t.Fatal("the comment never flew: no frame woke the layer")
	}
	if got := cur; got < 20*time.Second || got > 21*time.Second {
		t.Fatalf("it first flew at %v, want soon after 20 s", got)
	}
}

// Paused without the view built again, the layer asks for no more frames.
func TestVideoDanmakuStopsWhenPaused(t *testing.T) {
	d := newDanmakuLayer(t.Context(), segVOD{}, "p", &danmakuPrefs{}, func(f func()) { f() })
	d.segs[0] = []vod.Danmaku{{At: time.Second, Mode: 1, Text: "飞着呢"}}
	d.dups[0] = repeats(d.segs[0])
	playing := true
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Box(c).Fill().Children(func() {
			d.view(c, func() time.Duration { return 2 * time.Second }, func() bool { return playing }, dmHost{})
		})
	}, 640, 360)
	tt.Frame()
	tt.Advance(20 * time.Millisecond)
	if !tt.FramePending() {
		t.Fatal("no frame asked for while one flies")
	}
	playing = false
	tt.Frame()
	tt.Advance(20 * time.Millisecond)
	if tt.FramePending() {
		t.Fatal("frames still asked for once paused")
	}
}
