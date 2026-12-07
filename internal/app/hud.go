package app

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The players' heads-up display, after DESIGN.md: the picture fills the
// window, and the title over its top and the controls over its bottom fade
// in on a gradient while the pointer moves or the picture is paused, and
// out a while after it rests.

// hudIdle is how long the overlays stay after the pointer last moved.
const hudIdle = 3 * time.Second

var hudFade = ui.Animation{Duration: 180 * time.Millisecond, NonMotion: true}

// hud is what a player window remembers to show and hide its overlays.
type hud struct {
	x, y  float32
	moved time.Time
	shown bool // as the last frame decided, for what builds before the overlays
}

// show decides whether the overlays show this frame: while hold, and for
// hudIdle after the pointer moved over the stage.
func (h *hud) show(c *ui.Context, stage ui.Element, hold bool) bool {
	now := c.Now()
	if x, y, over := stage.PointerPosition(); over && (x != h.x || y != h.y) {
		h.x, h.y, h.moved = x, y, now
	}
	h.shown = hold
	if left := hudIdle - now.Sub(h.moved); left > 0 {
		c.After(left)
		h.shown = true
	}
	return h.shown
}

// poke shows the overlays as a move of the pointer would, for the keys.
func (h *hud) poke(now time.Time) { h.moved = now }

// fade makes e show while shown and fade out after; hidden, it lets the
// pointer through to the picture.
func fade(e ui.Element, shown bool) ui.Element {
	target := float32(0)
	if shown {
		target = 1
	}
	op := e.AnimateTo("hud-fade", target, hudFade)
	return e.Opacity(op).IgnoreInput(!shown)
}

// hudTop is the gradient over the top of the picture, which drags the
// window: fn's title beside the traffic lights, and the window's own
// buttons at the right where it draws them (win not nil). Over a picture
// inside the browser (drag false) it leaves the window where it is.
func hudTop(c *ui.Context, shown bool, win *mygo.Window, drag bool, fn func()) {
	left := float32(20)
	if drag {
		left = max(left, leadingInset(c)+8) // beside the traffic lights
	}
	right, top := float32(20), float32(14)
	if ownControls && win != nil {
		right, top = 8, 7
	}
	bar := ui.Row(c.Key("hud-top")).Absolute().Top(0).Left(0).Right(0).Padding(top, right, 40, left).Gap(12).ZIndex(10).
		LinearGradient(ui.LinearGradient{From: ui.RGBA(0, 0, 0, 0.72), To: ui.RGBA(0, 0, 0, 0), Angle: 180})
	if drag {
		bar.DragWindow()
	}
	fade(bar, shown).Children(func() {
		ui.Column(c).Grow(1).Shrink(1).Gap(3).PaddingTop(14 - top).Children(fn)
		windowControls(c, win)
	})
}

// hudBottom is the gradient over the bottom of the picture, under the
// controls.
func hudBottom(c *ui.Context) ui.Element {
	return ui.Column(c.Key("hud-bottom")).Absolute().Left(0).Right(0).Bottom(0).Padding(48, 16, 12).Gap(6).ZIndex(10).
		LinearGradient(ui.LinearGradient{From: ui.RGBA(0, 0, 0, 0), To: ui.RGBA(0, 0, 0, 0.78), Angle: 180})
}

// hudTitle is the title over the top of the picture.
func hudTitle(c *ui.Context, s string) ui.Element {
	return ui.Text(c, s).FontSize(16).FontWeight(700).TextColor(colOnMedia).SingleLine().Ellipsis("…").
		TextShadow(0, 1, 3, ui.RGBA(0, 0, 0, 0.5))
}

// liveDot is the red dot and the heat of a room on air.
func liveDot(c *ui.Context, s string) ui.Element {
	return ui.Row(c).Gap(5).AlignItems(ui.Center).Shrink(0).Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(colLive)
		ui.Text(c, s).FontSize(12).FontFeatures("tnum").TextColor(colOnMediaMuted)
	})
}

func svgIcon(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}

