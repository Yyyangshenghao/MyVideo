package app

import (
	"context"
	"errors"
	"image"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/media"
	"myvideo/internal/site"
	"myvideo/internal/vod"
)

// The player windows' overlays are stacked by ZIndex, HitTest and
// PassThrough: the picture, the danmaku and their catcher, the HUD's
// shades and controls, the caption and the rail of a swiped video. A
// layer raised or a shade stretched can cover a control without anything
// else breaking (0.2.6: the caption covered the whole control bar). These
// tests build each player window whole, the HUD showing, and check that
// every control in it takes the pointer at its center.

// fakeLive is a paused, silent media.Live.
type fakeLive struct{ pos, dur time.Duration }

func (l *fakeLive) Sync()                           {}
func (l *fakeLive) Position() time.Duration         { return l.pos }
func (l *fakeLive) Duration() time.Duration         { return l.dur }
func (l *fakeLive) UntilEnd() time.Duration         { return l.dur - l.pos }
func (l *fakeLive) Seeking() bool                   { return false }
func (l *fakeLive) Seek(at time.Duration)           { l.pos = at }
func (l *fakeLive) SetSpeed(float64)                {}
func (l *fakeLive) MaxSpeed() float64               { return 4 }
func (l *fakeLive) SetMuted(bool)                   {}
func (l *fakeLive) SetVolume(float64)               {}
func (l *fakeLive) Play()                           {}
func (l *fakeLive) Pause()                          {}
func (l *fakeLive) Player() *ui.VideoPlayer         { return nil }
func (l *fakeLive) Frame() (ui.VideoFrame, error)   { return ui.VideoFrame{}, nil }
func (l *fakeLive) NewLayer() (*media.Layer, error) { return nil, errors.New("no layer in tests") }
func (l *fakeLive) UsePixels() error                { return nil }
func (l *fakeLive) Snapshot() (*image.RGBA, error)  { return nil, errors.New("no picture in tests") }
func (l *fakeLive) Close() error                    { return nil }

// fakePlayer is a player paused at 1:00 of 5:00, its picture black.
func fakePlayer(vod bool) *streamPlayer {
	return &streamPlayer{live: &fakeLive{pos: time.Minute, dur: 5 * time.Minute}, vod: vod, paused: true,
		bitmap: ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 16, 9)))}
}

// hudVOD is a platform of videos whose danmaku are the same in each
// segment, over the top and bottom lanes; the rest it does not do.
type hudVOD struct {
	vod.Provider
	id string
}

func (p hudVOD) ID() string   { return p.id }
func (p hudVOD) Name() string { return p.id }
func (p hudVOD) DanmakuSegment(ctx context.Context, partID string, i int) ([]vod.Danmaku, error) {
	var ds []vod.Danmaku
	for k := range 40 {
		ds = append(ds, vod.Danmaku{At: time.Duration(i)*6*time.Minute + time.Duration(k)*time.Second, Text: strings.Repeat("弹幕", 6), Color: 0xFFFFFF, Mode: 1 + 3*(k%3/2)})
	}
	return ds, nil
}
func (p hudVOD) DanmakuSegmentLength() time.Duration { return 6 * time.Minute }
func (p hudVOD) Profile(context.Context, string) (vod.Profile, error) {
	return vod.Profile{}, errors.New("no profile in tests")
}

// hudSite is a live platform; the rest it does not do.
type hudSite struct{ site.Site }

func (hudSite) ID() string   { return "huya" }
func (hudSite) Name() string { return "虎牙" }

// mainQueue stands for a window's Update in a test: what a goroutine hands
// it runs later on the test's own goroutine (wait, run), as on the window's
// main thread, never on the goroutine beside a frame being built.
// Running it at once there, as func(f func()) { f() } does, races.
type mainQueue struct {
	mu sync.Mutex
	fs []func()
	ch chan struct{}
}

func (q *mainQueue) update(f func()) {
	q.mu.Lock()
	q.fs = append(q.fs, f)
	if q.ch != nil {
		close(q.ch)
		q.ch = nil
	}
	q.mu.Unlock()
}

