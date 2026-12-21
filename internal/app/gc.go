package app

import (
	"os"
	"runtime/debug"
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
