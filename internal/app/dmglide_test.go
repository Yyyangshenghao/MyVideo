package app

import (
	"bytes"
	"image"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

const dmSample = "弹幕 Hello 666 太秀了"

// dmDraw is how dmShot draws: drawDanmaku, moving or not, or, plain, the
// text alone, as danmaku were drawn before they glided.
type dmDraw struct {
	moving, plain, mine bool
}

// dmShot draws dmSample at (x, y) over a dark and a light half at scale
// device pixels a DIP, gliding as on a GPU.
func dmShot(st *danmakuPrefs, scale, x, y float32, color uint32, how dmDraw) *image.RGBA {
	dmGlidesAlways = true // the Tester draws in memory
	defer func() { dmGlidesAlways = false }()
	var texts dmTexts
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{W: r.W / 2, H: r.H}, ui.RGB(40, 60, 90), 0)
			p.Fill(ui.Rect{X: r.W / 2, W: r.W / 2, H: r.H}, ui.RGB(235, 225, 200), 0)
			texts.begin(st, st.size(), st.opacity())
			t := texts.get(dmSample, color)
			if how.plain {
				p.TextLayout(t.layout, x, y, ui.Color{})
			} else {
				drawDanmaku(p, x, y, t, st.opacity(), how.mine, false, how.moving)
			}
		})
	}, 640, 120)
	tt.SetScale(scale)
	tt.Frame()
	return tt.Image()
}

var (
	dmMoving = dmDraw{moving: true}
	dmStill  = dmDraw{}
	dmPlain  = dmDraw{plain: true}
)

// On a whole pixel, a danmaku moving draws exactly as text drawn there: in
// the same place, its outline and shadow whole, at the same opacity, in
// every 描边类型, size, color and display scale, fractional ones too.
func TestDanmakuOnPixelDrawsAsText(t *testing.T) {
	for _, edge := range []float64{edgeStroke, edgeHeavy, edgeShadow} {
		for _, size := range []float64{0.5, 1, 2} {
			for _, scale := range []float32{1, 1.25, 1.5, 1.75, 2} {
				for _, color := range []uint32{0xFFFFFF, 0x101010, 0xFFE040} {
					st := &danmakuPrefs{Edge: edge, Scale: size, Opacity: 0.8}
					// Straddling the halves; 4 DIPs is a whole number of
					// pixels at each scale. y need not be: text puts it on one.
					x, y := float32(152), float32(20.3)
					if !bytes.Equal(dmShot(st, scale, x, y, color, dmMoving).Pix, dmShot(st, scale, x, y, color, dmPlain).Pix) {
						t.Errorf("edge %v size %v scale %v color %06x: draws other than text on the same pixel", edge, size, scale, color)
					}
				}
			}
		}
	}
}

// Standing still (held, paused, at the top or bottom), a danmaku draws as
// text does, on whole pixels, crisp, wherever x falls.
func TestDanmakuStillDrawsAsText(t *testing.T) {
	st := &danmakuPrefs{}
	for _, scale := range []float32{1, 1.75, 2} {
		x := float32(20.37)
		if !bytes.Equal(dmShot(st, scale, x, 10.3, 0xFFFFFF, dmStill).Pix, dmShot(st, scale, x, 10.3, 0xFFFFFF, dmPlain).Pix) {
			t.Errorf("scale %v: standing still between pixels, it draws other than text", scale)
		}
	}
}

// Between pixels, a danmaku moving glides: moved by a tenth of a device
// pixel, under the steps any text stack places glyphs at, it draws
// otherwise, as text drawn at x does not, and it still draws.
func TestDanmakuGlidesBetweenPixels(t *testing.T) {
	st := &danmakuPrefs{}
	scale := float32(2)
	step := 0.1 / scale
	a := dmShot(st, scale, 20, 10, 0xFFFFFF, dmMoving)
	if bytes.Equal(a.Pix, dmShot(st, scale, 20+step, 10, 0xFFFFFF, dmMoving).Pix) {
		t.Error("moved a tenth of a pixel, it drew the same: it steps whole pixels")
	}
	// Windows' text stack places glyphs between pixels itself.
	if runtime.GOOS != "windows" && !bytes.Equal(dmShot(st, scale, 20, 10, 0xFFFFFF, dmPlain).Pix, dmShot(st, scale, 20+step, 10, 0xFFFFFF, dmPlain).Pix) {
		t.Error("text drawn at x glides too here: the check above proves nothing")
	}
	if bytes.Equal(a.Pix, dmShot(st, scale, -2000, 10, 0xFFFFFF, dmMoving).Pix) {
		t.Error("drew nothing")
	}
}

