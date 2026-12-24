package app

// B 站's way with the danmaku under the pointer: it stops where it is,
// lit, with a little bar by it to copy it or block it, and sets off again
// from there as the pointer leaves. Shared by the video and the live
// layers, each keeping one dmHover.

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// dmHost is what the bar by a danmaku acts through: the App, whose 弹幕
// it changes, and the window's notice.
type dmHost struct {
	app  *App
	say  func(string)
	surf *nativeSurface // what presents the picture under them, if a layer does
}

// dmHit is a danmaku as last drawn, in its layer's own coordinates.
type dmHit struct {
	r          ui.Rect
	speed      float32 // how fast it moves left from there, DIPs a second, when frames do not draw it anew (dmFly)
	at         time.Time
	key        stillKey
	text, user string
}

// now is where it is by now.
func (h *dmHit) now() ui.Rect {
	r := h.r
	if h.speed > 0 {
		r.X -= h.speed * float32(time.Since(h.at).Seconds())
	}
	return r
}

type dmHover struct {
	hits       []dmHit // as the last frame drew them
	on         bool    // held is held
	held       stillKey
	r          ui.Rect // where held was drawn as the pointer caught it
	text, user string
	bar        ui.Rect   // its bar, as last laid out, in the layer's coordinates
	onBar      bool      // the pointer was on the bar last frame
	off        bool      // 弹幕可选中 is off
	size       ui.Rect   // the layer, in the window's coordinates
	solid      []ui.Rect // the overlays' controls over the layer, in layout coordinates (avoid)
	px, py     float32   // where the pointer was last frame
}

// draw notes a danmaku drawn at r, in Draw's coordinates of the layer in
// box, moving left from there at speed, for the pointer to find next frame.
func (h *dmHover) draw(box, r ui.Rect, speed float32, key stillKey, text, user string) {
	r.X, r.Y = r.X-box.X, r.Y-box.Y
	h.hits = append(h.hits, dmHit{r: r, speed: speed, at: time.Now(), key: key, text: text, user: user})
}

func inRect(r ui.Rect, x, y, pad float32) bool {
	return x >= r.X-pad && x < r.X+r.W+pad && y >= r.Y-pad && y < r.Y+r.H+pad
}

// keeps reports whether (x, y), in the layer's coordinates, keeps held
// held: on it, on its bar, or between them.
func (h *dmHover) keeps(x, y float32) bool {
	if !h.on {
		return false
	}
	if inRect(h.r, x, y, 4) || h.bar.W > 0 && inRect(h.bar, x, y, 4) {
		return true
	}
	if h.bar.W == 0 {
		return false
	}
	// The gap between the two.
	u := ui.Rect{X: min(h.r.X, h.bar.X), Y: min(h.r.Y, h.bar.Y)}
	u.W = max(h.r.X+h.r.W, h.bar.X+h.bar.W) - u.X
	u.H = max(h.r.Y+h.r.H, h.bar.Y+h.bar.H) - u.Y
	return inRect(u, x, y, 0)
}

func (h *dmHover) at(x, y float32) *dmHit {
	for i := len(h.hits) - 1; i >= 0; i-- { // the last drawn is on top
		if inRect(h.hits[i].now(), x, y, 2) {
			return &h.hits[i]
		}
	}
	return nil
}

// takes is the catcher's HitTest: it takes the pointer only on a danmaku
// and what keeps one held, and not on the overlays' controls (avoid),
// letting it through to them and to the picture elsewhere.
func (h *dmHover) takes(x, y float32, r ui.Rect) bool {
	for _, s := range h.solid {
		if inRect(s, x, y, 0) {
			return false
		}
	}
	x, y = x-r.X, y-r.Y
	return h.keeps(x, y) || h.at(x, y) != nil
}

// Over the picture, as the web's players stack them: the danmaku, the
// overlays' shades (hudTop, hudBottom), the catcher, which takes the
// pointer only on a danmaku, so one under a shade can still be held, and
// the bar by the danmaku held, above all.
const (
	dmCatchZ = 11
	dmBarZ   = 14
)

// catcher is what takes the pointer for the layer, which paints under the
// overlays but is picked over their shades: over the whole of the layer,
// it takes the pointer only on a danmaku, or with 弹幕可选中 off (设置 ›
// 弹幕) nowhere. The layer itself lets the pointer through.
func (h *dmHover) catcher(c *ui.Context, layer ui.Element, on bool) ui.Element {
	layer.PassThrough()
	h.off = !on
	e := ui.Box(c.Key("dm-catch")).Absolute().Top(0).Left(0).Right(0).Bottom(0).ZIndex(dmCatchZ)
	if !on {
		h.release()
		return e.PassThrough()
	}
	return e.Cursor(ui.CursorPointer).HitTest(h.takes)
}

// avoid gives the controls of the overlays shown over the layer, as
// LayoutBounds has them: there the pointer goes to them, danmaku or not.
func (h *dmHover) avoid(rs ...ui.Rect) {
	h.solid = h.solid[:0]
	for _, r := range rs {
		if r.W > 0 && r.H > 0 {
			h.solid = append(h.solid, r)
		}
	}
}