// run runs what was handed so far.
func (q *mainQueue) run() {
	q.mu.Lock()
	fs := q.fs
	q.fs = nil
	q.mu.Unlock()
	for _, f := range fs {
		f()
	}
}

// wait waits for something to be handed, then runs what was.
func (q *mainQueue) wait() {
	q.mu.Lock()
	if len(q.fs) == 0 {
		ch := make(chan struct{})
		q.ch = ch
		q.mu.Unlock()
		<-ch
	} else {
		q.mu.Unlock()
	}
	q.run()
}

// hudScenario is a player window's stage, built as its window builds it.
type hudScenario struct {
	name  string
	w, h  int
	view  func(c *ui.Context)
	after func(tt *ui.Tester) // what shows next, before the check
}

func videoScenario(t *testing.T, name string, swipe, sidebar, danmaku bool) hudScenario {
	a := &App{}
	p := hudVOD{id: "bilibili"}
	if swipe {
		p.id = "douyin"
	}
	v := vod.Video{ID: "v1", Title: "测试视频", Author: vod.Author{Name: "作者"}}
	vw := &videoWindow{app: a, st: &vodState{p: p}, key: "k", video: v, volume: 1, speed: 1, sidebar: sidebar,
		detail: &vod.Detail{Video: v, Desc: "这是一段文案 #话题"}, player: fakePlayer(true), ctx: context.Background()}
	if swipe {
		l := &videoList{}
		l.items = []vod.Video{v, {ID: "v2"}}
		vw.swipe = &swipeQueue{list: l, ready: map[string]*readyVideo{}}
	}
	var main mainQueue
	if danmaku {
		vw.danmaku = newDanmakuLayer(context.Background(), p, "p1", &a.danmaku, main.update)
		vw.danmaku.want(0)
		main.wait() // the first segment read before the window shows, as it flies from the start
	}
	return hudScenario{name: name, w: hudTestW, h: 720, view: func(c *ui.Context) {
		main.run()
		c.SetTheme(appTheme)
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() { vw.stage(c) })
	}}
}

// liveCardScenario is the swipe page at a room on air of 推荐.
func liveCardScenario(t *testing.T) hudScenario {
	a := &App{}
	p := hudVOD{id: "douyin"}
	room := vod.Video{ID: "live:7", Title: "唱歌", Author: vod.Author{Name: "主播"}, Reason: "1.2万人在看", LiveRoom: "123"}
	l := &videoList{}
	l.items = []vod.Video{{ID: "v1"}, room, {ID: "v2"}}
	vw := &videoWindow{app: a, st: &vodState{p: p}, key: "k", video: room, volume: 1, speed: 1, ctx: context.Background(),
		swipe: &swipeQueue{list: l, idx: 1, ready: map[string]*readyVideo{}}, err: errors.New("所有线路都连不上")}
	return hudScenario{name: "抖音刷视频·直播间", w: hudTestW, h: 720, view: func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() { vw.stage(c) })
	}}
}

// roomScenario is the swipe page playing a room on air of 推荐, its chat
// flying over it, and listed beside it if side.
func roomScenario(t *testing.T, side bool) hudScenario {
	vw, _ := roomWindow()
	vw.app.vods = []*vodState{{p: chatVOD{hudVOD{id: "douyin"}}}}
	vw.sidebar = side
	name := "抖音刷视频·直播"
	if side {
		name += "·侧栏"
	}
	return hudScenario{name: name, w: hudTestW, h: 720, view: func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
			vw.stage(c)
			if side {
				vw.side_(c)
			}
		})
	}, after: func(tt *ui.Tester) {
		now := time.Now()
		for i := range 30 {
			vw.room.chat.add(site.Danmaku{User: "路人", Text: strings.Repeat("弹幕", 8), Color: 0xFFFFFF}, now.Add(-time.Duration(i)*150*time.Millisecond))
		}
	}}
}

// roomOpeningScenario is a room in the swipe page as it opens: its cover,
// and the pill saying it is being entered over it.
func roomOpeningScenario(t *testing.T) hudScenario {
	vw, _ := roomWindow()
	vw.player.Close()
	vw.player, vw.status, vw.loadAt = nil, "正在进入直播间…", time.Now().Add(-time.Hour)
	return hudScenario{name: "抖音刷视频·直播间打开中", w: hudTestW, h: 720, view: func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() { vw.stage(c) })
	}, after: func(tt *ui.Tester) {
		if !tt.HasText("正在进入直播间…") {
			t.Error("no pill saying the room is being entered")
		}
	}}
}

