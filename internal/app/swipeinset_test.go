package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// In the browser, the swipe page's card and the side panel beside it stand
// inset from the top as from the other edges, not hard against the top.
func TestSwipePageInsetFromTop(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		stageInset(ui.Row(c).Fill().AlignItems(ui.Stretch)).Children(func() {
			ui.Text(c, "卡片").Grow(1)
			ui.Text(c, "侧栏").Grow(1)
		})
	}, 800, 600)
	tt.Frame()
	for _, s := range []string{"卡片", "侧栏"} {
		r, _ := tt.Find(s)
		if r.Y != 16 || r.Y+r.H != 600-16 {
			t.Errorf("%s at %v: not inset 16 from the top and the bottom", s, r)
		}
	}
}
