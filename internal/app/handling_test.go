package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/site"
	"myvideo/internal/vod"
)

// settled is tt after what it shows has moved into place.
func settled(tt *ui.Tester) {
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
}

// grounds are the colors at the left end of control name and just outside
// it.
func grounds(t *testing.T, tt *ui.Tester, name string) (in, out ui.Color) {
	t.Helper()
	i, ok := accessNamed(tt, name)
	if !ok {
		t.Fatalf("no %q", name)
	}
	b, img := i.Bounds, tt.Image()
	at := func(x float32) ui.Color {
		p := img.RGBAAt(int(x), int(b.Y+b.H/2))
		return ui.RGB(p.R, p.G, p.B)
	}
	return at(b.X + 4), at(b.X - 3)
}

// What can be pressed in 设置 shows as a button on its card, its row under
// the pointer or not, in either theme.
func TestSettingsControlsStandOut(t *testing.T) {
	for _, light := range []bool{false, true} {
		inTheme(t, light)
		a := testApp(t)
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(appTheme)
			ui.Box(c).Fill().Children(func() { a.settingsSheet(c) })
		}, 1280, 820)
		for name, section := range map[string]string{"跟随系统": "外观", "复制诊断信息": "关于"} {
			a.openSettings(slices.IndexFunc(settingsSections, func(s settingsSection) bool { return s.name == section }))
			tt.Move(5, 5)
			settled(tt)
			i, _ := accessNamed(tt, name)
			for _, over := range []bool{false, true} {
				if over { // the row, left of the control
					tt.Move(i.Bounds.X-20, i.Bounds.Y+i.Bounds.H/2)
					settled(tt)
				}
				in, out := grounds(t, tt, name)
				if got := contrast(in, out); got < 1.08 {
					t.Errorf("light %v, row hovered %v: %s is %v on %v, contrast %.2f", light, over, name, in, out, got)
				}
			}
		}
	}
}

// With no platform signed in 关注 offers to sign in, rather than saying
// that no one followed is on air; with one signed in it says that.
func TestFollowsSignedOut(t *testing.T) {
	a := testApp(t)
	auth := &fakeAuth{}
	p := a.platforms[1]
	p.live, p.vod.auth = followSite{fakeSite{id: p.id, name: p.name}}, auth
	a.follow.byPlatform = map[string]*followState{}
	a.toggleOverlay(overlayFollows)
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		a.followsPanel(c, 24)
	}, 800, 600)
	settled(tt)
	if _, ok := accessNamed(tt, "登录哔哩哔哩"); !ok || tt.HasText("关注的主播都没在直播") {
		t.Errorf("signed out: %v", tt.Texts())
	}
	auth.in = true
	settled(tt)
	if _, ok := accessNamed(tt, "登录哔哩哔哩"); ok || !tt.HasText("关注的主播都没在直播") {
		t.Errorf("signed in: %v", tt.Texts())
	}
}

// 清空观看记录 can be taken back while the panel shows: all of it, or what
// the filter showed; what was watched again meanwhile is kept as it is.
func TestHistoryUndo(t *testing.T) {
	a := testApp(t)
	a.watchLog = loadWatchLog("")
	at := time.Now().Add(-time.Hour)
	for i, id := range []string{"a", "b", "c"} {
		a.watchLog.note(watchEntry{Platform: "bilibili", ID: id, Title: id, Live: id == "b", At: at.Add(time.Duration(i) * time.Minute)})
	}
	ids := func() (s string) {
		for _, e := range a.watchLog.entries() {
			s += e.ID
		}
		return s
	}
	a.toggleOverlay(overlayHistory)
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		a.historyPanel(c, 24)
	}, 800, 600)
	click := func(s string) {
		t.Helper()
		settled(tt)
		if err := tt.Click(s); err != nil {
			t.Fatal(err)
		}
		settled(tt)
	}
	click("清空观看记录")
	if ids() != "" {
		t.Fatalf("left after clearing: %q", ids())
	}
	click("撤销清空")
	if ids() != "cba" {
		t.Fatalf("put back %q, want cba", ids())
	}
	click("直播")
	click("清空筛出的记录")
	if ids() != "ca" {
		t.Fatalf("left after clearing 直播: %q", ids())
	}
	a.watchLog.note(watchEntry{Live: true, Platform: "bilibili", ID: "b", Title: "新标题"})
	click("撤销清空")
	if es := a.watchLog.entries(); len(es) != 3 || es[0].Title != "新标题" {
		t.Fatalf("after watching b again: %+v", es)
	}
	click("清空筛出的记录")
	a.closeOverlay(overlayHistory)
	a.toggleOverlay(overlayHistory)
	settled(tt)
	if _, ok := accessNamed(tt, "撤销清空"); ok {
		t.Error("can still be taken back with the panel closed and opened again")
	}
}

