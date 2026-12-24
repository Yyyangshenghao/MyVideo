package app

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/site"
	"myvideo/internal/vod"
)

// enteredRooms replaces enterRoom for the test, noting each room asked.
func enteredRooms(t *testing.T) *[]string {
	t.Helper()
	var got []string
	old := enterRoom
	enterRoom = func(_ *App, s site.Site, r site.Room) { got = append(got, s.ID()+"/"+r.ID) }
	t.Cleanup(func() { enterRoom = old })
	return &got
}

// An uploader on air is marked so on their page's avatar, which takes you
// to their room; with the platform's live rooms off it is not marked.
func TestAuthorPageOnAir(t *testing.T) {
	got := enteredRooms(t)
	s := newAuthorScene(t, func(p authorVOD) vod.Provider { return p }, true)
	s.ap.profile.LiveRoom = "123"
	s.tt.Frame()
	if _, ok := s.tt.Find("正在直播，进入直播间"); ok {
		t.Fatal("marked on air with no live rooms to go to")
	}
	s.a.platforms = []*platform{{id: "douyin", live: hudSite{}}}
	s.tt.Frame()
	shotTo(t, s.tt, "author-page-on-air.png")
	if !s.tt.HasText("直播") {
		t.Errorf("no 直播 among %q", s.tt.Texts())
	}
	s.click(t, "正在直播，进入直播间")
	if len(*got) != 1 || (*got)[0] != "huya/123" { // hudSite says huya
		t.Errorf("entered %q", *got)
	}
}

// liveAuthorWindow is the swipe page at a video whose uploader is on air,
// their page beside it.
func liveAuthorWindow() *videoWindow {
	a := &App{platforms: []*platform{{id: "douyin", live: hudSite{}}}}
	p := followingVOD{hudVOD{id: "douyin"}}
	v := vod.Video{ID: "v1", Title: "测试视频", Author: vod.Author{ID: "u", Name: "作者"}}
	l := &videoList{started: true}
	l.items = []vod.Video{v, {ID: "v2", Title: "第二个"}}
	pr := &vod.Profile{Author: v.Author, LiveRoom: "123"}
	return &videoWindow{app: a, st: &vodState{p: p}, key: "k", video: v, volume: 1, speed: 1, sidebar: true,
		detail: &vod.Detail{Video: v}, player: fakePlayer(true), ctx: context.Background(),
		swipe:    &swipeQueue{list: l, ready: map[string]*readyVideo{}},
		uploader: pr, uploaderFor: "u", // read already
		author: &authorPage{id: "u", read: true, profile: pr, videos: l}}
}

// The rail's avatar of an uploader on air is marked so, in place of the +
// that follows, but a click on it opens their page as on anyone's; only
// there does their avatar take you to their room.
func TestRailAvatarOnAir(t *testing.T) {
	got := enteredRooms(t)
	vw := liveAuthorWindow()
	vw.sidebar = false // their page read but closed
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
			vw.stage(c)
			if vw.sidebar {
				vw.side_(c)
			}
		})
	}, hudTestW, 720)
	tt.Frame()
	tt.Move(hudTestW/3, 360) // the HUD shows
	tt.Frame()
	shotTo(t, tt, "rail-on-air.png")
	if _, ok := tt.Find("关注作者"); ok {
		t.Error("the + to follow over the 直播 tag")
	}
	if err := tt.Click("作者 正在直播，进入主页"); err != nil {
		t.Fatalf("%v among %q", err, tt.Texts())
	}
	tt.Frame()
	if len(*got) != 0 {
		t.Fatalf("the rail's avatar entered %q", *got)
	}
	if vw.author == nil || vw.author.id != "u" || !vw.sidebar {
		t.Fatal("the rail's avatar did not open their page")
	}
	tt.Frame()
	if err := tt.Click("正在直播，进入直播间"); err != nil {
		t.Fatalf("%v among %q", err, tt.Texts())
	}
	if len(*got) != 1 || (*got)[0] != "huya/123" {
		t.Errorf("entered %q", *got)
	}
}

// The row under a video marks its uploader on air, but a click on their
// avatar opens their page, as on the rest of the row.
func TestAuthorRowOnAir(t *testing.T) {
	got := enteredRooms(t)
	vw := liveAuthorWindow()
	vw.sidebar = false
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Column(c).Width(360).Children(func() { vw.authorRow(c, vw.detail) })
	}, 360, 120)
	tt.Frame()
	if !tt.HasText("直播") {
		t.Errorf("not marked on air among %q", tt.Texts())
	}
	if _, ok := tt.Find("正在直播，进入直播间"); ok {
		t.Error("the row's avatar still a way into their room")
	}
	if err := tt.Click("作者主页"); err != nil {
		t.Fatalf("%v among %q", err, tt.Texts())
	}
	tt.Frame()
	if len(*got) != 0 {
		t.Errorf("entered %q", *got)
	}
	if !vw.sidebar {
		t.Error("the row did not open their page")
	}
}

// The on-air mark moves, but does not have the view built at each of the
// display's refreshes.
func TestOnAirMarkFrameRate(t *testing.T) {
	builds := 0
	tt := ui.NewTester(func(c *ui.Context) {
		builds++
		onAirFace(c, 40, func() { ui.Box(c).Size(40, 40) })
	}, 100, 100)
	builds = 0
	for range 100 {
		tt.Advance(10 * time.Millisecond)
	}
	if builds < 20 || builds > 35 {
		t.Fatalf("built %d times in a second, want about 30", builds)
	}
}
