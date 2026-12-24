package app

import (
	"context"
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

// noHotkeys leaves the system's keys alone for the test.
func noHotkeys(t *testing.T) {
	drop, take := dropHotkeys, takeHotkey
	t.Cleanup(func() { dropHotkeys, takeHotkey = drop, take })
	dropHotkeys, takeHotkey = func() {}, func(string, string, func()) error { return nil }
}

// The field of a 全局快捷键 starts recording from the keyboard as from a
// click, and the key that started it is not taken for one of its own.
func TestHotkeyFieldByKeyboard(t *testing.T) {
	noHotkeys(t)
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

// tabTo is Tab held a frame, as a finger holds it.
func tabTo(tt *ui.Tester) {
	tt.KeyDown(ui.KeyTab)
	tt.Frame()
	tt.KeyUp(ui.KeyTab)
	settled(tt)
}

func focusedName(tt *ui.Tester) string {
	for _, x := range tt.AccessAll() {
		if x.Focused {
			return x.Name
		}
	}
	return ""
}

// playedVOD is hudVOD, told how far a video was watched.
type playedVOD struct{ hudVOD }

func (playedVOD) ReportProgress(context.Context, string, string, time.Duration) error { return nil }

// After a click on a player's button the space bar pauses, rather than
// press the button again; a button Tab went to it presses.
func TestSpaceAfterClickPauses(t *testing.T) {
	v := vod.Video{ID: "v1", Title: "测试视频"}
	pl := fakePlayer(true)
	vw := &videoWindow{app: &App{}, st: &vodState{p: playedVOD{hudVOD{id: "bilibili"}}}, key: "k", video: v, volume: 1, speed: 1,
		detail: &vod.Detail{Video: v}, player: pl, ctx: context.Background()}
	tt := ui.NewTester(vw.view, hudTestW, 720)
	tt.Frame()
	tt.Move(300, 300)
	settled(tt)
	if err := tt.Click("静音（M）"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if !vw.muted {
		t.Fatal("the click did not mute")
	}
	was := pl.Paused()
	tt.Key(0, ui.KeySpace)
	settled(tt)
	if !vw.muted || pl.Paused() == was {
		t.Errorf("space after the click: muted %v, paused %v (was %v)", vw.muted, pl.Paused(), was)
	}
	for range 12 {
		if tabTo(tt); focusedName(tt) == "取消静音（M）" {
			break
		}
	}
	was = pl.Paused()
	tt.Key(0, ui.KeySpace)
	settled(tt)
	if vw.muted || pl.Paused() != was {
		t.Errorf("space on the button Tab went to: muted %v, paused %v (was %v)", vw.muted, pl.Paused(), was)
	}
}

// A live window's buttons let go of the focus after a click too.
func TestLiveClickLetsGo(t *testing.T) {
	pw := &playerWindow{app: &App{}, key: "huya/1", site: hudSite{}, room: site.Room{ID: "1", Title: "直播间"}, volume: 1,
		player: fakePlayer(false), chat: newLiveDanmaku(&(&App{}).danmaku)}
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(appTheme); pw.stage(c) }, hudTestW, 720)
	tt.Frame()
	tt.Move(300, 300)
	settled(tt)
	if err := tt.Click("静音（M）"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if got := focusedName(tt); !pw.muted || got == "取消静音（M）" {
		t.Errorf("after the click: muted %v, the focus on %q", pw.muted, got)
	}
}

// Tab brings a player's controls out, and rings the one it goes to.
func TestTabShowsPlayerControls(t *testing.T) {
	pw := &playerWindow{app: &App{}, key: "huya/1", site: hudSite{}, room: site.Room{ID: "1", Title: "直播间"}, volume: 1,
		player: fakePlayer(false), chat: newLiveDanmaku(&(&App{}).danmaku)}
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(appTheme); pw.stage(c) }, hudTestW, 720)
	tt.Frame()
	for range 6 {
		tt.Advance(time.Second)
		tt.Frame()
	}
	if _, ok := accessNamed(tt, "静音（M）"); ok && pw.hud.shown {
		t.Fatal("the controls show with nothing moving")
	}
	tabTo(tt)
	if !pw.hud.shown {
		t.Fatal("Tab did not bring the controls out")
	}
	for range 12 {
		if tabTo(tt); focusedName(tt) == "静音（M）" {
			break
		}
	}
	b, ok := accessNamed(tt, "静音（M）")
	if !ok || !b.Focused {
		t.Fatal("Tab never got to 静音")
	}
	ring := tt.Image().RGBAAt(int(b.Bounds.X+b.Bounds.W/2), int(b.Bounds.Y)-2)
	if ring.R < 100 {
		t.Errorf("over the button focused is %v: no ring", ring)
	}
}

