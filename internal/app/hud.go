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
	if c.KeyDown(ui.KeyTab) { // for the control it goes to to show
		h.moved = now.Add(hudTabbed - hudIdle)
	}
	h.shown = hold
	if left := hudIdle - now.Sub(h.moved); left > 0 {
		c.After(left)
		h.shown = true
	}
	return h.shown
}

// stageFocus is the picture of a player, in whichever window: where the
// keyboard focus goes once a click has done with a control.
var stageFocus ui.Handle

// playerButton is ui.ButtonBase for a player's controls. Clicked, it gives
// the focus back to the picture, for the space bar to pause what plays
// rather than press the button again; reached with Tab, it keeps it, and is
// ringed.
func playerButton(c *ui.Context) ui.Element { return clickedLetsGo(c, ui.ButtonBase(c)) }

// playerSlider is ui.SliderBase as playerButton is ui.ButtonBase, for ↑ ↓
// ← → to stay the player's.
func playerSlider(c *ui.Context, v *float64, lo, hi float64) ui.Element {
	return clickedLetsGo(c, ui.SliderBase(c, v, lo, hi))
}

func clickedLetsGo(c *ui.Context, b ui.Element) ui.Element {
	if b.Focused() && !b.FocusVisible() && c.Resolve(stageFocus) != (ui.Element{}) {
		stageFocus.Focus(c)
	}
	return b
}

// hudTabbed is how long the overlays stay after Tab last moved the focus.
const hudTabbed = 8 * time.Second

// poke shows the overlays as a move of the pointer would, for the keys.
func (h *hud) poke(now time.Time) { h.moved = now }

// fade makes e show while shown and fade out after; hidden, it lets the
// pointer through to the picture.
func fade(e ui.Element, shown bool) ui.Element {
	e, _ = fadeShows(e, shown)
	return e
}

// fadeShows is fade, and whether e shows at all yet: once it faded out,
// what it holds need not be built. A clock or a seek bar ticking at
// opacity 0 still redraws the window, which then never idles, and MyGo
// gives back its drawables and textures (some 40 MB a window, more for a
// large one) only once a window draws nothing for 2 s.
func fadeShows(e ui.Element, shown bool) (ui.Element, bool) {
	target := float32(0)
	if shown {
		target = 1
	}
	op := e.AnimateTo("hud-fade", target, hudFade)
	return e.Opacity(op).IgnoreInput(!shown), shown || op > 0
}

// fadeRise is fade, e rising a little into place as it shows, as
// MyDouyin's caption and rail do.
func fadeRise(e ui.Element, shown bool) ui.Element {
	target := float32(0)
	if shown {
		target = 1
	}
	op := e.AnimateTo("hud-fade", target, hudFade)
	return e.Opacity(op).Translate(0, (1-op)*8).IgnoreInput(!shown)
}

// hudBarH is how high the title bar over a player window's picture is.
const hudBarH = 48

// hudTop is the gradient over the top of the picture, which drags the
// window: fn's title beside the traffic lights, then actions, what
// concerns the window rather than what plays (nil: none), and the window's
// own buttons at the right where it draws them (win not nil). Over a
// picture inside the browser (drag false) it leaves the window where it is.
//
// It returns where its buttons are, as LayoutBounds has them, or nothing
// hidden: for the danmaku's catcher to leave to them (dmHover.avoid).
func hudTop(c *ui.Context, shown bool, win *mygo.Window, drag bool, fn, actions func()) ui.Rect {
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
	bar, visible := fadeShows(bar, shown)
	if !visible { // its title's shadow, blurred, would hold textures as large as the window
		return ui.Rect{}
	}
	var buttons ui.Element
	bar.Children(func() {
		ui.Column(c).Grow(1).Shrink(1).Gap(3).PaddingTop(14 - top).Children(fn)
		buttons = ui.Row(c.Key("hud-buttons")).Gap(12).Shrink(0).Children(func() {
			if actions != nil {
				ui.Row(c).Gap(2).Shrink(0).AlignItems(ui.Center).MarginTop(14 - top).Children(actions)
			}
			windowControls(c, win)
		})
	})
	if !shown {
		return ui.Rect{}
	}
	return buttons.LayoutBounds()
}

// hudControls is where the controls in hudBottom b are, under its shade,
// as LayoutBounds has them, or nothing hidden: for the danmaku's catcher
// to leave to them (dmHover.avoid).
func hudControls(b ui.Element, shown bool) ui.Rect {
	if !shown {
		return ui.Rect{}
	}
	r := b.LayoutBounds()
	r.Y += hudShade
	r.H -= hudShade
	return r
}

