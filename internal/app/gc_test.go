package app

import (
	"runtime/debug"
	"testing"
)

// The heap collects at half again what it keeps, not twice: the system
// counts all of it against the app.
func TestTuneGC(t *testing.T) {
	old := debug.SetGCPercent(100)
	defer debug.SetGCPercent(old)
	t.Setenv("GOGC", "")
	tuneGC()
	if got := debug.SetGCPercent(100); got != gcPercent || gcPercent > 50 {
		t.Errorf("GOGC %d, want %d at most 50", got, gcPercent)
	}
	t.Setenv("GOGC", "200") // the runtime read it already: tuneGC leaves it
	tuneGC()
	if got := debug.SetGCPercent(100); got != 100 {
		t.Errorf("GOGC set, tuneGC changed it to %d", got)
	}
}
