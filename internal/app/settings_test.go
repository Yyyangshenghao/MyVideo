package app

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// swipeFilterVOD is a platform's videos whose swipe feed can be filtered, as
// Douyin's.
type swipeFilterVOD struct{ fakeVOD }

func (swipeFilterVOD) SetFeedFilter(vod.FeedFilter) {}

// 设置 grows with the window, up to where its rows would run too long,
// and never past the window's edges.
func TestSettingsSize(t *testing.T) {
	for _, tc := range []struct{ w, h, cw, ch float32 }{
		{800, 540, 720, 480},     // a small window: as it was
		{1280, 820, 1080, 705.2}, // most of a big one
		{2560, 1440, 1080, 780},  // capped
		{700, 500, 652, 452},     // clear of the edges of one smaller still
	} {
		cw, ch := settingsSize(tc.w, tc.h)
		if math.Abs(float64(cw-tc.cw)) > 0.01 || math.Abs(float64(ch-tc.ch)) > 0.01 {
			t.Errorf("%v×%v: card %v×%v, want %v×%v", tc.w, tc.h, cw, ch, tc.cw, tc.ch)
		}
	}
}

// Each platform has its page under 平台 at 设置's left, with the settings
// of what it can do — a live room's quality, a video's, 推荐过滤 for the
// one whose feed filters — and 播放 no longer lists them by platform.
func TestSettingsPlatformPages(t *testing.T) {
	a := testApp(t)
	a.vods[1].p = swipeFilterVOD{fakeVOD{id: "solo"}}
	a.applyPrefs(prefs{})
	a.openSettings(settingsPlayback)
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Box(c).Fill().Children(func() { a.settingsSheet(c) })
	}, 1280, 820)
	tt.Frame()
	for _, s := range []string{"通用", "平台", "虎牙", "哔哩哔哩", "solo"} {
		if !tt.HasText(s) {
			t.Fatalf("设置's left lacks %q: %v", s, tt.Texts())
		}
	}
	if tt.HasText("默认清晰度") {
		t.Fatal("播放 still lists the platforms' qualities")
	}
	shotTo(t, tt, "settings-playback.png")

	click := func(s string) {
		t.Helper()
		if err := tt.Click(s); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Advance(300 * time.Millisecond) // the left's rows fade to their new looks
		tt.Frame()
	}
	click("哔哩哔哩")
	if a.settingsPlatform() != a.platforms[1] {
		t.Fatalf("page of %v, want bilibili", a.settingsPlat)
	}
	if !tt.HasText("直播") || !tt.HasText("视频") || tt.HasText("推荐过滤") {
		t.Fatalf("bilibili's page: %v", tt.Texts())
	}
	shotTo(t, tt, "settings-platform.png")
	click("蓝光")
	if a.liveQualityFor("bilibili") != "蓝光" {
		t.Fatalf("live quality %q, want 蓝光", a.liveQualityFor("bilibili"))
	}

	click("solo")
	if !tt.HasText("推荐过滤") {
		t.Fatalf("solo's page lacks 推荐过滤: %v", tt.Texts())
	}
	if tt.HasText("蓝光") {
		t.Fatal("solo, without live rooms, offers a live quality")
	}

	// Closed and opened again, 设置 is where it was left; a section of
	// 通用 takes the place of the platform.
	a.closeSettings()
	a.reopenSettings()
	if a.settingsPlatform() != a.platforms[2] {
		t.Fatalf("reopened at %q, want solo", a.settingsPlat)
	}
	tt.Frame()
	click("弹幕")
	if a.settingsPlatform() != nil || a.settingsTab != settingsDanmaku {
		t.Fatalf("at %q/%d, want 弹幕", a.settingsPlat, a.settingsTab)
	}
}
