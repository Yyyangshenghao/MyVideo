//go:build !darwin

package app

import "github.com/egoist/mygo"

// windowOccluded is for macOS, which tells a window covered by another
// app's: elsewhere only the app's own windows are seen to cover it
// (inSight).
func windowOccluded(w *mygo.Window) bool { return false }
