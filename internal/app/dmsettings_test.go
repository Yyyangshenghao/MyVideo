package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The players' danmaku menu: its segments choose 弹幕密度 and toggle
// 屏蔽类型.
func TestDanmakuMenu(t *testing.T) {
	a := &App{}
	a.danmaku.Opacity = 0.5
	b := &barState{dmSetOpen: true}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Column(c).Fill().Background(ui.RGB(30, 30, 30)).Justify(ui.End).Padding(10).Children(func() {
			ui.Row(c).Height(44).Children(func() {
				ui.Spacer(c)
				barDanmakuSettings(c, a, b)
				ui.Box(c).Width(120)
			})
		})
	}, 420, 600)
	for range 5 {
		tt.Frame()
		tt.Advance(100 * time.Millisecond)
	}
	shotTo(t, tt, "dm-menu.png")
	if err := tt.Click("适中"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.danmaku.Density != 2 {
		t.Fatalf("density %v after 适中, want 2", a.danmaku.Density)
	}
	if err := tt.Click("顶部"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.danmaku.HideTop {
		t.Fatal("顶部 not hidden after its click")
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	shotTo(t, tt, "dm-menu-after.png")

	// 更多弹幕设置 slides to its page in the menu, not to 设置.
	if err := tt.Click("更多弹幕设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	shotTo(t, tt, "dm-menu-sliding.png")
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if b.dmPage != 1 || !b.dmSetOpen || a.overlay == overlaySettings {
		t.Fatalf("page %d, open %v, overlay %v after 更多弹幕设置", b.dmPage, b.dmSetOpen, a.overlay)
	}
	in, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("no 屏蔽词 field")
	}
	tt.ClickAt(in.Bounds.X+in.Bounds.W/2, in.Bounds.Y+in.Bounds.H/2)
	tt.Frame()
	tt.Type("剧透")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(a.danmaku.Block) != 1 || a.danmaku.Block[0] != "剧透" {
		t.Fatalf("blocked %v, want [剧透]", a.danmaku.Block)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	shotTo(t, tt, "dm-menu-more.png")

	// The font's own panel opens over the menu without closing it.
	f, ok := tt.AccessByRole(ui.RoleButton, "弹幕字体")
	if !ok {
		t.Fatal("no 弹幕字体 picker")
	}
	tt.ClickAt(f.Bounds.X+f.Bounds.W/2, f.Bounds.Y+f.Bounds.H/2)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	shotTo(t, tt, "dm-menu-font.png")
	if names := fontNames(); len(names) > 0 {
		tt.Type(names[0])
		tt.Frame()
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		if a.danmaku.Font != names[0] || !b.dmSetOpen {
			t.Fatalf("font %q, menu open %v; want %q, open", a.danmaku.Font, b.dmSetOpen, names[0])
		}
	}

	if err := tt.Click("返回"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if b.dmPage != 0 || !b.dmSetOpen {
		t.Fatalf("page %d, open %v after 返回", b.dmPage, b.dmSetOpen)
	}
}

// 描边类型: each of 重墨, 描边 and 45°投影 draws, over light and dark, and
// the menu's segments choose it.
func TestDanmakuEdges(t *testing.T) {
	styles := []danmakuPrefs{{Edge: edgeHeavy}, {Edge: edgeStroke}, {Edge: edgeShadow}}
	texts := make([]dmTexts, len(styles))
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: 0, Y: 0, W: r.W / 2, H: r.H}, ui.RGB(235, 225, 200), 0)
			p.Fill(ui.Rect{X: r.W / 2, Y: 0, W: r.W / 2, H: r.H}, ui.RGB(40, 60, 90), 0)
			for i := range styles {
				y := 20 + float32(i)*50
				texts[i].begin(&styles[i], 25, 0.9)
				drawDanmaku(p, 20, y, texts[i].get("白色弹幕 Hello 666", 0xFFFFFF), 0.9, false, false, false)
				drawDanmaku(p, 300, y, texts[i].get("黄色弹幕 太秀了", 0xFFE040), 0.9, false, false, false)
			}
		})
	}, 560, 170)
	tt.Frame()
	shotTo(t, tt, "dm-edges.png")

	a := &App{}
	b := &barState{dmSetOpen: true}
	tm := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Column(c).Fill().Justify(ui.End).Padding(10).Children(func() {
			ui.Row(c).Height(44).Children(func() {
				ui.Spacer(c)
				barDanmakuSettings(c, a, b)
				ui.Box(c).Width(120)
			})
		})
	}, 420, 600)
	tm.Frame()
	tm.Advance(400 * time.Millisecond)
	tm.Frame()
	if tm.HasText("描边类型") {
		t.Fatal("描边类型 on the menu's first page, want it with 弹幕字体")
	}
	if err := tm.Click("更多弹幕设置"); err != nil {
		t.Fatal(err)
	}
	tm.Frame()
	tm.Advance(400 * time.Millisecond)
	tm.Frame()
	if err := tm.Click("45°投影"); err != nil {
		t.Fatal(err)
	}
	tm.Frame()
	if a.danmaku.Edge != edgeShadow {
		t.Fatalf("edge %v after 45°投影, want %v", a.danmaku.Edge, edgeShadow)
	}
	tm.Advance(300 * time.Millisecond)
	tm.Frame()
	shotTo(t, tm, "dm-menu-edge.png")
}
