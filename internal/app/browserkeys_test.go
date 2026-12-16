package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The browser's keys are the window's: they work with the focus nowhere,
// as after a click on the top bar's empty, draggable part, and with it on
// one of the bar's buttons. They were the focus subtree's of the element
// the browser is built in, and went dead with the focus out of it.
func TestBrowserKeysWithFocusAnywhere(t *testing.T) {
	a := linkApp()
	a.sites = map[string]*siteState{}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appTheme).Fill().Children(func() { a.browserView(c, nil) })
	}, 1200, 800)
	opens := func(where string) {
		t.Helper()
		tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
		tt.Frame()
		if !a.shows(overlayWindows) {
			t.Errorf("%s: ⇧⌘P did not open 播放窗口", where)
		}
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if a.shows(overlayWindows) {
			t.Errorf("%s: Esc did not close 播放窗口", where)
		}
	}
	opens("focus nowhere")
	tt.ClickAt(700, titleBarH/2) // the bar's empty middle
	tt.Frame()
	opens("after a click on the top bar")
	if err := tt.Click("历史"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a.closeOverlay(overlayHistory)
	tt.Frame()
	opens("focus on a top bar button")
}
