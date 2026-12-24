package app

import (
	"context"
	"image/color"
	"math"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"myvideo/internal/site"
	"myvideo/internal/vod"
)

// MYVIDEO_LIGHT=1 runs the tests in 浅色, for their pictures
// (MYVIDEO_SHOTS); a few that look for the dark's own colors fail in it.
func init() { setLight(os.Getenv("MYVIDEO_LIGHT") != "") }

// inTheme puts the app in the light theme or the dark for the test.
func inTheme(t *testing.T, light bool) {
	was := !appTheme.Dark
	setLight(light)
	t.Cleanup(func() { setLight(was) })
}

// fakeSystem stands for the system's appearance, dark or not as *dark
// says, and reports what the app asked it to use.
func fakeSystem(t *testing.T, dark *bool) *mygo.ThemeSource {
	is, set := systemIsDark, setThemeSource
	t.Cleanup(func() { systemIsDark, setThemeSource = is, set })
	source := new(mygo.ThemeSource)
	systemIsDark = func() bool { return *dark }
	setThemeSource = func(s mygo.ThemeSource) { *source = s }
	return source
}

// 主题 is dark until chosen, changes at once, is kept, and as 跟随系统
// goes with the system.
func TestThemeChoice(t *testing.T) {
	inTheme(t, false)
	dark := false // a light system
	source := fakeSystem(t, &dark)
	a := testApp(t)
	a.applyPrefs(prefs{})
	a.applyTheme()
	if appTheme != darkTheme || *source != mygo.ThemeDark {
		t.Fatalf("on a light system, before any choice: dark %v, source %q; want the dark", appTheme.Dark, *source)
	}
	a.openSettings(settingsAppearance)
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Box(c).Fill().Children(func() { a.settingsSheet(c) })
	}, 1000, 700)
	choose := func(name, kept string, want *ui.Theme) {
		t.Helper()
		tt.Frame()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if appTheme != want || playerTheme.Dark != want.Dark {
			t.Errorf("%s: dark %v, want %v", name, appTheme.Dark, want.Dark)
		}
		if got := loadPrefs(a.prefsFile).Theme; got != kept {
			t.Errorf("%s: kept %q, want %q", name, got, kept)
		}
	}
	choose("浅色", themeLight, lightTheme)
	if *source != mygo.ThemeLight {
		t.Errorf("浅色: source %q", *source)
	}
	dark = true
	a.systemThemeChanged()
	if appTheme != lightTheme {
		t.Error("浅色 went dark with the system")
	}
	choose("跟随系统", themeSystem, darkTheme)
	dark = false
	a.systemThemeChanged()
	if appTheme != lightTheme || *source != mygo.ThemeSystem {
		t.Errorf("跟随系统 did not go light with the system (source %q)", *source)
	}
	choose("深色", "", darkTheme)

	b := testApp(t)
	b.applyPrefs(prefs{Theme: "乱写"})
	b.applyTheme()
	if appTheme != darkTheme {
		t.Error("a theme that is none did not fall back to the dark")
	}
}

// contrast is WCAG's, of fg on bg.
func contrast(fg, bg ui.Color) float64 {
	lum := func(c ui.Color) float64 {
		f := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*f(c.R) + 0.7152*f(c.G) + 0.0722*f(c.B)
	}
	a, b := lum(fg.Over(bg)), lum(bg)
	return (max(a, b) + 0.05) / (min(a, b) + 0.05)
}

// What is written reads on what it is written on, in either theme.
func TestThemesRead(t *testing.T) {
	for _, tc := range []struct {
		name string
		t    *ui.Theme
	}{{"深色", darkTheme}, {"浅色", lightTheme}} {
		in := inksIn(tc.t)
		check := func(what string, fg, bg ui.Color, least float64) {
			t.Helper()
			if got := contrast(fg, bg); got < least {
				t.Errorf("%s %s: contrast %.2f, want %.1f", tc.name, what, got, least)
			}
		}
		for _, bg := range []ui.Color{tc.t.Background, tc.t.Surface, in.panel, in.pop, in.well} {
			check("text", tc.t.Text, bg, 7)
			check("muted", tc.t.TextMuted, bg, 4.5)
			check("faint", in.faint, bg, 3)
		}
		check("topic", in.topic, in.panel, 4.5)
		check("bilibili link", in.biliLink, in.panel, 4.5)
		check("danger", tc.t.Danger, in.pop, 4.5)
		check("inverse", tc.t.InverseText, tc.t.Inverse, 7)
		for id, s := range chatStyles {
			check(id+" name", s.on(tc.t).name, in.panel, 4.5)
		}
	}
}