// chatVOD is a platform whose account reads its rooms' chat, as Douyin's.
type chatVOD struct{ hudVOD }

func (chatVOD) LiveChatReader() site.DanmakuReader { return quietChat{} }

// quietChat is a room's chat that says nothing.
type quietChat struct{}

func (quietChat) ReadDanmaku(ctx context.Context, _ *site.Detail, _ func(site.Danmaku)) error {
	<-ctx.Done()
	return ctx.Err()
}

// albumScenario is a 图文 post in the swipe page, at its second picture.
func albumScenario(t *testing.T) hudScenario {
	a := &App{}
	p := hudVOD{id: "douyin"}
	v := vod.Video{ID: "a1", Title: "图文", Author: vod.Author{Name: "作者"}, Pictures: 3}
	l := &videoList{}
	l.items = []vod.Video{{ID: "v0"}, v, {ID: "v2"}}
	vw := &videoWindow{app: a, st: &vodState{p: p}, key: "k", video: v, volume: 1, speed: 1, ctx: context.Background(),
		detail: &vod.Detail{Video: v, Desc: "今天去海边看日落，风很大，浪也很大 #海边", Album: &vod.Album{Pictures: make([]vod.Picture, 3)}},
		swipe:  &swipeQueue{list: l, idx: 1, ready: map[string]*readyVideo{}}}
	vw.album = &albumShow{al: vw.detail.Album, idx: 1, paused: true}
	return hudScenario{name: "抖音刷视频·图文", w: hudTestW, h: 720, view: func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() { vw.stage(c) })
	}}
}

// authorScenario is the swipe page with the uploader's page beside it:
// their videos, the one playing and one pinned among them.
func authorScenario(t *testing.T) hudScenario {
	a := &App{}
	p := followingVOD{hudVOD{id: "douyin"}}
	v := vod.Video{ID: "v1", Title: "测试视频", Author: vod.Author{ID: "u", Name: "作者"}, Likes: 77000}
	l := &videoList{started: true}
	l.items = []vod.Video{v, {ID: "v2", Title: "置顶的", Likes: 120000, Duration: 20 * time.Minute, Pinned: true}, {ID: "v3", Title: "第三个"}}
	vw := &videoWindow{app: a, st: &vodState{p: p}, key: "k", video: v, volume: 1, speed: 1, sidebar: true,
		detail: &vod.Detail{Video: v}, player: fakePlayer(true), ctx: context.Background(),
		swipe:  &swipeQueue{list: l, ready: map[string]*readyVideo{}},
		author: &authorPage{id: "u", read: true, profile: &vod.Profile{Author: v.Author}, videos: l}}
	return hudScenario{name: "抖音刷视频·作者主页", w: hudTestW, h: 720, view: func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() { // as the window lays them
			vw.stage(c)
			vw.side_(c)
		})
	}}
}

func liveScenario(t *testing.T) hudScenario {
	a := &App{}
	pw := &playerWindow{app: a, key: "huya/1", site: hudSite{}, room: site.Room{ID: "1", Title: "直播间", User: "主播"},
		volume: 1, player: fakePlayer(false), chat: newLiveDanmaku(&a.danmaku)}
	return hudScenario{name: "直播窗口", w: hudTestW, h: 720, view: func(c *ui.Context) {
		c.SetTheme(appTheme)
		pw.stage(c)
	}, after: func(tt *ui.Tester) {
		now := time.Now()
		for i := range 30 {
			pw.chat.add(site.Danmaku{User: "路人", Text: strings.Repeat("弹幕", 8), Color: 0xFFFFFF}, now.Add(-time.Duration(i)*150*time.Millisecond))
		}
	}}
}

