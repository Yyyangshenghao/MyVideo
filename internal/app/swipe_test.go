package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSwipeWheelOneVideoAGesture(t *testing.T) {
	sw := &swipePane{}
	t0 := time.Unix(1000, 0)
	at := func(ms int) time.Time { return t0.Add(time.Duration(ms) * time.Millisecond) }
	notch := func(ms int) bool {
		return sw.wheel(ui.InputEvent{Kind: ui.InputScroll, DY: 100, Time: at(ms)})
	}
	pad := func(ms int, momentum bool) bool {
		return sw.wheel(ui.InputEvent{Kind: ui.InputScroll, DY: 20, Precise: true, Momentum: momentum, Time: at(ms)})
	}

	// A wheel turned in one go: its first notch goes on, the rest drop.
	if notch(0) {
		t.Fatal("first notch dropped")
	}
	for _, ms := range []int{30, 60, 90, 120} {
		if !notch(ms) {
			t.Fatalf("notch at %dms went a second video on", ms)
		}
	}
	// Turned again after a pause: on to the next.
	if notch(500) {
		t.Fatal("notch after a pause dropped")
	}
	// Turned on and on: one every wheelRepeat.
	ms, passed := 500, 0
	for ms < 500+int(wheelRepeat/time.Millisecond)+100 {
		ms += 50
		if !notch(ms) {
			passed++
		}
	}
	if passed != 1 {
		t.Fatalf("a wheel turned on went %d videos on, want 1", passed)
	}

	// A touchpad follows the fingers until the gesture goes on a video,
	// then drops the rest of it, momentum too.
	ms = 5000
	if pad(ms, false) {
		t.Fatal("touchpad dropped before stepping")
	}
	sw.stepped = true // settle went on to the next video
	for _, d := range []int{16, 32, 48} {
		if !pad(ms+d, d > 16) {
			t.Fatalf("scroll %dms into the gesture not dropped", d)
		}
	}
	// Fingers down again, even as the momentum goes on: a new gesture.
	if pad(ms+64, false) {
		t.Fatal("new gesture after momentum dropped")
	}
}
