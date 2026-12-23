package app

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/site"
	"myvideo/internal/vod"
)

func TestZoomOfWindow(t *testing.T) {
	for _, tc := range []struct {
		name  string
		s     windowSize
		least windowSize
		scale float32
		want  float32
	}{
		{"as first opened", windowSize{1180, 780}, browserLeast, 1, 1},
		{"a big window alone zooms nothing", windowSize{3840, 2160}, browserLeast, 1, 1},
		{"a size not known yet", windowSize{}, browserLeast, 1.5, 1},
		{"chosen larger", windowSize{1920, 1080}, browserLeast, 1.25, 1.25},
		{"chosen smaller", windowSize{1180, 780}, browserLeast, 0.8, 0.8},
		{"chosen larger in a small window: as far as it fits", windowSize{864, 600}, browserLeast, 1.5, 1.2},
		{"chosen larger in the smallest", browserLeast, browserLeast, 1.5, 1},
		{"chosen larger in 小窗", windowSize{480, 270}, videoLeast, 1.5, 1},
	} {
		if got := tc.least.zoom(tc.s, 1, tc.scale); math.Abs(float64(got-tc.want)) > 0.001 {
			t.Errorf("%s: zoom %v, want %v", tc.name, got, tc.want)
		}
	}
	// Whatever the size, the zoom settles at once: asked again as zoomed, by
	// the size as rounded through that zoom, it stays (a window that went
	// back and forth would draw for ever).
	cur := float32(1)
	for w := float32(700); w < 1600; w += 0.7 {
		s := windowSize{w, w * 480 / 720}
		cur = browserLeast.zoom(s, cur, 2)
		if again := browserLeast.zoom(windowSize{s.w / cur * cur, s.h / cur * cur}, cur, 2); again != cur {
			t.Fatalf("window %v: zoom %v, then %v", s, cur, again)
		}
	}
}

func TestLightsInset(t *testing.T) {
	for _, tc := range []struct {
		height int
		zoom   float32
		want   float64
	}{{titleBarH, 1, 18}, {hudBarH, 1, 16}, {titleBarH, 1.5, 31}} { // the first two are framed's
		if got := lightsInset(tc.height, tc.zoom); got != tc.want {
			t.Errorf("row %d zoomed %v: %v, want %v", tc.height, tc.zoom, got, tc.want)
		}
	}
}

// Each window's own view zooms its content to 界面大小, whatever its size.
func TestWindowsZoomTheirContent(t *testing.T) {
	a := testApp(t)
	a.searchLog = loadSearchLog(t.TempDir() + "/searches.json")
	a.cur = a.platforms[1]
	a.cur.showSearch(false)
	v := vod.Video{ID: "v1", Title: "测试视频", Author: vod.Author{Name: "作者"}}
	st := &vodState{p: hudVOD{id: "bilibili"}}
	vw := &videoWindow{app: a, st: st, key: "k", video: v, volume: 1, speed: 1,
		detail: &vod.Detail{Video: v}, player: fakePlayer(true), ctx: context.Background()}
	pw := &playerWindow{app: a, site: hudSite{}, room: site.Room{ID: "1", Title: "测试直播", User: "主播"}, volume: 1,
		chat: newLiveDanmaku(&a.danmaku), player: fakePlayer(false)}
	sw := &swipePane{a: a, st: st, list: &videoList{started: true}}
	for _, tc := range []struct {
		name string
		view func(*ui.Context)
	}{
		{"主窗口", a.view},
		{"视频窗口", vw.view},
		{"直播窗口", pw.view},
		{"刷视频窗口", sw.view},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var zoom float32
			tt := ui.NewTester(func(c *ui.Context) {
				tc.view(c)
				zoom = c.Zoom()
			}, 1180, 780)
			for _, s := range []struct {
				w, h, scale int
				want        float32
			}{{1180, 780, 100, 1}, {2560, 1440, 100, 1}, {2560, 1440, 150, 1.5}, {1180, 780, 90, 0.9}} {
				a.uiScale = s.scale
				tt.SetSize(s.w, s.h)
				tt.Move(float32(s.w)/3, float32(s.h)/2)
				tt.Frame()
				tt.Advance(time.Second)
				tt.Frame()
				if math.Abs(float64(zoom-s.want)) > 0.001 {
					t.Errorf("%d×%d at %d%%: zoomed %v, want %v", s.w, s.h, s.scale, zoom, s.want)
				}
				shotTo(t, tt, "zoom-"+tc.name+"-"+fmt.Sprint(s.w, "-", s.scale)+".png")
			}
		})
	}
}

