package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The caption, stacked over the controls (swipeCaption), leaves them
// their clicks, and still takes its own.
func TestCaptionOverControls(t *testing.T) {
	pressed, toggled := false, false
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Box(c).Fill().Background(ui.RGB(40, 60, 80)).Children(func() {
			hudBottom(c).Children(func() {
				if iconButton(c.Key("ctl"), iconHome, "控制条按钮", nil).Clicked() {
					pressed = true
				}
			})
			captionBody(c, "作者", "", "文案", false, nil, nil, func() { toggled = true }, func() {}).ZIndex(dmCatchZ + 1)
		})
	}, 640, 360)
	tt.Frame()
	if err := tt.Click("控制条按钮"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !pressed {
		t.Fatal("the caption took the controls' click")
	}
	if err := tt.Click("文案"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !toggled {
		t.Fatal("the caption's words lost their click")
	}
}
