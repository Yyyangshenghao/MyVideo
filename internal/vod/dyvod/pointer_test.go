package dyvod

import (
	"strings"
	"testing"
)

// Douyin's page notes the pointer's moves, and one that saw none is given
// one once ready: else Douyin's SDK holds back every read through it, and
// replies brought up the verification (MyDouyin #363, #421).
func TestPageOptionsPointer(t *testing.T) {
	o := PageOptions()
	if !strings.Contains(o.PreloadScript, `"mousemove"`) || !strings.Contains(o.PreloadScript, "__mdPointerSeen") {
		t.Fatalf("preload %q does not note the pointer", o.PreloadScript)
	}
	if !strings.Contains(o.ReadyJS, "if (!window.__mdPointerSeen)") || !strings.Contains(o.ReadyJS, `new MouseEvent("mousemove"`) {
		t.Fatalf("ready script %q gives no move", o.ReadyJS)
	}
}