// 界面大小 is chosen in 设置 › 外观 or by keys, in every window, and kept.
func TestUIScale(t *testing.T) {
	a := testApp(t)
	a.sites, a.searchLog = map[string]*siteState{}, loadSearchLog("")
	a.applyPrefs(prefs{})
	a.cur = a.platforms[1]
	a.cur.showSearch(false)
	var zoom float32
	tt := ui.NewTester(func(c *ui.Context) {
		a.view(c)
		zoom = c.Zoom()
	}, 1180, 780)
	check := func(what string, want int) {
		t.Helper()
		tt.Frame()
		if a.scale() != want || math.Abs(float64(zoom)-float64(want)/100) > 0.001 {
			t.Fatalf("%s: %d%%, zoomed %v, want %d%%", what, a.scale(), zoom, want)
		}
		if kept := loadPrefs(a.prefsFile).Scale; kept != want {
			t.Fatalf("%s: settings.json keeps %d, want %d", what, kept, want)
		}
	}
	tt.Key(ui.Cmd, ui.KeyEqual)
	check("⌘=", 110)
	if !tt.HasText("界面大小 110%") {
		t.Errorf("no toast of the size: %v", tt.Texts())
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyEqual)
	check("⌘+", 125)
	tt.Key(ui.Cmd, ui.Key0)
	check("⌘0", 100)
	tt.Key(ui.Cmd, ui.KeyMinus)
	tt.Key(ui.Cmd, ui.KeyMinus)
	tt.Key(ui.Cmd, ui.KeyMinus)
	check("⌘- past the least", 80)
	if !tt.HasText("界面大小 80%") {
		t.Errorf("no toast at the least size: %v", tt.Texts())
	}
	tt.Advance(scaleToastFor + time.Second)
	tt.Frame()
	if tt.HasText("界面大小 80%") {
		t.Error("the toast stays")
	}

	a.openSettings(settingsAppearance)
	tt.Frame()
	if err := tt.Click("125%"); err != nil {
		t.Fatal(err)
	}
	check("chosen in 设置", 125)
	tt.Advance(time.Second)
	tt.Frame()
	shotTo(t, tt, "zoom-settings.png")
	tt.SetSize(720, 480)
	tt.Frame()
	shotTo(t, tt, "zoom-settings-small.png")
	for _, l := range []string{"80%", "200%"} {
		if r, ok := tt.Find(l); !ok || r.X+r.W > 696 { // the card's right edge
			t.Errorf("at the window's least size %s is at %v (%v), past the card", l, r, ok)
		}
	}
	if zoom != 1 {
		t.Errorf("at the window's least size: zoomed %v, want 1", zoom)
	}

	// Opened anew, its clock not wound on.
	tt = ui.NewTester(func(c *ui.Context) { a.view(c) }, 720, 480)
	a.closeSettings()
	a.setScale(125)
	tt.Frame()
	if !tt.HasText("界面大小 125%（窗口较小，实际 100%）") {
		t.Errorf("the toast does not tell what a small window shows: %v", tt.Texts())
	}
	shotTo(t, tt, "zoom-toast.png")

	b := testApp(t)
	b.applyPrefs(prefs{Scale: 7})
	if b.scale() != 100 {
		t.Errorf("an unknown 界面大小 is %d%%, want 100%%", b.scale())
	}
}
