package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/site"
)

// A live danmaku under the pointer stops there with its bar, whose
// 屏蔽发送者 blocks who sent it, and it then shows no more.
func TestDanmakuHover(t *testing.T) {
	a := &App{}
	d := newLiveDanmaku(&a.danmaku)
	said := ""
	host := dmHost{app: a, say: func(s string) { said = s }}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Box(c).Fill().Background(ui.RGB(40, 60, 80)).Children(func() {
			d.view(c, host)
		})
	}, 640, 360)
	d.add(site.Danmaku{User: "路人甲", Text: "这波操作太秀了", Color: 0xFFFFFF}, time.Now().Add(-3*time.Second))
	d.addMine("我发的弹幕", nil, time.Now().Add(-2*time.Second))
	tt.Frame()
	tt.Frame()
	if len(d.hov.hits) != 2 {
		t.Fatalf("hits %d, want 2", len(d.hov.hits))
	}
	h := d.hov.hits[0]
	tt.Move(h.r.X+h.r.W/2, h.r.Y+h.r.H/2)
	tt.Frame()
	tt.Frame()
	if !d.hov.on || d.hov.user != "路人甲" {
		t.Fatalf("not held: %+v", d.hov)
	}
	before := d.hov.hits[0].r.X
	time.Sleep(150 * time.Millisecond)
	tt.Frame()
	if x := d.hov.hits[0].r.X; x != before {
		t.Fatalf("held one moved from %v to %v", before, x)
	}
	shotTo(t, tt, "danmaku-hover.png")
	if err := tt.Click("屏蔽发送者"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !slices.Contains(a.danmaku.Block, "路人甲") || said == "" {
		t.Fatalf("block %v, said %q", a.danmaku.Block, said)
	}
	tt.Frame()
	for _, h := range d.hov.hits {
		if h.user == "路人甲" {
			t.Fatal("a blocked sender's danmaku still shows")
		}
	}
}

// One's own danmaku shows at once and framed, and the room's echo of it
// is left out.
func TestLiveDanmakuMine(t *testing.T) {
	d := newLiveDanmaku(&danmakuPrefs{HideScroll: true})
	now := time.Now()
	d.addMine("hi", nil, now)
	d.add(site.Danmaku{Text: "hi"}, now.Add(time.Second))
	if len(d.flying) != 1 || !d.flying[0].mine {
		t.Fatalf("flying %+v, want only one's own", d.flying)
	}
}

func TestDanmakuHidden(t *testing.T) {
	st := &danmakuPrefs{HideTop: true, HideColor: true}
	for _, c := range []struct {
		mode  int
		color uint32
		want  bool
	}{{1, 0xFFFFFF, false}, {5, 0xFFFFFF, true}, {4, 0xFFFFFF, false}, {1, 0xFF0000, true}, {1, 0, false}} {
		if got := st.hidden(c.mode, c.color); got != c.want {
			t.Errorf("hidden(%d, %06x) = %v, want %v", c.mode, c.color, got, c.want)
		}
	}
}

// 弹幕密度 leaves out those past its limit, but never one's own.
func TestPlaceScrollingLimit(t *testing.T) {
	slots := make([]scrollSlot, 5)
	for i := range slots {
		slots[i] = scrollSlot{at: time.Duration(i) * time.Millisecond, w: 40, lane: laneUnset}
	}
	slots[4].mine = true
	placeScrolling(slots, 4, 800, danmakuScroll, 8)
	got := []int{}
	for _, s := range slots {
		got = append(got, s.lane)
	}
	if !slices.Equal(got, []int{0, 1, laneDropped, laneDropped, 2}) {
		t.Fatalf("lanes %v", got)
	}
}

