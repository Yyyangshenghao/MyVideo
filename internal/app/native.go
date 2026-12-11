package app

// Native presentation (macOS): AVPlayerLayer draws the picture in a view
// of its own under the window's UI, instead of each frame being copied to a
// Bitmap — the copy held a BGRA pool of ~120 MB per 1080p window and woke
// the UI for every frame. The UI leaves the picture's box clear
// (nativeSurface.background) and draws the danmaku and the HUD over it.
// Adapted from MyDouyin's native.go (Apache-2.0).
//
// The picture's box fills the stage, and the layer letterboxes the picture
// in it with its own black: the hole is the whole stage, and all that is
// outside it (a video's side panel) paints its own background. So the
// window's background is painted only while no layer shows.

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
// the surface leaves. What the root holds is Themed with appTheme, for the
// widgets' own backgrounds (menus, tooltips, check boxes).
var playerTheme = func() *ui.Theme {
	t := *appTheme
	t.Background = ui.Color{}
	return &t
}()

// nativeSurface is where a window presents its player's layer. Each frame
// begins with none; only a player whose picture was built in the frame
// keeps showing, and end hides the one shown before otherwise.
type nativeSurface struct {
	win          *mygo.Window
	player, prev *streamPlayer
}

func (s *nativeSurface) begin(w *mygo.Window) {
	s.win, s.prev, s.player = w, s.player, nil
}

func (s *nativeSurface) end() {
	if p := s.prev; p != nil && p != s.player && p.layer != nil && s.win != nil {
		p.layer.Hide(s.win.NativeHandle())
	}
	s.prev = nil
}

// picture is p's picture in a box filling what it is given: the layer
// placed where the box paints, or p's pixels once the layer failed.
func (s *nativeSurface) picture(c *ui.Context, p *streamPlayer) ui.Element {
	p.enableNative()
	if p.layer == nil || s.win == nil {
		return p.view(c)
	}
	p.update(c.Now())
	s.player = p
	box := ui.Box(c).Fill()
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
		if err := layer.PlaceIn(win.NativeHandle(), pts(r), pts(clip), false, 0, 0); err != nil {
			p.fallback(err)
			s.player = nil
			win.Invalidate()
		}
	})
	// The layer plays on by itself: the UI wakes for the clock, for a seek
	// and until the picture is ready, not for each frame.
	if !p.shownNative && layer.Ready() {
		p.shownNative = true
		log.Printf("myvideo: native picture %dx%d", p.width, p.height)
	}
	wait := 500 * time.Millisecond
	switch {
	case !layer.Ready():
		wait = 16 * time.Millisecond
	case p.live.Seeking() || p.vod && !p.paused && p.live.UntilEnd() < time.Second:
		wait = 30 * time.Millisecond
	}
	c.After(wait)
	return box
}

// background paints color over the window while no layer shows: one
// showing fills its box, under the clear root (see the top of the file).
func (s *nativeSurface) background(c *ui.Context, color ui.Color) {
	ui.Box(c.Key("native-bg")).Absolute().Top(0).Left(0).Right(0).Bottom(0).ZIndex(-1).IgnoreInput(true).
		Draw(func(painter *ui.Painter, r ui.Rect) {
			if s.player == nil || s.player.layer == nil {
				painter.Fill(r, color, 0)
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
