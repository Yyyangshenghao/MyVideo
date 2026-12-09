//go:build !darwin

package app

import "github.com/egoist/mygo"

// trafficLights is for macOS's traffic lights: elsewhere the window's own
// buttons fade with the overlays they are drawn in.
func trafficLights(w *mygo.Window, shown bool) {}