var (
	iconPrev       = svgIcon(`<path d="M6 6v12" /><path d="M18 6.5v11a.6.6 0 0 1-.9.5L9.4 12.5a.6.6 0 0 1 0-1L17.1 6a.6.6 0 0 1 .9.5z" fill="currentColor"/>`)
	iconNext       = svgIcon(`<path d="M18 6v12" /><path d="M6 6.5v11a.6.6 0 0 0 .9.5l7.7-5.5a.6.6 0 0 0 0-1L6.9 6a.6.6 0 0 0-.9.5z" fill="currentColor"/>`)
	iconVolume     = svgIcon(`<path d="M4 9.5v5h3.5L12 18.5v-13L7.5 9.5z" fill="currentColor"/><path d="M15.5 9a4 4 0 0 1 0 6"/><path d="M18 6.5a7.5 7.5 0 0 1 0 11"/>`)
	iconMuted      = svgIcon(`<path d="M4 9.5v5h3.5L12 18.5v-13L7.5 9.5z" fill="currentColor"/><path d="M16 10l4 4M20 10l-4 4"/>`)
	iconSidebar    = svgIcon(`<rect x="3.5" y="5" width="17" height="14" rx="2"/><path d="M14.5 5v14"/>`)
	iconPin        = svgIcon(`<path d="M9 4h6l-1 5.5 3 2.5v2H7v-2l3-2.5z" fill="currentColor"/><path d="M12 14v6"/>`)
	iconFullScreen = svgIcon(`<path d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5"/>`)
	iconReload     = svgIcon(`<path d="M19.5 12a7.5 7.5 0 1 1-2.2-5.3"/><path d="M19.5 4.5v4h-4"/>`)
	iconLine       = svgIcon(`<path d="M4 8h13l-3-3M20 16H7l3 3"/>`)
)

// iconButton is a round button over the picture showing icon, named label
// for its tip and for assistive technology. A toggle (on is not nil) lights
// up while on and greys out while off.
func iconButton(c *ui.Context, icon *ui.SVG, label string, on *bool) ui.Element {
	b := ui.ButtonBase(c).Size(34, 34).Shrink(0).Radius(17).Cursor(ui.CursorPointer).Label(label).Tooltip(label)
	fg, bg := colOnMedia, ui.Transparent
	if on != nil {
		b.AccessSelected(*on)
		if *on {
			bg = ui.RGBA(255, 255, 255, 0.18)
		} else {
			fg = colOnMediaMuted
		}
	}
	if b.Hovered() {
		bg, fg = ui.RGBA(255, 255, 255, 0.24), colOnMedia
	}
	return b.Background(bg).TextColor(fg).Children(func() {
		ui.Icon(c, icon).Size(20, 20)
	})
}

// glyphButton is iconButton with a character for its icon, as 弹.
func glyphButton(c *ui.Context, glyph, label string, on *bool) ui.Element {
	b := ui.ButtonBase(c).Size(34, 34).Shrink(0).Radius(17).Cursor(ui.CursorPointer).Label(label).Tooltip(label)
	fg, bg := colOnMedia, ui.Transparent
	if on != nil {
		b.AccessSelected(*on)
		if *on {
			bg = ui.RGBA(255, 255, 255, 0.18)
		} else {
			fg = colOnMediaMuted
		}
	}
	if b.Hovered() {
		bg, fg = ui.RGBA(255, 255, 255, 0.24), colOnMedia
	}
	return b.Background(bg).Children(func() {
		ui.Text(c, glyph).FontSize(15).FontWeight(700).TextColor(fg)
	})
}

// volumeControl is the speaker, which mutes, and the volume beside it.
func volumeControl(c *ui.Context, muted *bool, volume *float64, setMuted func(bool), setVolume func(float64)) {
	ui.Row(c.Key("volume")).Gap(2).AlignItems(ui.Center).Shrink(0).Children(func() {
		icon, label := iconVolume, "静音"
		if *muted {
			icon, label = iconMuted, "取消静音"
		}
		if iconButton(c.Key("mute"), icon, label, nil).Clicked() {
			*muted = !*muted
			setMuted(*muted)
		}
		if ui.Slider(c.Key("vol"), volume, 0, 1).Width(76).Label("音量").Changed() {
			setVolume(*volume)
		}
	})
}

// hudSelect is a drop-down over the picture.
func hudSelect(c *ui.Context, chosen *string, options []string, label string, width float32) ui.Element {
	return ui.Select(c, chosen, options).Label(label).Tooltip(label).MinWidth(0).Width(width).Radius(pillRadius)
}
