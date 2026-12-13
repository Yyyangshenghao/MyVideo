package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 设置 › 外观's 界面字体 and 弹幕's 弹幕字体 start as they were before the
// settings (the system's, the app's), a font chosen reaches the theme of
// every window, and choosing the default again empties it.
func TestFontSettings(t *testing.T) {
	names := fontNames()
	if len(names) == 0 {
		t.Skip("no fonts installed")
	}
	defer setAppFont("")
	a := &App{overlay: overlaySettings, settingsTab: settingsAppearance, cur: &platform{}}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Box(c).Fill().Children(func() { a.settingsSheet(c) })
	}, 800, 560)
	tt.Frame()
	if appTheme.Font != "" || playerTheme.Font != "" {
		t.Fatalf("font %q before any choice, want the system's", appTheme.Font)
	}
	// choose opens the picker label, types name and takes the first match.
	choose := func(label, name string) {
		t.Helper()
		b, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatalf("no picker %q", label)
		}
		tt.ClickAt(b.Bounds.X+b.Bounds.W/2, b.Bounds.Y+b.Bounds.H/2)
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
		shotTo(t, tt, "font-panel-"+label+".png")
		tt.Type(name)
		tt.Frame()
		shotTo(t, tt, "font-panel-typed.png")
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
	}
	choose("界面字体", names[0])
	if a.font != names[0] || appTheme.Font != names[0] || playerTheme.Font != names[0] {
		t.Fatalf("font %q, theme %q, player %q; want %q", a.font, appTheme.Font, playerTheme.Font, names[0])
	}
	if pr := a.currentPrefs(); pr.Font != names[0] {
		t.Fatalf("prefs keep %q, want %q", pr.Font, names[0])
	}
	shotTo(t, tt, "settings-font.png")
	choose("界面字体", fontSystem)
	if a.font != "" || appTheme.Font != "" {
		t.Fatalf("font %q after 系统默认, want empty", a.font)
	}

	// 弹幕字体 is below the fold of the sheet: the section alone, tall.
	tt = ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Column(c).Fill().Gap(4).Children(func() { a.danmakuSection(c) })
	}, 600, 1000)
	tt.Frame()
	choose("弹幕字体", names[0])
	if a.danmaku.Font != names[0] {
		t.Fatalf("danmaku font %q, want %q", a.danmaku.Font, names[0])
	}
	choose("弹幕字体", fontFollowApp)
	if a.danmaku.Font != "" {
		t.Fatalf("danmaku font %q after 跟随界面字体, want empty", a.danmaku.Font)
	}
}