// liveReplayScenario is the live window playing 直播回看 15 s behind, its
// way back to the room among the controls.
func liveReplayScenario(t *testing.T) hudScenario {
	a := &App{}
	pw := &playerWindow{app: a, key: "huya/1", site: hudSite{}, room: site.Room{ID: "1", Title: "直播间", User: "主播"},
		volume: 1, player: fakePlayer(false), chat: newLiveDanmaku(&a.danmaku), behind: 15 * time.Second,
		shift: &fakeRecording{span: time.Minute}}
	return hudScenario{name: "直播窗口·回看", w: hudTestW, h: 720, view: func(c *ui.Context) {
		c.SetTheme(appTheme)
		pw.stage(c)
	}}
}

// livePausedScenario is the live window paused, its picture stopped.
func livePausedScenario(t *testing.T) hudScenario {
	a := &App{}
	pw := &playerWindow{app: a, key: "huya/1", site: hudSite{}, room: site.Room{ID: "1", Title: "直播间", User: "主播"},
		volume: 1, paused: true, still: ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 16, 9))), chat: newLiveDanmaku(&a.danmaku)}
	return hudScenario{name: "直播窗口·暂停", w: hudTestW, h: 720, view: func(c *ui.Context) {
		c.SetTheme(appTheme)
		pw.stage(c)
	}}
}

// liveSideScenario is the live window with its chat listed beside it.
func liveSideScenario(t *testing.T) hudScenario {
	a := &App{vods: []*vodState{{p: chatVOD{hudVOD{id: "huya"}}}}}
	pw := &playerWindow{app: a, key: "huya/1", site: hudSite{}, room: site.Room{ID: "1", Title: "直播间", User: "主播"},
		volume: 1, player: fakePlayer(false), chat: newLiveDanmaku(&a.danmaku), side: true}
	return hudScenario{name: "直播窗口·侧栏", w: hudTestW, h: 720, view: func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() { // as its view lays them
			pw.stage(c)
			pw.sideView(c)
		})
	}, after: func(tt *ui.Tester) {
		now := time.Now()
		for i := range 30 {
			pw.chat.add(site.Danmaku{User: "路人", Text: strings.Repeat("弹幕", 8), Color: 0xFFFFFF}, now.Add(-time.Duration(i)*150*time.Millisecond))
		}
	}}
}

// hudSender is a live platform signed in, whose chat is read and whose
// danmaku carry emoji.
type hudSender struct{ hudSite }

func (hudSender) Account() (vod.Account, bool)                        { return vod.Account{}, true }
func (hudSender) LoginQR(context.Context) (vod.QR, error)             { return vod.QR{}, nil }
func (hudSender) PollQR(context.Context, string) (vod.QRState, error) { return vod.QRWaiting, nil }
func (hudSender) ReadDanmaku(ctx context.Context, d *site.Detail, on func(site.Danmaku)) error {
	return quietChat{}.ReadDanmaku(ctx, d, on)
}
func (hudSender) Logout(context.Context) error                            { return nil }
func (hudSender) SendDanmaku(context.Context, *site.Detail, string) error { return nil }
func (hudSender) LiveEmotes(context.Context, *site.Detail) ([]site.Emote, error) {
	return []site.Emote{{Code: "/{dx", URL: "https://e/dx.png"}, {Code: "/{sh", URL: "https://e/sh.png"}}, nil
}

