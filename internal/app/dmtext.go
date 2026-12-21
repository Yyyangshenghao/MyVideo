package app

// Danmaku drawn each frame cost what their text costs to draw: shaped
// once, as it first shows, in the style it shows in, and from then on its
// glyphs only placed (Painter.TextLayout), rather than looked up and
// matched as Painter.RichText does each time, whose cache a busy room
// overflows.
//
// A flying one is placed at its exact x, between pixels, as open danmaku
// engines place theirs (B 站's DanmakuFlameMaster, weizhenye/Danmaku draw
// at a float x): text drawn at x lands on a whole pixel (on macOS, at this
// size), so moving some 3 pixels a frame it stepped 2 and 3 by turns and
// juddered; drawn under a translation to x, its glyphs are sampled where
// they fall, and it glides (drawDanmaku).

import (
	"cmp"

	"github.com/egoist/mygo/ui"
)

// dmText is a danmaku's text shaped, and its size.
type dmText struct {
	layout *ui.TextLayout
	w, h   float32
	used   uint32    // the frame it was last asked for in
	emotes []dmEmote // its emoji, drawn over the boxes left for them (drawEmotes)
}

// dmEmote is the picture of an emoji of a danmaku, and its box in the
// shaped text.
type dmEmote struct {
	url string
	r   ui.Rect
}

type dmTextKey struct {
	text    string
	color   uint32 // 0xRRGGBB
	sticker string // the big emoji it is alone, if one
	emotes  int    // how many emoji it has pictures for: one's own, from the picker, may have fewer than the room's echo
}

// dmTextStyle is what danmaku shapes depend on: a change shapes them all
// again.
type dmTextStyle struct {
	font        string // the family, the app's where 弹幕字体 has none
	size, alpha float32
	edge        float64
}

// dmTexts is a danmaku layer's shapes, by text and color.
type dmTexts struct {
	style dmTextStyle
	m     map[dmTextKey]*dmText
	frame uint32
}

// dmTextKeep is how many frames a shape no frame asked for is kept: some
// seconds, for one held or seeked back to.
const dmTextKeep = 600

// begin starts a frame drawn in st at size and alpha.
func (t *dmTexts) begin(st *danmakuPrefs, size, alpha float32) {
	s := dmTextStyle{font: cmp.Or(st.Font, appTheme.Font), size: size, alpha: alpha, edge: st.Edge}
	t.frame++
	if t.m == nil || s != t.style {
		t.style, t.m = s, map[dmTextKey]*dmText{}
		return
	}
	if t.frame%dmTextKeep == 0 {
		for k, e := range t.m {
			if t.frame-e.used > dmTextKeep {
				delete(t.m, k)
			}
		}
	}
}

// get returns s in color 0xRRGGBB, shaped the first time it is asked for.
func (t *dmTexts) get(s string, color uint32) *dmText { return t.getEmotes(s, color, nil, "") }

// getEmotes is get of s with the emoji it names (emotes, by code) left as
// boxes for their pictures; or, sticker set, of the big emoji it is alone.
func (t *dmTexts) getEmotes(s string, color uint32, emotes map[string]string, sticker string) *dmText {
	if t.m == nil { // asked before any frame began
		t.m = map[dmTextKey]*dmText{}
	}
	k := dmTextKey{s, color, sticker, len(emotes)}
	e := t.m[k]
	if e == nil {
		var spans []ui.Span
		var urls []string
		switch {
		case sticker != "":
			spans, urls = []ui.Span{stickerSpan(t.style.size * danmakuLane / danmakuSize)}, []string{sticker}
		case len(emotes) > 0:
			for _, r := range emoteRuns(s, emotes) {
				if r.url != "" {
					spans, urls = append(spans, emoteSpan(t.style.size)), append(urls, r.url)
				} else {
					spans = append(spans, danmakuSpan(r.text, &t.style, color))
				}
			}
		default:
			spans = []ui.Span{danmakuSpan(s, &t.style, color)}
		}
		l := ui.ShapeRichText(spans, ui.Font{Family: t.style.font, Size: t.style.size}, 0)
		w, h := l.Size()
		e = &dmText{layout: l, w: w, h: h}
		if len(urls) > 0 {
			for i, o := range l.Objects() {
				if i < len(urls) {
					e.emotes = append(e.emotes, dmEmote{url: urls[i], r: o.Rect})
				}
			}
		}
		t.m[k] = e
	}
	e.used = t.frame
	return e
}