// In 浅色 the browser and a player's side panel are light, and what is
// over the picture is as in the dark: light on it, and in reach.
func TestLightWindows(t *testing.T) {
	inTheme(t, true)
	at := func(tt *ui.Tester, x, y int) color.RGBA { return tt.Image().RGBAAt(x, y) }
	is := func(p color.RGBA, c ui.Color) bool { return p.R == c.R && p.G == c.G && p.B == c.B }
	show := func(tt *ui.Tester) {
		tt.Frame()
		tt.Move(300, 360)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
	}

	a := testApp(t)
	a.searchLog = loadSearchLog(t.TempDir() + "/searches.json")
	a.cur = a.platforms[1]
	a.cur.showSearch(false)
	tt := ui.NewTester(a.view, 1180, 780)
	show(tt)
	shotTo(t, tt, "light-browser.png")
	if p := at(tt, 600, 700); !is(p, lightTheme.Background) {
		t.Errorf("the browser's canvas is %v", p)
	}

	v := vod.Video{ID: "v1", Title: "测试视频", Author: vod.Author{Name: "作者"}}
	vw := &videoWindow{app: a, st: &vodState{p: hudVOD{id: "bilibili"}}, key: "k", video: v, volume: 1, speed: 1,
		detail: &vod.Detail{Video: v}, player: fakePlayer(true), ctx: context.Background(), sidebar: true}
	pw := &playerWindow{app: a, site: hudSite{}, room: site.Room{ID: "1", Title: "测试直播", User: "主播"}, volume: 1,
		chat: newLiveDanmaku(&a.danmaku), player: fakePlayer(false), side: true}
	for _, tc := range []struct {
		name string
		view func(*ui.Context)
	}{{"video", vw.view}, {"live", pw.view}} {
		tt := ui.NewTester(tc.view, hudTestW, 720)
		show(tt)
		shotTo(t, tt, "light-"+tc.name+".png")
		if p := at(tt, hudTestW-60, 660); !is(p, lightInks.panel) {
			t.Errorf("%s: the side panel is %v", tc.name, p)
		}
		if p := at(tt, hudTestW-6, 360); !is(p, lightInks.gutter) {
			t.Errorf("%s: round the side panel is %v", tc.name, p)
		}
		if p := at(tt, 300, 360); !is(p, colSidebar) {
			t.Errorf("%s: the picture's ground is %v", tc.name, p)
		}
		if reached := checkReach(t, tt); !slicesContainsPrefix(reached, "静音") {
			t.Errorf("%s: no 静音 among %q", tc.name, reached)
		}
		checkBright(t, tt, hudTestW)

		// The menus rising from its bar are dark too.
		if r, ok := tt.Find("静音（M）"); ok {
			tt.Move(r.X+r.W/2, r.Y+r.H/2)
		}
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		if r, ok := tt.Find("音量"); !ok {
			t.Errorf("%s: no volume over the speaker", tc.name)
		} else if p := at(tt, int(r.X)+2, int(r.Y+r.H/2)); !is(p, darkInks.pop) {
			t.Errorf("%s: the volume's ground is %v", tc.name, p)
		}
	}

	// The picture viewer is dark with light buttons, over a light app too.
	vw.viewer = picViewer{open: true, pics: []vod.Picture{{}}}
	tt = ui.NewTester(vw.view, hudTestW, 720)
	show(tt)
	b, ok := accessNamed(tt, "在浏览器中打开")
	if !ok {
		t.Fatal("no picture viewer")
	}
	most := uint8(0)
	for y := int(b.Bounds.Y); y < int(b.Bounds.Y+b.Bounds.H); y++ {
		for x := int(b.Bounds.X); x < int(b.Bounds.X+b.Bounds.W); x++ {
			most = max(most, at(tt, x, y).R)
		}
	}
	if most < 200 {
		t.Errorf("the viewer's button is dark on the dark: its brightest is %d of 255", most)
	}
}
