package app

import (
	"os"
	"runtime/debug"
	"time"
)

// gcPercent is the GOGC the app runs at, unless GOGC says otherwise. At
// Go's 100 the heap grows to twice what it keeps before collecting, and the
// system counts all of it against the app: scrolling Douyin's feed, some
// 25 MB kept took up 50 to 60. At 50 it takes about 40, for a collection
// every second or so where there was one every two, on another core.
const gcPercent = 50

// tuneGC sets the collector as gcPercent says.
func tuneGC() {
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(gcPercent)
	}
}

// trimAfter is how long after a player went its memory is given back: once
// what it used is let go of on other goroutines, and no other opened in
// its place at once.
var trimAfter = 5 * time.Second

// freeMemory collects and gives what is free back to the system (a var
// for tests).
var freeMemory = debug.FreeOSMemory

// trimSoon gives back what a player just closed or let go of leaves free.
// Go keeps it otherwise, and collects only once the heap grows or two
// minutes went by. Called on the main thread, it collects on another.
func (a *App) trimSoon() {
	if a.trim != nil {
		a.trim.Reset(trimAfter)
		return
	}
	a.trim = time.AfterFunc(trimAfter, func() { freeMemory() })
}
