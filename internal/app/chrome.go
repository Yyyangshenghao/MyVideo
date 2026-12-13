package app

import (
	"os"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The windows' frame, after DESIGN.md: every window hides its title bar and
// draws its own. macOS keeps its traffic lights at the top left; on Windows
// and Linux the system's buttons hide and the window draws its own at the
// top right, the same on both, whatever the desktop's theme.

// ownControls is whether the windows draw their own minimize, maximize and
// close: everywhere but macOS, and there too with
// MYVIDEO_WINDOW_CONTROLS=own, to see them while working on a Mac.
var ownControls = runtime.GOOS != "darwin" || os.Getenv("MYVIDEO_WINDOW_CONTROLS") == "own"

// framed gives o a hidden title bar height DIPs high, the traffic lights
// centered in it on macOS, and no system buttons elsewhere. The shadow,
// the rounded corners and the resizing edges stay the system's.
func framed(o mygo.WindowOptions, height int) mygo.WindowOptions {
	o.TitleBarStyle = mygo.TitleBarHidden
	o.TitleBarHeight = height
	at := (height - 16) / 2 // a traffic light is 16 high with its margin
	o.TrafficLightPosition = &mygo.Point{X: at, Y: at}
	o.HideWindowButtons = ownControls
	return o
}

// watchFrame redraws w as it is maximized and restored, and goes in and
// out of full screen, which change the buttons it draws.
func watchFrame(w *mygo.Window) {
	redraw := func() { w.Update(func() {}) }
	w.OnMaximize(redraw)
	w.OnUnmaximize(redraw)
	w.OnEnterFullScreen(redraw)
	w.OnLeaveFullScreen(redraw)
}

// leadingInset is the room the traffic lights take at the top left: the
// title beside them starts after it.
func leadingInset(c *ui.Context) float32 { return c.TitleBar().Left }

func chromeIcon(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}

var (
	iconMinimize = chromeIcon(`<path d="M6.5 12h11"/>`)
	iconMaximize = chromeIcon(`<rect x="6.5" y="6.5" width="11" height="11" rx="2.2"/>`)
	iconRestore  = chromeIcon(`<rect x="6.5" y="9" width="8.5" height="8.5" rx="2"/><path d="M9 6.5h6.3a2.2 2.2 0 0 1 2.2 2.2V15"/>`)
	iconClose    = chromeIcon(`<path d="M7.5 7.5l9 9M16.5 7.5l-9 9"/>`)
)

// colClose is the close button's face under the pointer, the one red of
// the frame.
var colClose = ui.Hex("#E5484D")

// windowControls draws w's minimize, maximize and close where the window
// draws its own, and nothing on macOS or in full screen.
func windowControls(c *ui.Context, w *mygo.Window) {
	if !ownControls || w == nil || w.IsFullScreen() {
		return
	}
	ui.Row(c.Key("window-controls")).Gap(2).AlignItems(ui.Center).Shrink(0).Children(func() {
		if frameButton(c.Key("win-min"), iconMinimize, "最小化", false).Clicked() {
			w.Minimize()
		}
		icon, label := iconMaximize, "最大化"
		if w.IsMaximized() {
			icon, label = iconRestore, "还原"
		}
		if frameButton(c.Key("win-max"), icon, label, false).Clicked() {
			w.ToggleMaximize()
		}
		if frameButton(c.Key("win-close"), iconClose, "关闭", true).Clicked() {
			// After this frame: closing tears down what the frame still builds
			// (a swipe window's player), as macOS's own button never does mid-frame.
			w.Update(w.Close)
		}
	})
}

// frameButton is one of the window's buttons: a glyph that a soft face
// lights under the pointer, red for close.
func frameButton(c *ui.Context, icon *ui.SVG, label string, close bool) ui.Element {
	b := ui.ButtonBase(c).Size(40, 30).Radius(8).Label(label).Tooltip(label)
	fg, bg := ui.RGBA(255, 255, 255, 0.72), ui.Transparent
	switch {
	case b.Hovered() && close:
		fg, bg = colOnMedia, colClose
	case b.Hovered():
		fg, bg = colOnMedia, ui.RGBA(255, 255, 255, 0.1)
	}
	if b.Pressed() {
		if close {
			bg = colClose.Mix(ui.RGB(0, 0, 0), 0.15)
		} else {
			bg = ui.RGBA(255, 255, 255, 0.16)
		}
	}
	return b.Background(bg).TextColor(fg).Children(func() {
		ui.Icon(c, icon).Size(18, 18)
	})
}
