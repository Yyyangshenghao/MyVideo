package app

import (
	"context"
	"image"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/site"
	"myvideo/internal/vod"
)

type sentMove struct {
	x, y, speed float64
	front       bool
	at          time.Time
}

// fakeSprites stands in for a player's layer in a window at 2×.
type fakeSprites struct {
	pics  map[int]*image.RGBA
	moves map[int][]sentMove
	drops int
}

func (f *fakeSprites) Scale() float64 { return 2 }
func (f *fakeSprites) SetSprite(id int, img *image.RGBA, scale float64) {
	f.pics[id] = img
}
func (f *fakeSprites) MoveSprite(id int, x, y, speed float64, front bool) {
	f.moves[id] = append(f.moves[id], sentMove{x, y, speed, front, time.Now()})
}
func (f *fakeSprites) DropSprite(id int) {
	f.drops++
	delete(f.pics, id)
	delete(f.moves, id)
}

// only is the moves of the one sprite there is.
func (f *fakeSprites) only(t *testing.T) (int, []sentMove) {
	t.Helper()
	if len(f.moves) != 1 {
		t.Fatalf("%d sprites placed, want 1", len(f.moves))
	}
	for id, m := range f.moves {
		return id, m
	}
	return 0, nil
}

// flyTest has danmaku fly over a fakeSprites, what goes to the main thread
// done by run, on the test's.
func flyTest(t *testing.T) (f *fakeSprites, run func(d time.Duration)) {
	f = &fakeSprites{pics: map[int]*image.RGBA{}, moves: map[int][]sentMove{}}
	var mu sync.Mutex
	var todo []func()
	host, main := flyHost, onMain
	flyHost = func(s *nativeSurface) spriteHost {
		if s == nil {
			return nil
		}
		return f
	}
	onMain = func(fn func()) { mu.Lock(); todo = append(todo, fn); mu.Unlock() }
	t.Cleanup(func() { flyHost, onMain = host, main })
	return f, func(d time.Duration) {
		for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
			mu.Lock()
			fns := todo
			todo = nil
			mu.Unlock()
			for _, fn := range fns {
				fn()
			}
		}
	}
}

func liveFly(d *liveDanmaku, s *nativeSurface) *ui.Tester {
	return ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		s.begin(nil)
		defer s.end()
		ui.Box(c).Fill().Children(func() { d.view(c, dmHost{app: &App{}, surf: s}) })
	}, 640, 360)
}

// Over a player's layer a danmaku is drawn once, sent off once, and then
// left to fly: the window draws nothing for it, neither as it comes nor as
// it flies, and once across it is let go of.
func TestDanmakuFlyByThemselves(t *testing.T) {
	f, run := flyTest(t)
	d := newLiveDanmaku(&danmakuPrefs{Speed: 4}) // 2 s across
	tt := liveFly(d, &nativeSurface{})
	if !d.come(site.Danmaku{Text: "这波操作太秀了", Color: 0xFFFFFF}, false) {
		t.Fatal("has the window drawn for a danmaku that flies")
	}
	if d.come(site.Danmaku{Text: "一", Color: 0xFFFFFF, Sticker: "x"}, false) {
		t.Fatal("no frame for a danmaku whose picture one asks for")
	}
	d.flying = d.flying[:1]
	run(600 * time.Millisecond)
	if tt.FramePending() {
		t.Fatal("the window goes on drawing as it flies")
	}
	id, m := f.only(t)
	if len(m) != 1 {
		t.Fatalf("moved %d times flying straight, want sent off once: %+v", len(m), m)
	}
	w := d.shaped(d.flying[0]).w
	if want := float64(640+w) / 2; m[0].speed < want-1 || m[0].speed > want+1 {
		t.Errorf("speed %v, want %v", m[0].speed, want)
	}
	if at := 640 - flyPadX - m[0].speed*m[0].at.Sub(d.flying[0].at).Seconds(); m[0].x < at-3 || m[0].x > at+3 {
		t.Errorf("set off from %v, want %v", m[0].x, at)
	}
	if pic := f.pics[id]; pic == nil || pic.Rect.Dx() != 2*(int(w+0.999)+2*flyPadX) {
		t.Errorf("picture %v for text %v wide at 2×", pic.Rect, w)
	}
	run(1700 * time.Millisecond)
	if len(f.moves) != 0 || len(d.fly.sprites) != 0 {
		t.Fatalf("%d sprites left once across", len(f.moves))
	}
}

// The pointer finds one where it has flown to, not where it was last
// looked at, and holds it there, in front, until it leaves.
func TestDanmakuFlyHeld(t *testing.T) {
	f, run := flyTest(t)
	d := newLiveDanmaku(&danmakuPrefs{})
	tt := liveFly(d, &nativeSurface{})
	d.add(site.Danmaku{Text: "这波操作太秀了", Color: 0xFFFFFF}, time.Now().Add(-3*time.Second))
	tt.Frame()
	run(100 * time.Millisecond)
	hit := d.hov.hits[0]
	d.hov.hits[0].at = hit.at.Add(-time.Second) // last looked at a second ago
	if got, want := d.hov.hits[0].now().X, hit.now().X-hit.speed; hit.speed <= 0 || got > want+1 || got < want-1 {
		t.Fatalf("found at %v a second on, want %v", got, want)
	}
	d.hov.hits[0].at = hit.at
	r := hit.now()
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	tt.Frame()
	run(50 * time.Millisecond)
	if !d.hov.on {
		t.Fatal("not held")
	}
	_, m := f.only(t)
	if last := m[len(m)-1]; last.speed != 0 || !last.front {
		t.Fatalf("held, it was put %+v, want still and in front", last)
	}
	tt.Move(5, 355)
	tt.Frame()
	tt.Frame()
	run(50 * time.Millisecond)
	_, m = f.only(t)
	if last := m[len(m)-1]; last.speed <= 0 || last.front {
		t.Fatalf("let go of, it was put %+v, want flying again", last)
	}
}