// track follows the pointer over layer, its catcher: it catches the
// danmaku the pointer moves onto and lets go of one it leaves, reporting
// that and where it was, for its layer to set it off again from there.
func (h *dmHover) track(layer ui.Element) (released bool, key stillKey, at ui.Rect) {
	h.size = layer.Bounds()
	if h.off {
		return false, stillKey{}, ui.Rect{}
	}
	px, py, inside := layer.PointerPosition()
	over := layer.Hovered() || h.onBar
	moved := px != h.px || py != h.py
	h.px, h.py = px, py
	if (over || inside) && h.keeps(px, py) {
		return false, stillKey{}, ui.Rect{}
	}
	var next *dmHit
	if over && moved { // a danmaku flying under a resting pointer is not caught
		next = h.at(px, py)
	}
	if h.on && (next == nil || next.key != h.held) {
		released, key, at = true, h.held, h.r
		h.release()
	}
	if next != nil && !h.on {
		h.on, h.held, h.r, h.text, h.user, h.bar = true, next.key, next.now(), next.text, next.user, ui.Rect{}
	}
	return released, key, at
}

// release lets go of held, as the bar's actions do.
func (h *dmHover) release() { h.on, h.bar, h.onBar = false, ui.Rect{}, false }

// resume is how far along its crossing a danmaku w wide let go of at x
// is, in a layer width wide: where it sets off again from.
func resume(x, w, width float32) float32 {
	return max(0, min(1, (width-x)/(width+w)))
}

// dmHeldFill is the plate behind the danmaku held.
var dmHeldFill = ui.RGBA(0, 0, 0, 0.45)

// drawHeld lights the held danmaku at (x, y), w by hh.
func drawHeld(p *ui.Painter, x, y, w, hh float32) {
	p.Fill(ui.Rect{X: x - 8, Y: y - 2, W: w + 16, H: hh + 4}, dmHeldFill, (hh+4)/2)
}

// barView is the bar by the danmaku held: who sent it, where known, then
// copying it, blocking its words, and blocking who sent it. It goes after
// the layer, in the same parent, and so in the layer's coordinates.
func (h *dmHover) barView(c *ui.Context, host dmHost) {
	if !h.on {
		h.onBar = false
		return
	}
	const barH = 38
	x := max(0, min(h.r.X, h.size.W-200))
	y := h.r.Y + h.r.H + 2
	if y+barH > h.size.H {
		y = h.r.Y - barH - 2
	}
	bar := ui.Row(c.Key("dm-hover-bar")).Absolute().Left(x).Top(y).Height(barH).Padding(2, 4).Gap(2).Radius(barH/2).
		AlignItems(ui.Center).Background(ui.RGBA(24, 24, 28, 0.96)).Border(1, ui.RGBA(255, 255, 255, 0.08)).Shadow(0, 4, 14, 0, ui.RGBA(0, 0, 0, 0.35)).ZIndex(dmBarZ)
	h.onBar = bar.Hovered()
	if b := bar.Bounds(); b.W > 0 {
		h.bar = ui.Rect{X: b.X - h.size.X, Y: b.Y - h.size.Y, W: b.W, H: b.H}
	}
	text, user := h.text, h.user
	bar.Children(func() {
		if user != "" {
			ui.Text(c, user).FontSize(12).TextColor(colOnMediaMuted).SingleLine().Ellipsis("…").MaxWidth(120).Margin(0, 6, 0, 8)
		}
		if iconButton(c.Key("dm-copy"), iconCopy, "复制弹幕", nil).Clicked() {
			copyText(text)
			host.say("弹幕已复制")
			h.release()
		}
		if iconButton(c.Key("dm-block"), iconBlock, "屏蔽这条内容", nil).Clicked() {
			if host.app.danmaku.addBlock(text) {
				host.app.savePrefs()
			}
			host.say("已屏蔽「" + text + "」，可在 设置 › 弹幕 移除")
			h.release()
		}
		if user != "" && iconButton(c.Key("dm-block-user"), iconBlockUser, "屏蔽发送者", nil).Clicked() {
			if host.app.danmaku.addBlock(user) {
				host.app.savePrefs()
			}
			host.say("已屏蔽 " + user + " 的弹幕，可在 设置 › 弹幕 移除")
			h.release()
		}
	})
}

// copyText puts s on the clipboard; tests, without a main loop for it,
// note it instead.
var copyText = func(s string) { mygo.Clipboard.WriteText(s) }

var (
	iconBlock     = svgIcon(`<circle cx="12" cy="12" r="8.5"/><path d="M6 6l12 12"/>`)
	iconBlockUser = svgIcon(`<circle cx="10" cy="8" r="3.5"/><path d="M3.5 19.5c.6-3.4 3.2-5.5 6.5-5.5 1.1 0 2.1.2 3 .7"/><circle cx="17.5" cy="17.5" r="3.5"/><path d="M15 20l5-5"/>`)
)
