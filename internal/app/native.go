package app

// Native presentation (macOS): AVPlayerLayer draws the picture in a view
// of its own under the window's UI, instead of each frame being copied to a
// Bitmap — the copy held a BGRA pool of ~120 MB per 1080p window and woke
// the UI for every frame. The UI leaves the picture's box clear
// (nativeSurface.background) and draws the danmaku and the HUD over it.
// Adapted from MyDouyin's native.go (Apache-2.0).
//
// The picture's box fills the stage, and the layer letterboxes the picture
// in it with its own black: the hole is the whole stage (as a scroll crops
// it, in the browser's swipe page), and the window's background, and any
// background between the root and the stage, is painted around it
// (fillAround).

import (
	"log"
	"os"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// nativeVideo is whether players in windows of their own present through
// the platform's layer: only macOS has one (Windows draws Media
// Foundation's on the GPU already). MYVIDEO_PIXELS=1 turns it off, to
// compare.
var nativeVideo = runtime.GOOS == "darwin" && os.Getenv("MYVIDEO_PIXELS") == ""

// playerTheme is appTheme with no background of its own, for a player
// window's root: clear, for the picture under it to show through the hole
// the surface leaves. What the root holds is Themed anew, for the
// widgets' own backgrounds (menus, tooltips, check boxes).
var playerTheme = clearTheme(appTheme)

func clearTheme(base *ui.Theme) *ui.Theme {
	t := *base
	t.Background = ui.Color{}
	return &t
}

// nativeSurface is where a window presents its player's layer. Each frame
// begins with none; only a player whose picture was built in the frame
// keeps showing, and end hides the one shown before otherwise.
type nativeSurface struct {
	win          *mygo.Window
	player, prev *streamPlayer
	// box is the picture's box, as the last frame laid it out (the layout
	// this frame paints is not known while it builds; see fillAround).
	box ui.Rect
	// viewport, when not empty, crops the box (the browser's swipe page, a
	// scroll), its corners rounded by radius: set each frame, after begin.
	viewport ui.Rect
	radius   float32
	// off keeps the picture out of the frame: the layer sits above the
	// window's web views, and would show over a login or a check.
	off bool
	// movedAt is when the picture's box last moved or changed size.
	movedAt time.Time
	// watching counts the frames that left the picture to watch; a watch
	// another frame came after lets go.
	watching int
	// fly is the danmaku flying over the picture this frame, prevFly those
	// the frame before had (dmFly.over).
	fly, prevFly *dmFly
}

func (s *nativeSurface) begin(w *mygo.Window) {
	s.win, s.prev, s.player = w, s.player, nil
	s.prevFly, s.fly = s.fly, nil
	s.box, s.viewport, s.radius, s.off = ui.Rect{}, ui.Rect{}, 0, false
}

func (s *nativeSurface) end() {
	if p := s.prev; p != nil && p != s.player && p.layer != nil {
		p.placedAt = time.Time{} // shown again, it settles again (pictureShown)
		if s.win != nil {
			p.layer.Hide(s.win.NativeHandle())
		}
	}
	s.prev = nil
	if f := s.prevFly; f != nil && f != s.fly {
		f.stop() // built no more: a layer shows on what it was last given
	}
	s.prevFly = nil
}

// picture is p's picture in a box filling what it is given: the layer
// placed where the box paints, or p's pixels once the layer failed. quiet
// is that no clock shows over it (the controls faded out).
func (s *nativeSurface) picture(c *ui.Context, p *streamPlayer, quiet bool) ui.Element {
	if s.off && p.native {
		return ui.Box(c).Fill()
	}
	p.enableNative()
	if p.layer == nil || s.win == nil {
		return p.view(c)
	}
	p.update(c.Now())
	s.player = p
	box := ui.Box(c).Fill()
	s.box = box.Bounds()
	win, layer, zoom := s.win, p.layer, c.Zoom()
	box.Draw(func(painter *ui.Painter, r ui.Rect) {
		// The player may have ended or changed after the box was built.
		if s.player != p || p.layer != layer {
			return
		}
		clip := intersect(r, painter.Visible())
		if clip.W <= 0 || clip.H <= 0 {
			return
		}
		// MyGo paints in zoomed content coordinates; the layer is in window points.
		pts := func(r ui.Rect) ui.Rect { return ui.Rect{X: r.X * zoom, Y: r.Y * zoom, W: r.W * zoom, H: r.H * zoom} }
		coming := p.placedAt.IsZero() || !layer.VisibleIn(win.NativeHandle())
		if err := layer.PlaceIn(win.NativeHandle(), pts(r), pts(clip), false, 0, 0); err != nil {
			p.fallback(err)
			s.player = nil
			win.Invalidate()
			return
		}
		if coming { // attached or shown again: its picture comes a while after (layerSettle)
			p.placedAt = time.Now()
		}
		// The hole is where the box was the frame before (fillAround), and
		// the layer's view takes the window's new size a while after it (full
		// screen): once the box moved, frames go on until both settle (see
		// settleFor), with nothing else to wake the window while quiet.
		if !near(r, s.box) {
			s.movedAt = time.Now()
			win.Invalidate()
		}
	})
	// The layer plays on by itself: the UI wakes for the clock, for a seek
	// and until the picture is ready, not for each frame. With no clock
	// showing (quiet), it does not wake at all: watch looks at the player
	// without drawing, and wakes it for a stall or the end. Each frame draws
	// the window anew, and MyGo takes back its GPU textures between (some
	// 60 MB at 1080p, Retina).
	if !p.shownNative && layer.Ready() {
		p.shownNative = true
		log.Printf("myvideo: native picture %dx%d", p.width, p.height)
	}
	s.watching++
	wait := 500 * time.Millisecond
	switch {
	case !layer.Ready():
		wait = 16 * time.Millisecond
	case p.live.Seeking() || nearEnd(p):
		wait = 30 * time.Millisecond
	case time.Since(s.movedAt) < settleFor:
		wait = 100 * time.Millisecond
	case quiet && !p.paused:
		s.watch(p, s.watching)
		return box
	}
	c.After(wait)
	return box
}

// nearEnd is whether p, playing on demand, is within its last seconds:
// enough at 3× for the frames that tell its end.
func nearEnd(p *streamPlayer) bool {
	return p.vod && !p.paused && p.live.UntilEnd() < 3*time.Second
}

// settleFor is how long the picture's box is drawn again after it moved:
// past the window's full-screen animation.
const settleFor = 1500 * time.Millisecond

// watchEvery is how often watch looks at a quiet picture's player: under
// the second past which update takes a gap for the picture out of sight.
const watchEvery = 900 * time.Millisecond

// watch looks at p every watchEvery, on the main thread and drawing
// nothing, as long as no frame came after the one numbered n, and wakes
// the window once p stalls, fails, ends or nears its end.
func (s *nativeSurface) watch(p *streamPlayer, n int) {
	win := s.win
	time.AfterFunc(watchEvery, func() {
		mygo.RunOnMain(func() {
			if s.watching != n || s.player != p || p.closed || win.IsDestroyed() {
				return // a frame came, or the picture went
			}
			p.update(time.Now())
			if p.err != nil || p.ended || p.paused || nearEnd(p) || p.live.Seeking() {
				win.Invalidate()
				return
			}
			s.watch(p, n)
		})
	})
}

// background paints color over the window but for the hole the layer
// shows through, under the clear root (see the top of the file).
func (s *nativeSurface) background(c *ui.Context, color ui.Color) {
	ui.Box(c.Key("native-bg")).Absolute().Top(0).Left(0).Right(0).Bottom(0).ZIndex(-1).IgnoreInput(true).
		Draw(func(painter *ui.Painter, r ui.Rect) { s.fillAround(painter, r, color) })
}

// fillAround paints r with color but for the picture's box as the viewport
// crops it, the viewport's rounded corners painted over it. The rects are
// the last frame's (Element.Bounds): while the box moves (a swipe), the hole
// trails it by a frame.
func (s *nativeSurface) fillAround(painter *ui.Painter, r ui.Rect, color ui.Color) {
	if s.player == nil || s.player.layer == nil || s.box.W <= 0 || s.box.H <= 0 {
		painter.Fill(r, color, 0)
		return
	}
	hole := intersect(s.box, r)
	view := hole
	if s.viewport.W > 0 && s.viewport.H > 0 {
		view = s.viewport
		hole = intersect(hole, view)
	}
	if hole.W <= 0 || hole.H <= 0 {
		painter.Fill(r, color, 0)
		return
	}
	for _, f := range []ui.Rect{
		{X: r.X, Y: r.Y, W: r.W, H: hole.Y - r.Y},
		{X: r.X, Y: hole.Y + hole.H, W: r.W, H: r.Y + r.H - hole.Y - hole.H},
		{X: r.X, Y: hole.Y, W: hole.X - r.X, H: hole.H},
		{X: hole.X + hole.W, Y: hole.Y, W: r.X + r.W - hole.X - hole.W, H: hole.H},
	} {
		if f.W > 0 && f.H > 0 {
			painter.Fill(f, color, 0)
		}
	}
	rad := min(s.radius, view.W/2, view.H/2)
	if rad <= 0 {
		return
	}
	// The viewport's corners: what its rounded clip leaves out of the hole.
	painter.Clip(hole, 0, func() {
		for _, k := range [][4]float32{{view.X, view.Y, 1, 1}, {view.X + view.W, view.Y, -1, 1}, {view.X, view.Y + view.H, 1, -1}, {view.X + view.W, view.Y + view.H, -1, -1}} {
			x, y, sx, sy := k[0], k[1], k[2], k[3]
			var path ui.Path
			path.MoveTo(x, y).LineTo(x+sx*rad, y).CubeTo(x+sx*rad*0.447715, y, x, y+sy*rad*0.447715, x, y+sy*rad).Close()
			painter.FillPath(&path, color)
		}
	})
}

func intersect(a, b ui.Rect) ui.Rect {
	x, y := max(a.X, b.X), max(a.Y, b.Y)
	return ui.Rect{X: x, Y: y, W: max(0, min(a.X+a.W, b.X+b.W)-x), H: max(0, min(a.Y+a.H, b.Y+b.H)-y)}
}

// enableNative makes p's layer, the first time p shows.
func (p *streamPlayer) enableNative() {
	if !p.native || p.layer != nil || p.closed {
		return
	}
	var err error
	p.layer, err = p.live.NewLayer()
	if p.layer != nil {
		devAdd(devLayers, 1)
	}
	if err != nil {
		p.fallback(err)
	}
}

// fallback has p show its pixels after all, the layer being unavailable.
func (p *streamPlayer) fallback(reason error) {
	log.Printf("myvideo: native video unavailable, using pixels: %v", reason)
	if p.layer != nil {
		p.layer.Close()
		p.layer = nil
		devAdd(devLayers, -1)
	}
	p.native = false
	if err := p.live.UsePixels(); err != nil {
		p.err = err
		return
	}
	p.waitFrom = time.Now()
}

// near is whether a and b are the same box, to a fraction of a DIP.
func near(a, b ui.Rect) bool {
	d := func(x, y float32) bool { return x-y < 0.5 && y-x < 0.5 }
	return d(a.X, b.X) && d(a.Y, b.Y) && d(a.W, b.W) && d(a.H, b.H)
}