// 导入设置 can be taken back while 设置 shows.
func TestImportUndo(t *testing.T) {
	noHotkeys(t)
	inTheme(t, false)
	fakeSystem(t, new(bool))
	a := testApp(t)
	a.applyPrefs(prefs{Multi: true, Quality: map[string]string{"bilibili": "720P"}})
	a.openSettings(slices.IndexFunc(settingsSections, func(s settingsSection) bool { return s.name == "关于" }))
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Box(c).Fill().Children(func() { a.settingsSheet(c) })
	}, 1280, 820)
	settled(tt)
	if _, ok := accessNamed(tt, "撤销导入"); ok {
		t.Fatal("撤销导入 with nothing imported")
	}
	a.importOver(prefs{Quality: map[string]string{"bilibili": "智能"}})
	settled(tt)
	if a.multiWindow || a.quality["bilibili"] != "智能" {
		t.Fatal("not imported")
	}
	if err := tt.Click("撤销导入"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if !a.multiWindow || a.quality["bilibili"] != "720P" {
		t.Errorf("after 撤销导入: multi %v, quality %v", a.multiWindow, a.quality)
	}
	a.importOver(prefs{})
	a.closeSettings()
	if a.importedOver != nil {
		t.Error("can still be taken back with 设置 closed")
	}
}

// Every page that lists what a platform has now can be refreshed, but for
// those that ask to sign in and 搜索.
func TestCanRefresh(t *testing.T) {
	a := testApp(t)
	auth := &fakeAuth{}
	p := a.platforms[1]
	p.live, p.vod.auth = historySite{followSite{fakeSite{id: p.id, name: p.name}}}, auth
	p.vod.feeds = map[string]*videoList{}
	for _, tc := range []struct {
		page     int
		in, want bool
	}{
		{0, false, true}, {p.feeds(), false, true}, {p.followPage(), false, false}, {p.followPage(), true, true},
		{p.historyPage(), false, false}, {p.historyPage(), true, true}, {p.pageCount(), true, false},
	} {
		p.page, auth.in = tc.page, tc.in
		if got := a.canRefresh(p); got != tc.want {
			t.Errorf("page %d, signed in %v: %v", tc.page, tc.in, got)
		}
	}
	h := a.platforms[0] // of rooms alone: no row of chips
	a.cur = h
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(appTheme); a.topBar(c, h, 20, 24) }, 900, 200)
	settled(tt)
	if _, ok := accessNamed(tt, "刷新（"+cmdName("R")+"）"); !ok {
		t.Error("no 刷新 on 虎牙's 推荐")
	}
}

// With one platform signed in and another not, 关注 offers the other.
func TestFollowsPartlySignedOut(t *testing.T) {
	a := testApp(t)
	for i, in := range []bool{true, false} {
		p := a.platforms[i]
		p.live, p.vod = followSite{fakeSite{id: p.id, name: p.name}}, &vodState{p: fakeVOD{id: p.id}, auth: &fakeAuth{in: in}}
	}
	a.follow.byPlatform = map[string]*followState{}
	a.toggleOverlay(overlayFollows)
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(appTheme); a.followsPanel(c, 24) }, 800, 600)
	settled(tt)
	_, bili := accessNamed(tt, "登录哔哩哔哩")
	_, huya := accessNamed(tt, "登录虎牙")
	if !bili || huya || !tt.HasText("登录后显示更多") {
		t.Errorf("bilibili %v, 虎牙 %v: %v", bili, huya, tt.Texts())
	}
}

// What shows on a row under the pointer alone is in its menu too.
func TestRowMenus(t *testing.T) {
	a := testApp(t)
	a.cur = a.platforms[0]
	a.watchLog = loadWatchLog("")
	a.watchLog.note(watchEntry{Platform: "bilibili", ID: "a", Title: "看过的"})
	a.follow.special = map[string]*specialFollow{}
	p := a.platforms[0]
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Column(c).Width(400).Children(func() {
			for _, e := range a.watchLog.entries() {
				a.historyRow(c, e)
			}
			r := site.Room{ID: "7", User: "主播"}
			a.followRow(c, followItem{p: p, room: r, live: true, special: a.follow.special[followKey(p.id, r.ID)]})
		})
	}, 500, 300)
	choose := func(on, item string) {
		t.Helper()
		settled(tt)
		if err := tt.RightClick(on); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(item); err != nil {
			t.Fatal(err, tt.Menu())
		}
		settled(tt)
	}
	choose("打开 看过的", "从观看记录中删除")
	if len(a.watchLog.entries()) != 0 {
		t.Error("the entry is still there")
	}
	choose("打开 主播 的直播间", "特别关注")
	s := a.follow.special[followKey(p.id, "7")]
	if s == nil || !s.Notify {
		t.Fatalf("not 特别关注: %+v", s)
	}
	choose("打开 主播 的直播间", "开播提醒")
	if s.Notify {
		t.Error("开播提醒 still on")
	}
	choose("打开 主播 的直播间", "特别关注")
	if len(a.follow.special) != 0 {
		t.Error("still 特别关注")
	}
}

// What is written on a platform's color reads, while the color itself
// stays the platform's where nothing is written on it.
func TestAccentFillReads(t *testing.T) {
	for id := range brandColors {
		th := themeFor(id)
		if got := contrast(th.AccentText, accentFill(th).rest); got < 3.5 {
			t.Errorf("%s: contrast %.2f, want 3.5", id, got)
		}
	}
	if themeFor("bilibili").Accent != colBiliPink {
		t.Error("Bilibili's accent is no longer its pink")
	}
}