// liveEmoteScenario is the live window signed in, its emoji picker open
// over the danmaku field.
func liveEmoteScenario(t *testing.T) hudScenario {
	a := &App{}
	var main mainQueue
	pw := &playerWindow{app: a, key: "huya/1", site: hudSender{}, room: site.Room{ID: "1", Title: "直播间", User: "主播"},
		detail: &site.Detail{ID: "1"}, volume: 1, player: fakePlayer(false), chat: newLiveDanmaku(&a.danmaku), post: main.update}
	delete(emotePanels, "live/huya")
	return hudScenario{name: "直播窗口·表情", w: hudTestW, h: 720, view: func(c *ui.Context) {
		main.run()
		c.SetTheme(appTheme)
		pw.stage(c)
	}, after: func(tt *ui.Tester) {
		tt.Move(float32(hudTestW)/3, 360) // the HUD shows
		tt.Frame()
		if err := tt.Click("表情"); err != nil {
			t.Fatal(err)
		}
		// The panel is read off the main thread, its answer run by a frame.
		for i := 0; i < 200 && len(emotePanelFor("live/huya").items) == 0; i++ {
			time.Sleep(5 * time.Millisecond)
			tt.Frame()
		}
		tt.Frame()
		// Its emoji take the pointer while it is open (a click on the bar
		// closes it, as on anything outside it), and one clicked is
		// written into the field, the panel staying open for another.
		for _, code := range []string{"/{dx", "/{sh"} {
			if err := tt.RightClick(code); err != nil {
				t.Errorf("%q: %v", code, err)
			}
			tt.CloseMenu()
			tt.Frame()
		}
		pw.dmDraft = "好"
		if err := tt.Click("/{dx"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if pw.dmDraft != "好/{dx" || !pw.emoteOpen {
			t.Errorf("draft %q, open %v", pw.dmDraft, pw.emoteOpen)
		}
		if err := tt.Click("表情"); err != nil { // closed again, the bar is checked as ever
			t.Fatal(err)
		}
		tt.Frame()
		if pw.emoteOpen {
			t.Error("the button did not close it")
		}
	}}
}

// controlRoles are the roles of what takes a click.
var controlRoles = map[ui.Role]bool{
	ui.RoleButton: true, ui.RoleLink: true, ui.RoleCheckBox: true, ui.RoleSwitch: true,
	ui.RoleSlider: true, ui.RoleTextField: true, ui.RolePopUpButton: true, ui.RoleComboBox: true,
}

// alsoControls are named controls whose role is no control's: the seek
// bar is a box taking presses.
var alsoControls = map[string]bool{"进度": true}

// checkReach checks each control shown takes the pointer at its center,
// reporting those that do.
func checkReach(t *testing.T, tt *ui.Tester) []string {
	t.Helper()
	var reached []string
	seen := map[string]bool{}
	for _, info := range tt.AccessAll() {
		if !controlRoles[info.Role] && !alsoControls[info.Name] || info.Name == "" || info.Bounds.W <= 0 || info.Bounds.H <= 0 || seen[info.Name] {
			continue
		}
		seen[info.Name] = true
		// The secondary button checks the target as a click does, and sets
		// off nothing the controls do.
		if err := tt.RightClick(info.Name); err != nil {
			t.Errorf("%v %q: %v", info.Role, info.Name, err)
			continue
		}
		tt.CloseMenu()
		tt.Frame()
		reached = append(reached, info.Name)
	}
	return reached
}

func TestHUDControlsReachable(t *testing.T) {
	defer func(f func(string)) { copyText = f }(copyText)
	copyText = func(string) {}
	scenarios := []hudScenario{
		videoScenario(t, "抖音刷视频", true, false, false),
		videoScenario(t, "抖音刷视频·侧栏", true, true, false),
		videoScenario(t, "B 站视频·弹幕", false, false, true),
		videoScenario(t, "B 站视频·侧栏·弹幕", false, true, true),
		liveScenario(t),
		liveSideScenario(t),
		liveEmoteScenario(t),
		liveReplayScenario(t),
		livePausedScenario(t),
		liveCardScenario(t),
		roomScenario(t, false),
		roomScenario(t, true),
		roomOpeningScenario(t),
		albumScenario(t),
		authorScenario(t),
		{name: "抖音刷视频·作者直播中", w: hudTestW, h: 720, view: func() func(c *ui.Context) {
			vw := liveAuthorWindow()
			return func(c *ui.Context) {
				c.SetTheme(appTheme)
				ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() { vw.stage(c); vw.side_(c) })
			}
		}()},
	}
	// Each must show at least these, or the check proves nothing.
	want := map[string][]string{
		"抖音刷视频":        {"进度", "播放", "上一条（↑）", "下一条（↓）", "回到主窗口", "作者", "搜索 话题"},
		"抖音刷视频·侧栏":     {"播放", "下一条（↓）", "回到主窗口"},
		"B 站视频·弹幕":     {"进度", "播放", "回到主窗口"},
		"B 站视频·侧栏·弹幕":  {"播放", "回到主窗口"},
		"直播窗口":         {"回到主窗口"},
		"直播窗口·暂停":      {"继续播放", "播放（空格）", "回到主窗口"},
		"直播窗口·回看":      {"进度", "回到直播", "回到主窗口"},
		"直播窗口·表情":      {"回到主窗口", "表情"},
		"直播窗口·侧栏":      {"回到主窗口", "关闭侧栏", "侧栏：直播弹幕", "关闭弹幕（D）"},
		"抖音刷视频·直播·侧栏":  {"暂停", "下一条（↓）", "进入直播间", "关闭侧栏", "侧栏"},
		"抖音刷视频·直播间打开中": {"上一条（↑）", "下一条（↓）", "回到主窗口"},
		"抖音刷视频·直播间":    {"重试", "进入直播间", "上一条（↑）", "下一条（↓）"},
		"抖音刷视频·直播":     {"暂停", "上一条（↑）", "下一条（↓）", "关闭弹幕（D）", "进入直播间", "主播", "清晰度", "回到主窗口"},
		"抖音刷视频·作者主页":   {"播放", "下一条（↓）", "返回", "关注", "完整主页", "作品排序", "置顶的", "第三个"},
		"抖音刷视频·作者直播中":  {"播放", "下一条（↓）", "作者 正在直播，进入主页", "正在直播，进入直播间", "完整主页"},
		"抖音刷视频·图文":     {"上一张（←）", "下一张（→）", "播放", "上一条（↑）", "下一条（↓）", "作者", "搜索 海边", "评论"},
	}
	// Each again in a big window, its content zoomed (zoom.go).
	base := scenarios
	for _, sc := range base {
		view := sc.view
		big := sc
		big.name, big.w, big.h = sc.name+"·"+bigWindow, 1920, 1080
		big.view = func(c *ui.Context) {
			(&App{uiScale: 125}).fitContent(c, videoLeast)
			view(c)
		}
		scenarios = append(scenarios, big)
	}
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			tt := ui.NewTester(sc.view, sc.w, sc.h)
			tt.Frame()
			if sc.after != nil {
				sc.after(tt)
			}
			tt.Advance(3 * time.Second) // the danmaku well under way
			tt.Frame()
			tt.Move(float32(sc.w)/3, float32(sc.h)/2) // the pointer moves: the HUD shows
			tt.Frame()
			tt.Advance(time.Second) // faded in
			tt.Frame()
			reached := checkReach(t, tt)
			t.Logf("reached %q", reached)
			checkBright(t, tt, sc.w)
			for _, w := range want[strings.TrimSuffix(sc.name, "·"+bigWindow)] {
				// A link inside a button (the caption's #topic) is not
				// listed apart: check it takes the pointer by its name.
				if !slicesContainsPrefix(reached, w) && tt.RightClick(w) == nil {
					tt.CloseMenu()
					tt.Frame()
					reached = append(reached, w)
				}
				if !slicesContainsPrefix(reached, w) {
					t.Errorf("%q not shown among %q", w, reached)
				}
			}
		})
	}
}

// checkBright checks the controls along the bottom are drawn at full
// brightness: no shade or layer over them dims them (0.2.7: the
// caption's shade, stacked over them, did). Each shows a white icon.
func checkBright(t *testing.T, tt *ui.Tester, winW int) {
	t.Helper()
	img := tt.Image()
	for _, name := range []string{"播放（空格）", "静音（M）", "全屏（F）"} {
		r, ok := tt.Find(name)
		if !ok {
			continue
		}
		scale := float32(img.Bounds().Dx()) / float32(winW)
		most := 0
		for y := int(r.Y * scale); y < int((r.Y+r.H)*scale); y++ {
			for x := int(r.X * scale); x < int((r.X+r.W)*scale); x++ {
				c := img.RGBAAt(x, y)
				most = max(most, int(min(c.R, c.G, c.B)))
			}
		}
		if most < 235 {
			t.Errorf("%q is dimmed: its brightest is %d of 255", name, most)
		}
	}
}

const (
	hudTestW  = 1240
	bigWindow = "大窗口"
)

func slicesContainsPrefix(ss []string, p string) bool {
	for _, s := range ss {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}
