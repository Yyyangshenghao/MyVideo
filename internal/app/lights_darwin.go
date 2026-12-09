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
