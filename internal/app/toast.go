package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// toastFor is how long a toast stays at the bottom of the browser.
const toastFor = 2500 * time.Millisecond

// toast shows s at the bottom of the browser a while; "" takes it away.
func (a *App) toast(s string) {
	a.toastMsg, a.toastAt = s, time.Now()
	if a.win != nil && !a.win.IsDestroyed() {
		a.win.Invalidate()
	}
}

// toastView is the toast, over the bottom of the browser, gone after
// toastFor.
func (a *App) toastView(c *ui.Context) {
	if a.toastMsg == "" {
		return
	}
	left := toastFor - c.Now().Sub(a.toastAt)
	if left <= 0 {
		a.toastMsg = ""
		return
	}
	c.After(left)
	toastBox(c, "toast", 28, a.toastMsg)
}

// toastBox is a toast saying s, bottom up from the foot of the window.
func toastBox(c *ui.Context, key string, bottom float32, s string) {
	w, _ := c.Size()
	ui.Row(c.Key(key)).Absolute().Bottom(bottom).Left(0).Width(w).Center().ZIndex(60).IgnoreInput(true).Children(func() {
		ui.Text(c, s).FontSize(13).FontWeight(700).TextColor(appTheme.InverseText).MaxWidth(min(w-48, 520)).MaxLines(2).
			Padding(10, 18).Radius(pillRadius).Background(appTheme.Inverse).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.5)).
			Transition(pageEnter)
	})
}