// danmakuSpan is s in color 0xRRGGBB set off the picture as st's 描边类型
// has it, so that it reads over any picture: dark around light text, light
// around dark.
func danmakuSpan(s string, st *dmTextStyle, color uint32) ui.Span {
	r, g, b := uint8(color>>16), uint8(color>>8), uint8(color)
	alpha, size := st.alpha, st.size
	edge := ui.RGBA(0, 0, 0, alpha*0.85)
	if 299*int(r)+587*int(g)+114*int(b) < 60000 { // under about a quarter bright
		edge = ui.RGBA(255, 255, 255, alpha*0.85)
	}
	span := ui.Span{Text: s, Size: size, Color: ui.RGBA(r, g, b, alpha)}
	switch int(st.edge) {
	case edgeHeavy:
		span.Stroke = ui.NewTextStroke(max(1.5, size*0.11), edge.Alpha(alpha))
		span.Shadow = ui.NewTextShadow(0, 0, max(2, size*0.12), edge.Alpha(alpha))
	case edgeShadow:
		off := max(1, size*0.06)
		span.Shadow = ui.NewTextShadow(off, off, size*0.02, edge)
	default:
		span.Stroke = ui.NewTextStroke(max(1, size*0.07), edge)
	}
	return span
}

// drawDanmaku draws t at (x, y), at alpha. One sent from here is framed,
// as B 站 frames one's own; the one held is lit (dmHover). One moving, as
// it flies, is placed at its exact x, between pixels, where the frame draws
// on a GPU (dmGlides), its frame and all; one standing still, held, paused
// or at the top or bottom, on whole pixels as any text, crisp.
func drawDanmaku(p *ui.Painter, x, y float32, t *dmText, alpha float32, mine, held, moving bool) {
	draw := func(x float32) {
		if held {
			drawHeld(p, x, y, t.w, t.h)
		}
		p.TextLayout(t.layout, x, y, ui.Color{})
		if mine {
			p.Stroke(ui.Rect{X: x - 5, Y: y - 2, W: t.w + 10, H: t.h + 4}, ui.RGBA(255, 255, 255, max(alpha, 0.6)), 4, 1.5)
		}
	}
	if !moving || !dmGlides(p) {
		draw(x)
		return
	}
	// Moved along x only: y stays on the whole pixel text puts it on. A
	// translation by whole pixels is folded away (scene.TranslationFolder),
	// drawing as text at x does.
	p.Transform(ui.Translation(x, 0), 0, 0, func() { draw(0) })
}

// dmGlidesAlways has dmGlides report true where the frame draws in memory,
// for tests, which do.
var dmGlidesAlways bool

// dmGlides reports whether danmaku glide between pixels, which costs
// nothing much on a GPU and, sampling each pixel of their glyphs, some 30
// times what text costs where the frame draws in memory (without a GPU,
// MYGO_GPU=0): there they step whole pixels, as all text does.
func dmGlides(p interface{ Accelerated() bool }) bool { return dmGlidesAlways || p.Accelerated() }

// drawEmotes paints the pictures of t's emoji, drawn at (x, y), those of
// pics come. A picture takes no alpha (Painter.Image): they show whole
// at any 不透明度, as emoji over the picture read better so.
func drawEmotes(p *ui.Painter, x, y float32, t *dmText, pics map[string]ui.ImageSource) {
	for _, e := range t.emotes {
		if src := pics[e.url]; src != nil {
			p.Image(src, ui.Rect{X: x + e.r.X, Y: y + e.r.Y, W: e.r.W, H: e.r.H}, ui.Contain)
		}
	}
}
