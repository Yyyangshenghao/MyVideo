//go:build !darwin

package app

import "github.com/egoist/mygo"

// trafficLights is for macOS's traffic lights: elsewhere the window's own
// buttons fade with the overlays they are drawn in.
func trafficLights(w *mygo.Window, shown bool) {}

// placeLights is for macOS's traffic lights: elsewhere the window's own
// buttons zoom with the row they are drawn in.
func placeLights(w *mygo.Window, y float64) {}