// oneVOD is a platform whose videos have one danmaku, at 1 s.
type oneVOD struct{ vod.Provider }

func (oneVOD) DanmakuSegmentLength() time.Duration { return 6 * time.Minute }
func (oneVOD) DanmakuSegment(context.Context, string, int) ([]vod.Danmaku, error) {
	return nil, nil
}

// A video's fly at the speed it plays at, stop as it pauses or waits for
// data, and go with a seek; not built any more, none is left behind.
func TestVideoDanmakuFlyWithTheVideo(t *testing.T) {
	f, run := flyTest(t)
	var base time.Duration = 2 * time.Second
	start, speed, playing, show := time.Now(), 1.0, true, true
	pos := func() time.Duration { return base + time.Duration(float64(time.Since(start))*speed) }
	set := func(s float64) { base, start, speed = pos(), time.Now(), s }
	d := newDanmakuLayer(context.Background(), oneVOD{}, "p", &danmakuPrefs{}, func(f func()) {})
	d.segs[0], d.dups[0] = []vod.Danmaku{{At: time.Second, Text: "前方高能", Color: 0xFFFFFF, Mode: 1}}, []bool{false}
	d.segs[1] = nil
	s := &nativeSurface{}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		s.begin(nil)
		defer s.end()
		ui.Box(c).Fill().Children(func() {
			if show {
				d.view(c, pos, func() bool { return playing }, dmHost{app: &App{}, surf: s})
			}
		})
	}, 640, 360)
	last := func() sentMove { _, m := f.only(t); return m[len(m)-1] }
	cross := func() float64 { return float64(640+d.texts.get("前方高能", 0xFFFFFF).w) / 8 }
	is := func(what string, times float64) {
		t.Helper()
		if v, want := last().speed, cross()*times; v < want*0.97-0.1 || v > want*1.03+0.1 {
			t.Fatalf("%s: flies at %v, want %v", what, v, want)
		}
	}
	run(350 * time.Millisecond)
	is("playing", 1)
	set(2)
	run(350 * time.Millisecond)
	is("at 2×", 2)
	set(0) // no data: the player does not say so
	run(350 * time.Millisecond)
	is("waiting for data", 0)
	set(1)
	run(350 * time.Millisecond)
	is("playing on", 1)
	set(0)
	playing = false
	tt.Frame()
	run(50 * time.Millisecond)
	is("paused", 0)
	if x := last().x + flyPadX; x*2 != float64(int(x*2)) {
		t.Errorf("paused at %v, between pixels", x)
	}
	set(1)
	playing = true
	tt.Frame()
	run(350 * time.Millisecond)
	is("played on", 1)

	base, start = 5*time.Second, time.Now()
	run(200 * time.Millisecond)
	if m := last(); m.x+flyPadX > 640-4*cross() {
		t.Fatalf("after a seek 4 s into its crossing it is at %v", m.x)
	}
	base, start = 100*time.Second, time.Now()
	run(200 * time.Millisecond)
	if len(f.moves) != 0 {
		t.Fatal("shows on after a seek past it")
	}

	base, start = 2*time.Second, time.Now()
	tt.Frame()
	run(200 * time.Millisecond)
	f.only(t)
	show = false
	tt.Frame()
	if len(f.moves) != 0 {
		t.Fatal("left over the picture, its layer not built any more")
	}
}

// A sprite's picture is what the window would paint, on nothing.
func TestDanmakuPictureAsPainted(t *testing.T) {
	if runtime.GOOS == "windows" {
		// Text on a solid ground has ClearType's colored edges there, on
		// nothing it cannot; sprites fly on macOS alone (they need a layer).
		t.Skip("text is antialiased otherwise on a solid ground")
	}
	var ts dmTexts
	st := &danmakuPrefs{}
	ts.begin(st, st.size(), st.opacity())
	bg := ui.RGB(40, 60, 80)
	for _, it := range []dmDrawn{
		{t: ts.get("这波操作太秀了 GG", 0xFF8800), alpha: st.opacity()},
		{t: ts.get("一", 0xFFFFFF), alpha: st.opacity(), mine: true},
		{t: ts.get("前方高能反应非战斗人员请撤离前方高能反应非战斗人员请撤离", 0x101010), alpha: st.opacity(), held: true},
	} {
		pic := flyPictures.draw(it, 2)
		w, h := pic.Rect.Dx()/2, pic.Rect.Dy()/2
		want := ui.Render(func(c *ui.Context) {
			ui.Box(c).Fill().Background(bg).Draw(func(p *ui.Painter, r ui.Rect) {
				drawDanmaku(p, flyPadX, flyPadY, it.t, it.alpha, it.mine, it.held, false)
			})
		}, w, h, 2)
		inked, far := 0, 0
		for y := range pic.Rect.Dy() {
			for x := range pic.Rect.Dx() {
				p, q := pic.RGBAAt(x, y), want.RGBAAt(x, y)
				if p.A > 0 {
					inked++
				}
				rest := 255 - int(p.A)
				for _, v := range [][3]int{{int(p.R), int(q.R), 40}, {int(p.G), int(q.G), 60}, {int(p.B), int(q.B), 80}} {
					if d := v[0] + v[2]*rest/255 - v[1]; d > 6 || d < -6 {
						far++
					}
				}
			}
		}
		if inked == 0 || far > inked/100 {
			t.Errorf("%d of %d inked pixels off what the window paints", far, inked)
		}
		if e := pic.RGBAAt(0, 0); e.A != 0 {
			t.Errorf("corner %v: cut off, or on a background", e)
		}
	}
}
