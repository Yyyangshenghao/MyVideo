package app

import (
	"runtime/debug"
	"testing"
	"time"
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

// A player window closing gives its memory back a while after, once for
// several closing together.
func TestClosingGivesMemoryBack(t *testing.T) {
	freed := make(chan struct{}, 4)
	oldFree, oldAfter := freeMemory, trimAfter
	freeMemory, trimAfter = func() { freed <- struct{}{} }, 30*time.Millisecond
	a := &App{}
	a.untrack(&fakeManaged{id: "a"})
	a.untrack(&fakeManaged{id: "b"})
	select {
	case <-freed:
	case <-time.After(5 * time.Second):
		t.Fatal("closed, its memory was not given back")
	}
	a.trim.Stop()
	freeMemory, trimAfter = oldFree, oldAfter
	if len(freed) != 0 {
		t.Fatal("collected once for each")
	}
}
