package app

import (
	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo"
)

// lightsShown is what each player window's traffic lights were last set
// to, so that a frame only reaches AppKit when it changes.
var lightsShown = map[*mygo.Window]bool{}

// trafficLights fades w's traffic lights in and out with the overlays.
// Faded out they still take a click, which only a pointer that has moved
// there, and so brought them back, can give. In full screen they stay as
// the system shows them.
func trafficLights(w *mygo.Window, shown bool) {
	if ownControls || w == nil || w.IsDestroyed() {
		return
	}
	shown = shown || w.IsFullScreen()
	was, seen := lightsShown[w]
	if seen && was == shown {
		return
	}
	ns := objc.ID(w.NativeHandle())
	if ns == 0 {
		return
	}
	if !seen {
		w.OnClosed(func() { delete(lightsShown, w) })
	}
	lightsShown[w] = shown
	alpha := 0.0
	if shown {
		alpha = 1
	}
	// NSWindowCloseButton, NSWindowMiniaturizeButton, NSWindowZoomButton
	for kind := 0; kind < 3; kind++ {
		if b := ns.Send(objc.RegisterName("standardWindowButton:"), kind); b != 0 {
			b.Send(objc.RegisterName("animator")).Send(objc.RegisterName("setAlphaValue:"), alpha)
		}
	}
}

// nsRect is AppKit's NSRect.
type nsRect struct{ X, Y, W, H float64 }

// nsPoint is AppKit's NSPoint.
type nsPoint struct{ X, Y float64 }

// placeLights moves w's traffic lights to y from the window's top, in a
// title bar with as much room under them. MyGo puts them back where the
// window's options have them (framed) each time the window resizes or its
// title changes, so every frame looks, and moves them only when they are
// elsewhere.
func placeLights(w *mygo.Window, y float64) {
	if ownControls || w == nil || w.IsDestroyed() || w.IsFullScreen() {
		return
	}
	ns := objc.ID(w.NativeHandle())
	if ns == 0 {
		return
	}
	frame := objc.RegisterName("frame")
	button := func(kind int) objc.ID { return ns.Send(objc.RegisterName("standardWindowButton:"), kind) }
	first := button(0)
	if first == 0 {
		return
	}
	bar := first.Send(objc.RegisterName("superview")).Send(objc.RegisterName("superview"))
	if bar == 0 {
		return
	}
	at, barAt := objc.Send[nsRect](first, frame), objc.Send[nsRect](bar, frame)
	height := at.H + 2*y
	if at.Y == y && barAt.H == height {
		return
	}
	barAt.Y, barAt.H = objc.Send[nsRect](ns, frame).H-height, height
	bar.Send(objc.RegisterName("setFrame:"), barAt)
	for kind := 0; kind < 3; kind++ {
		if b := button(kind); b != 0 {
			b.Send(objc.RegisterName("setFrameOrigin:"), nsPoint{objc.Send[nsRect](b, frame).X, y})
		}
	}
}
