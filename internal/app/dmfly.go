package app

// Danmaku over a player's layer (native.go) fly as pictures of their own
// (media.Layer's sprites): each is drawn once, off the main thread, and the
// system moves it. Painted by the window as they fly, they had it build and
// draw a whole frame at each of the display's refreshes, half of what a
// playing window cost, and kept its GPU buffers from ever being let go of.
//
// Which show, their lanes, the pause, the pointer's hold: all that stays
// the layers' own (danmakuLayer.paint, liveDanmaku.paint), run some ten
// times a second without drawing the window, and shown through dmFly, which
// only corrects a sprite that is not where it should be. Where there is no
// layer (Windows, Linux, pixels), they are painted as ever.

import (
	"image"
	"image/draw"
	"math"
	"os"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	// flyEvery is how often what flies is looked at: what a danmaku gone,
	// a stall or a seek takes to show at most.
	flyEvery = 100 * time.Millisecond
	// flySlack is how far, in DIPs, a flying one may be from where the
	// player's clock has it before it is moved there: the clock, looked at
	// from outside, jitters, and a correction shows.
	flySlack = 3
	// flyPadX and flyPadY are the room a picture leaves around its text,
	// for its edge, its frame or its plate.
	flyPadX, flyPadY = 12, 8
)

// flySprites is whether danmaku fly as sprites where they can;
// MYVIDEO_DANMAKU_PAINT=1 has them painted, to compare.
var flySprites = os.Getenv("MYVIDEO_DANMAKU_PAINT") == ""

// onMain runs f on the main thread soon; tests, without a main loop, stand
// in for it.
var onMain = mygo.RunOnMain

// spriteHost is what shows sprites: a *media.Layer.
type spriteHost interface {
	Scale() float64
	SetSprite(id int, img *image.RGBA, scale float64)
	MoveSprite(id int, x, y, speed float64, front bool)
	DropSprite(id int)
}

// dmDrawn is a danmaku to show, as a layer's paint works it out: t at
// (x, y) in the layer's box, moving left at speed DIPs a second.
type dmDrawn struct {
	key         stillKey
	t           *dmText
	x, y, speed float32
	alpha       float32
	mine, held  bool
	pics        map[string]ui.ImageSource
}

// flyLook is what a sprite's picture depends on.
type flyLook struct {
	t          *dmText
	alpha      float32
	mine, held bool
	pics       int // how many of its emoji have come
	scale      float64
}

type flySprite struct {
	id    int
	seen  uint32
	look  flyLook
	drawn bool // it has a picture to show
	want  dmDrawn
	// wantAt is when want was worked out.
	wantAt time.Time
	// Where it was last put, when, and how fast it goes from there.
	placed bool
	at     time.Time
	x, y   float32
	speed  float32
	front  bool
}

// dmFly shows a danmaku layer's danmaku as sprites; its zero value shows
// none, and has them painted.
type dmFly struct {
	host    spriteHost // nil: painted
	zoom    float32
	win     *mygo.Window
	box     ui.Rect // the danmaku's box, as last drawn
	tick    func()  // looks at them again, drawing nothing in the window
	sprites map[stillKey]*flySprite
	ids     int
	gen     uint32
	items   []dmDrawn

	waking int // the wake that counts
	wakeAt time.Time
}

// flying reports whether danmaku show as sprites.
func (f *dmFly) flying() bool { return f.host != nil }

// flyHost is what shows sprites over what s presents, nil for none: its
// player's layer once it shows its picture (a var for tests: a layer is
// only made in a window).
var flyHost = func(s *nativeSurface) spriteHost {
	if flySprites && s != nil && s.player != nil && s.player.layer != nil && s.player.pictureShown() {
		return s.player.layer
	}
	return nil
}

// over has the danmaku built in this frame fly over what s presents, if its
// layer shows its picture, tick looking at them between frames.
func (f *dmFly) over(s *nativeSurface, zoom float32, tick func()) {
	host := flyHost(s)
	if host == nil {
		f.stop()
		return
	}
	f.on(host, zoom, tick)
	f.win = s.win
	s.fly = f
}

func (f *dmFly) on(host spriteHost, zoom float32, tick func()) {
	if f.host != host || f.zoom != zoom {
		f.stop()
	}
	f.host, f.zoom, f.tick = host, zoom, tick
}

// stop takes them all away; those that still show are painted.
func (f *dmFly) stop() {
	for k, s := range f.sprites {
		f.host.DropSprite(s.id)
		delete(f.sprites, k)
	}
	f.host, f.tick, f.wakeAt = nil, nil, time.Time{}
	f.waking++
}

// show has f.items, all that show at now, be the sprites there are.
func (f *dmFly) show(now time.Time) {
	f.gen++
	scale := f.host.Scale() * float64(f.zoom)
	if f.sprites == nil {
		f.sprites = map[stillKey]*flySprite{}
	}
	for _, it := range f.items {
		s := f.sprites[it.key]
		if s == nil {
			f.ids++
			s = &flySprite{id: f.ids}
			f.sprites[it.key] = s
		}
		s.seen, s.want, s.wantAt = f.gen, it, now
		look := flyLook{t: it.t, alpha: it.alpha, mine: it.mine, held: it.held, scale: scale}
		for _, e := range it.t.emotes {
			if it.pics[e.url] != nil {
				look.pics++
			}
		}
		if s.look != look {
			s.look = look
			f.draw(s, it, look)
		}
		f.move(s, now)
	}
	for k, s := range f.sprites {
		if s.seen != f.gen {
			f.host.DropSprite(s.id)
			delete(f.sprites, k)
		}
	}
	clear(f.items)
	f.items = f.items[:0]
}

