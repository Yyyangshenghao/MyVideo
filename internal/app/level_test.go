package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// levelVOD is a platform's videos that can level their loudness, as
// Douyin's, noting what it was last told.
type levelVOD struct {
	fakeVOD
	on *bool
}

func (p levelVOD) SetLoudnessNorm(on bool) { *p.on = on }

// 音量均衡 is a switch in the page of a platform that levels, off by
// default (it costs each video some 0.4 s to start); switched, the
// platform is told and the choice is kept, and read back on the next run.
func TestLevelSetting(t *testing.T) {
	a := testApp(t)
	on := true // as if told before: applyPrefs tells it anew
	a.vods[1].p = levelVOD{fakeVOD{id: "solo"}, &on}
	a.applyPrefs(prefs{})
	if on || a.level {
		t.Fatal("音量均衡 on by default")
	}
	a.openSettings(settingsPlayback)
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Box(c).Fill().Children(func() { a.settingsSheet(c) })
	}, 1280, 820)
	tt.Frame()
	if err := tt.Click("solo"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	clicked := false
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleSwitch && info.Name == "音量均衡" { // not the row's name, a text
			tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
			clicked = true
		}
	}
	if !clicked {
		t.Fatalf("no 音量均衡 switch among %q", tt.Texts())
	}
	tt.Frame()
	if !on || !a.level || !a.currentPrefs().Level {
		t.Fatalf("switched on: platform %v, app %v, saved %v", on, a.level, a.currentPrefs().Level)
	}
	on = false
	a.applyPrefs(a.currentPrefs())
	if !on {
		t.Fatal("the next run does not tell the platform to level")
	}
}