// The right button on a card lists the ways to open it, and copies its
// link; where every click opens a window anew, there is but one way.
func TestCardMenu(t *testing.T) {
	copied := ""
	defer func(f func(string)) { copyText = f }(copyText)
	copyText = func(s string) { copied = s }
	a := &App{}
	var opened []bool // forceNew of each
	link := roomURL("huya", "123")
	tt := ui.NewTester(func(c *ui.Context) {
		a.playCard(ui.ButtonBase(c.Key("card")).Size(200, 100).Label("card"), link, func() { opened = append(opened, a.forceNew) })
	}, 400, 300)
	choose := func(s string) {
		t.Helper()
		tt.Frame()
		if err := tt.RightClick("card"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(s); err != nil {
			t.Fatal(err, tt.Menu())
		}
		tt.Frame()
	}
	choose("播放")
	choose("在新窗口播放")
	choose("复制链接")
	if !slices.Equal(opened, []bool{false, true}) || a.forceNew {
		t.Errorf("opened %v", opened)
	}
	if copied != "https://www.huya.com/123" {
		t.Errorf("copied %q", copied)
	}
	a.multiWindow, link = true, ""
	tt.Frame()
	tt.RightClick("card")
	if m := tt.Menu(); slices.Contains(m, "在新窗口播放") || slices.Contains(m, "复制链接") {
		t.Errorf("menu %q", m)
	}
}

// The links copied open what they are of.
func TestCardLinks(t *testing.T) {
	a := testApp(t)
	for _, id := range []string{"huya", "bilibili"} {
		if got, ok := a.resolveLink(roomURL(id, "660000")); !ok || got.live == nil || got.live.ID() != id || got.room != "660000" {
			t.Errorf("%s: %q resolves to %+v", id, roomURL(id, "660000"), got)
		}
	}
	if got := shareURL("bilibili", "ss28747"); got != "https://www.bilibili.com/bangumi/play/ss28747" {
		t.Errorf("a season's link is %q", got)
	}
}

// Tab reaches the cards of a page, ringing them, and Enter plays one; the
// tabs of the top bar show the focus too.
func TestKeyboardReachesCards(t *testing.T) {
	a := linkApp()
	a.sites = map[string]*siteState{}
	s := a.platforms[0].live
	l := newRoomList(nil)
	l.items = []site.Room{{ID: "1", Title: "直播的标题", User: "主播甲"}}
	l.seen["1"], l.page, l.more, l.readAt = true, 1, false, time.Now()
	tab := 0
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appTheme).Fill().Children(func() {
			ui.Row(c).Height(titleBarH).Children(func() { groupTabs(c, "tabs", &tab, "推荐", "关注") })
			a.rooms(c, s, l)
		})
	}, 1000, 600)
	settled(tt)
	b, _ := accessNamed(tt, "推荐")
	ring := func() ui.Color {
		p := tt.Image().RGBAAt(int(b.Bounds.X+b.Bounds.W/2), int(b.Bounds.Y)+10)
		return ui.RGB(p.R, p.G, p.B)
	}
	before := ring()
	var seen []string
	for range 8 {
		tt.Key(0, ui.KeyTab)
		settled(tt)
		for _, x := range tt.AccessAll() {
			if x.Focused {
				if x.Name == "推荐" && ring() == before {
					t.Error("the tab focused shows no focus")
				}
				seen = append(seen, x.Name)
			}
		}
	}
	if !slices.Contains(seen, "直播的标题") {
		t.Errorf("Tab went to %q, never to the card", seen)
	}
}

// The field of a 全局快捷键 starts recording from the keyboard as from a
// click, and the key that started it is not taken for one of its own.
func TestHotkeyFieldByKeyboard(t *testing.T) {
	defer func(f func()) { dropHotkeys = f }(dropHotkeys)
	dropHotkeys = func() {}
	for _, key := range []ui.Key{ui.KeyEnter, ui.KeySpace} {
		a := testApp(t)
		a.hotkeys = map[string]string{}
		hk := hotkeyActions[0]
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(appTheme)
			a.keyField(c, hk)
		}, 400, 200)
		tt.Frame()
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		tt.Key(0, key)
		settled(tt)
		if a.recording != hk.id || !tt.HasText("按下组合键…") || a.recordNote != "" {
			t.Errorf("%v: recording %q, note %q: %v", key, a.recording, a.recordNote, tt.Texts())
		}
		tt.Key(0, ui.KeyEscape)
		settled(tt)
		if a.recording != "" {
			t.Errorf("%v: Esc went on recording", key)
		}
	}
}

// 刷新 stands in the row of chips, clear of the covers, and reads the
// page anew.
func TestRefreshInSubBar(t *testing.T) {
	a := testApp(t)
	p := a.platforms[1]
	a.cur = p
	l := fixedList([]vod.Video{{ID: "v1", Title: "视频"}})
	p.vod.feeds = map[string]*videoList{"rec": l, "hot": fixedList(nil)}
	gs := []pageGroup{{name: "视频", pages: []int{0, 1}, labels: []string{"推荐", "热门"}}}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		a.subBar(c, p, gs)
	}, 800, 200)
	settled(tt)
	b, ok := accessNamed(tt, "刷新（"+cmdName("R")+"）")
	if !ok {
		t.Fatal("no 刷新")
	}
	if b.Bounds.Y+b.Bounds.H > subBarH || b.Bounds.X < 700 {
		t.Errorf("刷新 at %v", b.Bounds)
	}
	tt.ClickAt(b.Bounds.X+b.Bounds.W/2, b.Bounds.Y+b.Bounds.H/2)
	tt.Frame()
	if len(l.items) != 0 {
		t.Error("the list was not read anew")
	}
}

// The counts on a cover's foot read on the whitest picture.
func TestCoverShadeReads(t *testing.T) {
	const w, h = 232, 130
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Size(w, h).Background(ui.RGB(255, 255, 255)).Children(func() { coverShade(c) })
	}, w, h)
	tt.Frame()
	p := tt.Image().RGBAAt(w/2, h-14) // the middle of the line of counts
	if got := contrast(colOnMedia, ui.RGB(p.R, p.G, p.B)); got < 4.5 {
		t.Errorf("white on %v: contrast %.2f, want 4.5", p, got)
	}
}