// where is where s is at now, as it was last put.
func (s *flySprite) where(now time.Time) float32 {
	return s.x - s.speed*float32(now.Sub(s.at).Seconds())
}

// move puts s where it is wanted at now, unless it is about there already.
func (f *dmFly) move(s *flySprite, now time.Time) {
	if !s.drawn {
		return
	}
	w := &s.want
	x, y, slack := w.x, w.y, float32(flySlack)
	if w.speed == 0 {
		// Standing still, on whole pixels, crisp as any text.
		px := float32(s.look.scale)
		x, y, slack = round(x, px), round(y, px), 0
	}
	if off := s.where(now) - x; s.placed && s.speed == w.speed && s.y == y && s.front == w.held && off <= slack && off >= -slack {
		return
	}
	s.placed, s.at, s.x, s.y, s.speed, s.front = true, now, x, y, w.speed, w.held
	z := float64(f.zoom)
	f.host.MoveSprite(s.id, float64(x-flyPadX)*z, float64(y-flyPadY)*z, float64(w.speed)*z, w.held)
}

func round(x, scale float32) float32 {
	return float32(math.Round(float64(x*scale))) / scale
}

// draw has s's picture drawn: off the main thread, or for one with emoji
// here, their pictures being the main thread's.
func (f *dmFly) draw(s *flySprite, it dmDrawn, look flyLook) {
	host := f.host
	done := func(img *image.RGBA) {
		if f.host != host || f.sprites[it.key] != s || s.look != look {
			return // gone, or to look otherwise by now
		}
		host.SetSprite(s.id, img, look.scale/float64(f.zoom))
		s.drawn = true
		// The time it took, it flew on.
		now := time.Now()
		s.want.x -= s.want.speed * float32(now.Sub(s.wantAt).Seconds())
		s.wantAt = now
		f.move(s, now)
	}
	if look.pics > 0 {
		done(flyPictures.draw(it, look.scale))
		return
	}
	main := onMain
	flyPictures.later(func() {
		img := flyPictures.draw(it, look.scale)
		main(func() { done(img) })
	})
}

// wake has tick run after d, unless it is to run about then or sooner.
func (f *dmFly) wake(d time.Duration) {
	at := time.Now().Add(d)
	if !f.wakeAt.IsZero() && f.wakeAt.Before(at.Add(5*time.Millisecond)) {
		return
	}
	f.wakeAt = at
	f.waking++
	n, main := f.waking, onMain
	time.AfterFunc(d, func() {
		main(func() {
			if f.waking != n || f.tick == nil {
				return
			}
			f.wakeAt = time.Time{}
			if f.win != nil {
				if f.win.IsDestroyed() {
					return
				}
				if !f.win.IsVisible() || windowOccluded(f.win) {
					f.wake(time.Second) // out of sight: none is drawn until it is back
					return
				}
			}
			f.tick()
		})
	})
}

// flyPainter draws danmaku to pictures in memory, one at a time, as the
// window paints them.
type flyPainter struct {
	mu    sync.Mutex // guards what draws
	tt    *ui.Tester // the window in memory it draws in
	it    dmDrawn
	w, h  int
	scale float64

	qmu   sync.Mutex
	queue []func()
	busy  bool
}

var flyPictures flyPainter

// draw is it as a picture of scale pixels a DIP, flyPadX and flyPadY of
// room around it. The picture is the caller's.
func (p *flyPainter) draw(it dmDrawn, scale float64) *image.RGBA {
	p.mu.Lock()
	defer p.mu.Unlock()
	w, h := int(math.Ceil(float64(it.t.w)))+2*flyPadX, int(math.Ceil(float64(it.t.h)))+2*flyPadY
	p.it = it
	if p.tt == nil {
		clear := playerTheme // nothing behind them
		p.w, p.h, p.scale = 0, 0, 1
		p.tt = ui.NewTester(func(c *ui.Context) {
			c.SetTheme(clear)
			ui.Box(c).Fill().Draw(func(pt *ui.Painter, r ui.Rect) {
				it := &p.it
				drawDanmaku(pt, flyPadX, flyPadY, it.t, it.alpha, it.mine, it.held, false)
				drawEmotes(pt, flyPadX, flyPadY, it.t, it.pics)
			})
		}, 1, 1)
	}
	// As large as any so far, or much larger than this one needs: a size
	// changed for each would draw each twice.
	if w > p.w || h > p.h || w < p.w/4 {
		p.w, p.h = (w+127)/128*128, max(h, p.h)
		p.tt.SetSize(p.w, p.h)
	}
	if scale != p.scale {
		p.scale = scale
		p.tt.SetScale(float32(scale))
	}
	p.tt.Frame()
	img := p.tt.Image()
	p.it = dmDrawn{}
	px := func(d int) int { return int(math.Ceil(float64(d) * scale)) }
	out := image.NewRGBA(image.Rect(0, 0, min(px(w), img.Rect.Dx()), min(px(h), img.Rect.Dy())))
	draw.Draw(out, out.Rect, img, image.Point{}, draw.Src) // the window draws the next over img
	return out
}

// later runs f, which draws, on a goroutine of its own, after those before.
func (p *flyPainter) later(f func()) {
	p.qmu.Lock()
	defer p.qmu.Unlock()
	p.queue = append(p.queue, f)
	if p.busy {
		return
	}
	p.busy = true
	go func() {
		for {
			p.qmu.Lock()
			if len(p.queue) == 0 {
				p.busy, p.queue = false, nil
				p.qmu.Unlock()
				return
			}
			f := p.queue[0]
			p.queue = p.queue[1:]
			p.qmu.Unlock()
			f()
		}
	}()
}