// 弹幕密度 spreads those it keeps from a busy room evenly, rather than
// filling the screen at once and then leaving it empty for a crossing.
func TestPlaceScrollingLimitEven(t *testing.T) {
	const lanes, limit = 10, 10
	slots := make([]scrollSlot, 300) // ten a second for 30 s
	for i := range slots {
		slots[i] = scrollSlot{at: time.Duration(i) * 100 * time.Millisecond, w: 40, lane: laneUnset}
	}
	placeScrolling(slots, lanes, 800, danmakuScroll, limit)
	second := make([]int, 30)
	for _, s := range slots {
		if s.lane >= 0 {
			second[s.start/time.Second]++
		}
	}
	window := int(danmakuScroll / 4 / time.Second)
	for i := 0; i+window <= len(second); i++ {
		n := 0
		for _, c := range second[i : i+window] {
			n += c
		}
		if n == 0 || n > (limit+3)/4 {
			t.Fatalf("%d set off in seconds %d-%d (per second %v)", n, i, i+window, second)
		}
	}
}

func TestDanmakuSettingsMenu(t *testing.T) {
	a := &App{}
	var b barState
	b.dmSetOpen = true
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Column(c).Fill().Background(ui.RGB(30, 30, 30)).Justify(ui.End).Padding(10).Children(func() {
			ui.Row(c).Height(44).Children(func() { barDanmakuSettings(c, a, &b) })
		})
	}, 380, 620)
	for range 5 {
		tt.Frame()
		tt.Advance(100 * time.Millisecond)
	}
	shotTo(t, tt, "danmaku-settings.png")
	if err := tt.Click("顶部"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.danmaku.HideTop {
		t.Fatal("顶部 not hidden after its chip")
	}
}

// With 弹幕可选中 off, the pointer goes through a danmaku: none is held.
func TestDanmakuNoSelect(t *testing.T) {
	a := &App{}
	a.danmaku.NoSelect = true
	d := newLiveDanmaku(&a.danmaku)
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Box(c).Fill().Children(func() { d.view(c, dmHost{app: a, say: func(string) {}}) })
	}, 640, 360)
	d.add(site.Danmaku{User: "路人甲", Text: "这波操作太秀了"}, time.Now().Add(-3*time.Second))
	tt.Frame()
	tt.Frame()
	h := d.hov.hits[0]
	tt.Move(h.r.X+h.r.W/2, h.r.Y+h.r.H/2)
	tt.Frame()
	tt.Frame()
	if d.hov.on {
		t.Fatal("a danmaku was held with 弹幕可选中 off")
	}
}

// The top lane starts below the overlays' title and buttons, so a click
// meant for them never lands on a danmaku; one under the shade is still
// held and copied, and the buttons still take their clicks.
func TestDanmakuUnderHUD(t *testing.T) {
	a := &App{}
	d := newLiveDanmaku(&a.danmaku)
	said, pressed, copied := "", false, ""
	var bar ui.Rect
	host := dmHost{app: a, say: func(s string) { said = s }}
	defer func(f func(string)) { copyText = f }(copyText)
	copyText = func(s string) { copied = s }
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Box(c).Fill().Background(ui.RGB(40, 60, 80)).Children(func() {
			d.view(c, host)
			buttons := hudTop(c, true, nil, false, func() { hudTitle(c, "直播间标题") }, func() {
				if iconButton(c.Key("hud-test"), iconHome, "HUD 按钮", nil).Clicked() {
					pressed = true
				}
			})
			d.hov.avoid(buttons)
			bar = buttons
		})
	}, 640, 360)
	d.add(site.Danmaku{User: "路人甲", Text: "这条在 HUD 下面", Color: 0xFFFFFF}, time.Now().Add(-3*time.Second))
	tt.Frame()
	tt.Frame()
	if len(d.hov.hits) != 1 || bar.H == 0 || d.hov.hits[0].r.Y < bar.Y+bar.H {
		t.Fatalf("hits %+v, want one in the top lane, below the HUD's buttons %+v", d.hov.hits, bar)
	}
	h := d.hov.hits[0]
	tt.Move(h.r.X+h.r.W/2, h.r.Y+h.r.H/2)
	tt.Frame()
	tt.Frame()
	if !d.hov.on {
		t.Fatal("a danmaku under the HUD was not held")
	}
	if err := tt.Click("复制弹幕"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if said != "弹幕已复制" || copied != "这条在 HUD 下面" {
		t.Fatalf("said %q, copied %q after 复制弹幕", said, copied)
	}
	if err := tt.Click("HUD 按钮"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !pressed {
		t.Fatal("the HUD's button lost its click to the danmaku")
	}
}
