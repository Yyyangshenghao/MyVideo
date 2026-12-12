package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A newer version shows as a button in the title bar, which opens its notes;
// 稍后再说 takes the button away until the next version.
func TestUpdateButtonAndDialog(t *testing.T) {
	a := &App{}
	a.upd.found = &release{Version: "9.9.9", Notes: "## 9.9.9\n\n- 应用内更新并重启\n* 修复若干问题"}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Height(52).Children(func() { a.updateButton(c) })
		a.updateDialog(c)
	}, 900, 600)
	tt.Frame()
	if err := tt.Click("有新版本 v9.9.9"); err != nil {
		t.Fatalf("title bar button: %v", err)
	}
	tt.Frame()
	if !a.upd.dialogOpen || !tt.HasText("发现新版本 v9.9.9") || !tt.HasText("应用内更新并重启") || !tt.HasText("修复若干问题") {
		t.Fatalf("dialog: open %v, texts %q", a.upd.dialogOpen, tt.Texts())
	}
	shotTo(t, tt, "update-dialog.png")
	if err := tt.Click("稍后再说"); err != nil {
		t.Fatalf("later: %v", err)
	}
	tt.Frame()
	if a.upd.dialogOpen || !a.upd.dismissed {
		t.Fatalf("later: open %v, dismissed %v", a.upd.dialogOpen, a.upd.dismissed)
	}
	if _, ok := tt.Find("有新版本 v9.9.9"); ok {
		t.Fatal("dismissed version still in the title bar")
	}

	a.upd.dismissed, a.upd.ready = false, true // installed: the button relaunches
	tt.Frame()
	if _, ok := tt.Find("重启以完成更新到 v9.9.9"); !ok {
		t.Fatalf("ready button missing: %q", tt.Texts())
	}
}

// 自动检查更新 is on unless settings.json turns it off.
func TestAutoUpdatePref(t *testing.T) {
	a := &App{platforms: []*platform{{id: "huya", name: "虎牙"}}}
	a.applyPrefs(prefs{})
	if !a.upd.auto || a.currentPrefs().NoUpdate {
		t.Fatal("auto update should default on")
	}
	a.applyPrefs(prefs{NoUpdate: true})
	if a.upd.auto || !a.currentPrefs().NoUpdate {
		t.Fatal("auto update off did not round-trip")
	}
}

func TestReleaseNotes(t *testing.T) {
	got := releaseNotes("## 0.3.0\n\n- 一\n  * 二\n\n• 三\n")
	if len(got) != 3 || got[0] != "一" || got[1] != "二" || got[2] != "三" {
		t.Fatalf("got %q", got)
	}
}
