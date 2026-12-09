package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestPlayOnClick: a click opens in place of the last window, ⌘-click and
// a middle click in a window of their own, and with multiWindow any click.
func TestPlayOnClick(t *testing.T) {
	a := &App{}
	var got []bool // whether each open took a window of its own
	tt := ui.NewTester(func(c *ui.Context) {
		card := ui.ButtonBase(c.Key("card")).Size(200, 100).Label("card")
		a.playOnClick(card, func() { got = append(got, a.windowToReplace() == nil && (a.forceNew || a.multiWindow)) })
	}, 400, 300)
	tt.Frame()
	tt.ClickAt(50, 50)
	tt.Frame()
	tt.ClickAtWith(ui.Cmd, 50, 50)
	tt.Frame()
	tt.PressButton(2, 50, 50)
	tt.ReleaseButton(2, 50, 50)
	tt.Frame()
	a.multiWindow = true
	tt.ClickAt(50, 50)
	tt.Frame()
	want := []bool{false, true, true, true}
	if len(got) != len(want) {
		t.Fatalf("opened %d times, want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("open %d in a window of its own = %v, want %v", i, got[i], want[i])
		}
	}
	if a.forceNew {
		t.Error("forceNew left on")
	}
}
