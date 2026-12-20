package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Each platform's brand color is the accent of what shows it; one
// without keeps the near white, and a change of font reaches them.
func TestThemeForPlatform(t *testing.T) {
	if got := themeFor("bilibili").Accent; got != ui.Hex("#FB7299") {
		t.Errorf("bilibili's accent %v", got)
	}
	if got := themeFor("huya").AccentText; got != ui.Hex("#121212") {
		t.Errorf("huya's text on its accent %v, want near black on the orange", got)
	}
	if themeFor("nowhere") != appTheme {
		t.Error("a platform without a brand color did not keep appTheme")
	}
	defer setAppFont(appTheme.Font)
	setAppFont("Test Font")
	if f := themeFor("douyin").Font; f != "Test Font" {
		t.Errorf("douyin's theme kept font %q after the change", f)
	}
}

// shownHUD builds sc whole and shows its HUD.
func shownHUD(sc hudScenario) *ui.Tester {
	tt := ui.NewTester(sc.view, sc.w, sc.h)
	tt.Frame()
	tt.Move(float32(sc.w)/3, float32(sc.h)/2)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	return tt
}

// A player says which platform plays, under its title, and colors the
// played part of the progress in that platform's color.
func TestHUDShowsPlatform(t *testing.T) {
	tt := shownHUD(liveScenario(t))
	if _, ok := accessNamed(tt, "虎牙"); !ok {
		t.Error("the live window does not say it is 虎牙")
	}

	if _, ok := accessNamed(shownHUD(videoScenario(t, "抖音刷视频", true, false, false)), "douyin"); !ok {
		t.Error("the swipe page does not say its platform")
	}
	// A swiped room keeps its live badge at the top left, where the
	// platform would be.
	if _, ok := accessNamed(shownHUD(roomScenario(t, false)), "douyin"); ok {
		t.Error("the platform over a swiped room's live badge")
	}

	sc := videoScenario(t, "B 站视频", false, false, false)
	stage := sc.view
	sc.view = func(c *ui.Context) { // as videoWindow.view themes it
		ui.Themed(c, themeFor("bilibili")).Fill().Children(func() { stage(c) })
	}
	tt = shownHUD(sc)
	if _, ok := accessNamed(tt, "bilibili"); !ok { // hudVOD is named by its id
		t.Error("the video window does not say its platform")
	}
	seek, ok := accessNamed(tt, "进度")
	if !ok {
		t.Fatal("no 进度")
	}
	b := seek.Bounds
	px := tt.Image().RGBAAt(int(b.X+b.W*0.1), int(b.Y+b.H/2)) // 1:00 of 5:00 played
	want := themeFor("bilibili").Accent
	near := func(a, b uint8) bool { return int(a)-int(b) < 12 && int(b)-int(a) < 12 }
	if !near(px.R, want.R) || !near(px.G, want.G) || !near(px.B, want.B) {
		t.Errorf("the played part is %v, want bilibili's %v", px, want)
	}
}

// A paused room's way on is a disc as large as a key's flash, not a
// button lost in the middle of the picture.
func TestResumeDiscSize(t *testing.T) {
	tt := shownHUD(livePausedScenario(t))
	var found bool
	for _, info := range tt.AccessAll() {
		if info.Name == "继续播放" {
			found = true
			if info.Bounds.W < 60 {
				t.Errorf("继续播放 is %v wide", info.Bounds.W)
			}
		}
	}
	if !found {
		t.Fatal("no 继续播放")
	}
}

// accessNamed is what is named name for assistive technology in tt.
func accessNamed(tt *ui.Tester, name string) (ui.AccessInfo, bool) {
	for _, info := range tt.AccessAll() {
		if info.Name == name {
			return info, true
		}
	}
	return ui.AccessInfo{}, false
}