// The frame of one's own glides with its text, not stepping whole pixels
// while the text glides inside it: the rows of the frame's top edge, above
// the text, change as it moves a tenth of a pixel.
func TestDanmakuMineFrameGlides(t *testing.T) {
	st := &danmakuPrefs{}
	const scale, y = 2, 20
	mine := dmDraw{moving: true, mine: true}
	a := dmShot(st, scale, 20, y, 0xFFFFFF, mine)
	b := dmShot(st, scale, 20.05, y, 0xFFFFFF, mine)
	// The frame's top edge is 1.5 wide around y-2; the text's ink is below y.
	top, bottom := int((y-3.5)*scale), int((y-0.5)*scale)
	rows := func(img *image.RGBA) []byte { return img.Pix[top*img.Stride : bottom*img.Stride] }
	if bytes.Equal(rows(a), rows(b)) {
		t.Fatal("the frame stepped whole pixels while its text glided")
	}
	if bytes.Equal(rows(a), rows(dmShot(st, scale, 20, y, 0xFFFFFF, dmMoving))) {
		t.Fatal("no frame drawn: the rows checked hold none")
	}
}

// Moved half way between pixels, it draws between the two it falls
// between: as much ink in sum as on either, not blurred away or doubled.
func TestDanmakuBetweenPixelsKeepsInk(t *testing.T) {
	ink := func(img *image.RGBA) int {
		n := 0
		for row := 0; row < img.Rect.Dy(); row++ { // the dark left half: the white text's ink
			for col := 0; col < img.Rect.Dx()/2; col++ {
				if v := img.Pix[row*img.Stride+col*4]; v > 128 {
					n += int(v)
				}
			}
		}
		return n
	}
	st := &danmakuPrefs{}
	on := ink(dmShot(st, 2, 20, 10, 0xFFFFFF, dmMoving))
	half := ink(dmShot(st, 2, 20.25, 10, 0xFFFFFF, dmMoving))
	if on == 0 {
		t.Fatal("no ink")
	}
	if d := float64(half-on) / float64(on); d < -0.25 || d > 0.25 {
		t.Fatalf("ink %d between pixels, %d on one: %+.0f%%", half, on, d*100)
	}
}

// Where the frame draws in memory, without a GPU, gliding would cost each
// frame some 30 times as much: danmaku moving step whole pixels there, as
// text does, drawn as text is.
func TestDanmakuStepsInMemory(t *testing.T) {
	st := &danmakuPrefs{}
	var texts dmTexts
	shot := func(x float32, plain bool) []byte {
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(appTheme)
			ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(r, ui.RGB(40, 60, 90), 0)
				texts.begin(st, st.size(), st.opacity())
				tx := texts.get(dmSample, 0xFFFFFF)
				if plain {
					p.TextLayout(tx.layout, x, 10, ui.Color{})
				} else {
					drawDanmaku(p, x, 10, tx, st.opacity(), false, false, true)
				}
			})
		}, 300, 60)
		tt.SetScale(2)
		tt.Frame()
		return tt.Image().Pix
	}
	if !bytes.Equal(shot(20.05, false), shot(20.05, true)) {
		t.Fatal("drawn in memory, a danmaku draws other than text at its x")
	}
}

// A paused video's danmaku stand still on whole pixels, crisp, drawn as
// text is; playing, they glide.
func TestVideoDanmakuStillWhenPaused(t *testing.T) {
	defer func() { dmGlidesAlways = false }()
	shot := func(playing, glide bool) []byte {
		dmGlidesAlways = glide
		d := newDanmakuLayer(t.Context(), segVOD{}, "p", &danmakuPrefs{}, func(f func()) { f() })
		d.segs[0] = []vod.Danmaku{{At: time.Second, Mode: 1, Text: dmSample, Color: 0xFFFFFF}}
		d.dups[0] = repeats(d.segs[0])
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(appTheme)
			ui.Box(c).Fill().Background(ui.RGB(40, 60, 90)).Children(func() {
				// Where its x falls between pixels.
				d.view(c, func() time.Duration { return 3*time.Second + 7*time.Millisecond }, func() bool { return playing }, dmHost{})
			})
		}, 641, 120)
		tt.SetScale(2)
		tt.Frame()
		return tt.Image().Pix
	}
	if !bytes.Equal(shot(false, true), shot(false, false)) {
		t.Error("paused, it is drawn between pixels: it should stand on whole ones, crisp")
	}
	if bytes.Equal(shot(true, true), shot(true, false)) { // so it draws, too
		t.Error("playing, it is drawn on whole pixels: it should glide")
	}
}