// hudShade is how far hudBottom's shade reaches over its controls.
const hudShade = 48

// hudBottom is the gradient over the bottom of the picture, under the
// controls.
func hudBottom(c *ui.Context) ui.Element {
	return ui.Column(c.Key("hud-bottom")).Absolute().Left(0).Right(0).Bottom(0).Padding(hudShade, 16, 12).Gap(6).ZIndex(10).
		LinearGradient(ui.LinearGradient{From: ui.RGBA(0, 0, 0, 0), To: ui.RGBA(0, 0, 0, 0.78), Angle: 180})
}

// hudTitle is the title over the top of the picture.
func hudTitle(c *ui.Context, s string) ui.Element {
	return ui.Text(c, s).FontSize(16).FontWeight(700).TextColor(colOnMedia).SingleLine().Ellipsis("…").
		TextShadow(0, 1, 3, ui.RGBA(0, 0, 0, 0.5))
}

// hudPlatform is the platform what plays is from, first under the title:
// its logo and its name, so that windows of different platforms side by
// side tell themselves apart at a glance.
func hudPlatform(c *ui.Context, id, name string) ui.Element {
	return ui.Row(c.Key("hud-platform")).Gap(6).AlignItems(ui.Center).Shrink(0).Label(name).Children(func() {
		platformLogo(c, &platform{id: id, name: name}, 16)
		ui.Text(c, name).FontSize(12).FontWeight(700).TextColor(colOnMedia).SingleLine().
			TextShadow(0, 1, 3, ui.RGBA(0, 0, 0, 0.5))
	})
}

// resumeDisc is the way on over a paused room: a 64 disc on a scrim, as
// large as the flash of a key, its play in the platform's color under the
// pointer.
func resumeDisc(c *ui.Context) ui.Element {
	b := playerButton(c).Size(64, 64).Radius(32).Shrink(0).Cursor(ui.CursorPointer).Label("继续播放").Tooltip("继续播放（空格）").
		Transition(hoverFade)
	bg := colScrim
	if b.Hovered() {
		bg = c.Theme().Accent
	}
	return b.Background(bg).TextColor(colOnMedia).Center().Children(func() {
		ui.Icon(c, iconPlay).Size(30, 30).MarginLeft(3) // the triangle's weight sits left of its box's middle
	})
}

// hudDot is the dot between two of what is under the title.
func hudDot(c *ui.Context) {
	ui.Text(c, "·").FontSize(12).TextColor(colOnMediaMuted).Shrink(0)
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
	iconSeekFwd    = svgIcon(`<path d="M5.5 7l5 5-5 5M12.5 7l5 5-5 5"/>`)
	iconSeekBack   = svgIcon(`<path d="M18.5 7l-5 5 5 5M11.5 7l-5 5 5 5"/>`)
	iconSpeed      = svgIcon(`<path d="M4.5 16a7.5 7.5 0 1 1 15 0"/><path d="M12 16l3.5-4.5"/>`)
)

// iconButton is a round button over the picture showing icon, named label
// for its tip and for assistive technology. A toggle (on is not nil) lights
// up while on and greys out while off.
func iconButton(c *ui.Context, icon *ui.SVG, label string, on *bool) ui.Element {
	b := playerButton(c).Size(34, 34).Shrink(0).Radius(17).Cursor(ui.CursorPointer).Label(label).Tooltip(label)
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
	return b.Background(bg).TextColor(fg).Center().Children(func() {
		ui.Icon(c, icon).Size(barIconSize, barIconSize)
	})
}

// windowActions are the buttons of the title bar for a player's window of
// its own: back to the browser, a screenshot, the small window, and
// keeping it on top.
func windowActions(c *ui.Context, a *App, win *mygo.Window, m playerActions) {
	if iconButton(c.Key("home"), iconHome, "回到主窗口", nil).Clicked() {
		a.showMain()
	}
	if iconButton(c.Key("snapshot"), iconCamera, "截图（S）", nil).Clicked() {
		m.snapshot()
	}
	pip := m.inPip()
	if iconButton(c.Key("pip"), iconPip, "小窗（P）", &pip).Clicked() {
		m.togglePip()
	}
	if win == nil { // a test's window: Window's methods wait for a main loop
		return
	}
	top := win.IsAlwaysOnTop()
	if iconButton(c.Key("top"), iconPin, "置顶", &top).Clicked() {
		win.SetAlwaysOnTop(!top)
	}
}
