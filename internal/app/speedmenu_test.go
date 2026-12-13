package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The speed menu's − + step through every speed from one off the steps,
// as 1.25, to the steps either side.
func TestSpeedMenuSteps(t *testing.T) {
	vw := &videoWindow{app: &App{}, speed: 1.25}
	vw.bar.speedOpen = true
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Column(c).Fill().Background(ui.RGB(30, 30, 30)).Justify(ui.End).Padding(10).Children(func() {
			ui.Row(c).Height(44).Children(func() {
				ui.Spacer(c)
				vw.speedMenu(c)
				ui.Box(c).Width(80)
			})
		})
	}, 360, 420)
	for range 5 {
		tt.Frame()
		tt.Advance(100 * time.Millisecond)
	}
	shotTo(t, tt, "speed-menu.png")
	if err := tt.Click("加快 0.1 倍（]）"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if vw.speed != 1.3 {
		t.Fatalf("speed %v after +, want 1.3", vw.speed)
	}
	tt.Click("减慢 0.1 倍（[）")
	tt.Frame()
	tt.Click("减慢 0.1 倍（[）")
	tt.Frame()
	if vw.speed != 1.1 {
		t.Fatalf("speed %v after − −, want 1.1", vw.speed)
	}
}
