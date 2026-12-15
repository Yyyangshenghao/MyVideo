package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// The side panel keeps its default width till its edge is dragged, then
// what was dragged, within its bounds and leaving the picture its room,
// and settings.json keeps it.
func TestSideWidth(t *testing.T) {
	a := &App{}
	if w := a.sideWidth(1280); w != 380 {
		t.Fatalf("default at 1280 = %v, want 380", w)
	}
	a.sideW = 9999
	if w := a.sideWidth(1600); w != sideMaxW {
		t.Fatalf("dragged past its most = %v, want %v", w, sideMaxW)
	}
	a.sideW = 600
	if w := a.sideWidth(900); w != 900-32-sideStageMin {
		t.Fatalf("in a narrow window = %v, want the picture's room left", w)
	}
	a.prefsFile = filepath.Join(t.TempDir(), "settings.json")
	a.cur = &platform{id: "douyin"}
	a.savePrefs()
	if pr := loadPrefs(a.prefsFile); pr.SideW != 600 {
		t.Fatalf("read back %v, want 600", pr.SideW)
	}
}

// A swiped video's panel has MyDouyin's tabs, its comments counted; a
// video's window has 简介 first.
func TestSideTabs(t *testing.T) {
	vw := &videoWindow{detail: &vod.Detail{Stats: vod.Stats{Comments: 4958}}, swipe: &swipeQueue{}}
	got := vw.sideTabs()
	if len(got) != 2 || got[0].name != "评论 4958" || got[1].name != "相关推荐" {
		t.Fatalf("swipe tabs = %+v", got)
	}
	vw.swipe = nil
	if got := vw.sideTabs(); len(got) != 3 || got[0].name != "简介" {
		t.Fatalf("window tabs = %+v", got)
	}
}

// Holding 点赞 gives 一键三连 once, and its release is no click; a short
// press is a click.
func TestActionButtonHold(t *testing.T) {
	vw := &videoWindow{}
	var clicks, holds int
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Width(200).Children(func() {
			clicked, held := vw.actionButton(c, "like", iconLike, "点赞", "1", false, true)
			if clicked {
				clicks++
			}
			if held {
				holds++
			}
		})
	}, 300, 120)
	tt.Frame()
	tt.PressButton(0, 100, 20)
	for range 12 {
		tt.Frame()
		tt.Advance(100 * time.Millisecond)
	}
	tt.ReleaseButton(0, 100, 20)
	tt.Frame()
	tt.Frame()
	if holds != 1 || clicks != 0 {
		t.Fatalf("held: %d holds, %d clicks; want 1, 0", holds, clicks)
	}
	tt.Advance(time.Second)
	tt.Frame()
	tt.ClickAt(100, 20)
	tt.Frame()
	if holds != 1 || clicks != 1 {
		t.Fatalf("clicked: %d holds, %d clicks; want 1, 1", holds, clicks)
	}
}

// An uploader's page beside the video marks the video the window plays,
// and only it, as Bilibili's wide covers and Douyin's upright ones.
func TestAuthorSideMarksPlaying(t *testing.T) {
	for _, id := range []string{"bilibili", "douyin"} {
		var p vod.Provider = hudVOD{id: id}
		if id == "douyin" {
			p = hudSwiper{hudVOD{id: id}}
		}
		l := &videoList{started: true}
		l.items = []vod.Video{{ID: "a", Title: "上一个"}, {ID: "b", Title: "这一个"}, {ID: "c", Title: "下一个"}}
		ap := &authorPage{id: "u", profile: &vod.Profile{Author: vod.Author{ID: "u", Name: "作者"}}, videos: l}
		vw := &videoWindow{app: &App{}, st: &vodState{p: p}, key: "k", video: vod.Video{ID: "b"}, author: ap, sidebar: true}
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(appTheme)
			ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() { vw.side_(c) })
		}, hudTestW, 720)
		tt.Frame()
		n := 0
		for _, s := range tt.Texts() {
			if s == "正在播放" {
				n++
			}
		}
		if n != 1 {
			t.Fatalf("%s: %d videos marked playing, want 1", id, n)
		}
		vw.video = vod.Video{ID: "z"} // swiped on past the uploader's list
		tt.Frame()
		if tt.HasText("正在播放") {
			t.Fatalf("%s: a video marked playing that is not", id)
		}
	}
}

// hudSwiper is hudVOD whose videos are swiped, as Douyin's.
type hudSwiper struct{ hudVOD }

func (hudSwiper) Swipe() {}

// An uploader's videos beside the video show their counts: Bilibili's
// plays, Douyin's likes.
func TestAuthorSideCounts(t *testing.T) {
	for _, tc := range []struct {
		id string
		v  vod.Video
	}{
		{"bilibili", vod.Video{ID: "a", Title: "视频", Views: 12345}},
		{"douyin", vod.Video{ID: "a", Title: "视频", Likes: 12345}},
	} {
		var p vod.Provider = hudVOD{id: tc.id}
		if tc.id == "douyin" {
			p = hudSwiper{hudVOD{id: tc.id}}
		}
		l := &videoList{started: true}
		l.items = []vod.Video{tc.v}
		ap := &authorPage{id: "u", profile: &vod.Profile{Author: vod.Author{ID: "u", Name: "作者"}}, videos: l}
		vw := &videoWindow{app: &App{}, st: &vodState{p: p}, key: "k", video: vod.Video{ID: "z"}, author: ap, sidebar: true}
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(appTheme)
			ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() { vw.side_(c) })
		}, hudTestW, 720)
		tt.Frame()
		if want := count(12345); !tt.HasText(want) {
			t.Fatalf("%s: no %q on the card: %q", tc.id, want, tt.Texts())
		}
	}
}

// Douyin's upright covers say what its app's do: 置顶 in the corner and
// the likes whole at the foot, no length; Bilibili's wide ones keep it.
func TestAuthorSideUprightMarks(t *testing.T) {
	v := vod.Video{ID: "a", Title: "视频", Likes: 77000, Duration: 20*time.Minute + 31*time.Second, Pinned: true}
	for _, upright := range []bool{true, false} {
		l := &videoList{started: true}
		l.items = []vod.Video{v, {ID: "b"}, {ID: "c"}}
		ap := &authorPage{id: "u", profile: &vod.Profile{Author: vod.Author{ID: "u", Name: "作者"}}, videos: l}
		var p vod.Provider = hudVOD{id: "bilibili"}
		if upright {
			p = hudSwiper{hudVOD{id: "douyin"}}
		}
		vw := &videoWindow{app: &App{}, st: &vodState{p: p}, key: "k", video: vod.Video{ID: "z"}, author: ap, sidebar: true}
		tt := authorSideTester(vw)
		tt.Frame()
		if _, ok := tt.Find(count(v.Likes)); !ok {
			t.Fatalf("upright %v: no likes: %q", upright, tt.Texts())
		}
		if _, ok := tt.Find(clock(v.Duration)); ok == upright {
			t.Fatalf("upright %v: length shown %v", upright, ok)
		}
		if !tt.HasText("置顶") {
			t.Fatalf("upright %v: the pinned video is not marked", upright)
		}
	}
}

// hotVOD is hudVOD that lists an uploader's most played, as Bilibili.
type hotVOD struct{ hudVOD }

func (hotVOD) AuthorHotVideos(context.Context, string, string) (vod.Page, error) {
	return vod.Page{}, nil
}

// authorSideTester shows the uploader's page ap beside vw's video.
func authorSideTester(vw *videoWindow) *ui.Tester {
	return ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() { vw.side_(c) })
	}, hudTestW, 720)
}

// 最热 puts the uploader's most liked first where the platform has no list
// of its own (Douyin), and shows the platform's where it has (Bilibili).
func TestAuthorSideSort(t *testing.T) {
	l := &videoList{started: true}
	l.items = []vod.Video{{ID: "a", Likes: 1000}, {ID: "b", Likes: 3000}, {ID: "c", Likes: 2000}}
	ap := &authorPage{id: "u", profile: &vod.Profile{Author: vod.Author{ID: "u", Name: "作者"}}, videos: l}
	vw := &videoWindow{app: &App{}, st: &vodState{p: hudSwiper{hudVOD{id: "douyin"}}}, key: "k", video: vod.Video{ID: "z"}, author: ap, sidebar: true}
	tt := authorSideTester(vw)
	tt.Frame()
	order := func() []string {
		var xs []float32
		for _, n := range []int64{1000, 3000, 2000} {
			r, ok := tt.Find(count(n))
			if !ok {
				t.Fatalf("no %s: %q", count(n), tt.Texts())
			}
			xs = append(xs, r.X)
		}
		var got []string
		for range xs {
			best := -1
			for i, x := range xs {
				if x >= 0 && (best < 0 || x < xs[best]) {
					best = i
				}
			}
			got = append(got, []string{"a", "b", "c"}[best])
			xs[best] = -1
		}
		return got
	}
	if got := strings.Join(order(), ""); got != "abc" {
		t.Fatalf("newest = %s, want abc", got)
	}
	pickHot(t, tt)
	tt.Frame()
	if got := strings.Join(order(), ""); got != "bca" {
		t.Fatalf("hottest by likes = %s, want bca", got)
	}

	hot := &videoList{started: true}
	hot.items = []vod.Video{{ID: "h", Title: "最多播放的", Views: 9}}
	ap = &authorPage{id: "u", profile: &vod.Profile{Author: vod.Author{ID: "u", Name: "作者"}}, videos: l, hot: hot}
	vw = &videoWindow{app: &App{}, st: &vodState{p: hotVOD{hudVOD{id: "bilibili"}}}, key: "k", video: vod.Video{ID: "z"}, author: ap, sidebar: true}
	tt = authorSideTester(vw)
	tt.Frame()
	if tt.HasText("最多播放的") {
		t.Fatal("最新 shows the most played")
	}
	pickHot(t, tt)
	tt.Frame()
	if !tt.HasText("最多播放的") {
		t.Fatalf("最热 does not show the platform's most played: %q", tt.Texts())
	}
}

// followingVOD is hudVOD that follows.
type followingVOD struct{ hudVOD }

func (followingVOD) Follow(context.Context, string, bool) error { return nil }

// The uploader's page beside the video has its follow button, which says
// whether they are followed; following them there or by the video's own
// button marks both.
func TestAuthorSideFollow(t *testing.T) {
	ap := &authorPage{id: "u", read: true, profile: &vod.Profile{Author: vod.Author{ID: "u", Name: "作者"}, Followed: true},
		videos: &videoList{started: true}}
	st := &vodState{p: followingVOD{hudVOD{id: "bilibili"}}, auth: coinAuth{}}
	vw := &videoWindow{app: &App{}, st: st, key: "k", video: vod.Video{ID: "v"}, author: ap, sidebar: true,
		detail: &vod.Detail{Video: vod.Video{ID: "v", Author: vod.Author{ID: "u"}}}}
	tt := authorSideTester(vw)
	tt.Frame()
	if _, ok := tt.Find("已关注（点击取消）"); !ok {
		t.Fatalf("no follow button saying followed: %q", tt.Texts())
	}
	vw.ix.rel = &vod.Relation{Following: true}
	vw.followed("u", false)
	if ap.profile.Followed || vw.ix.rel.Following {
		t.Fatal("unfollowed, the page or the video still follows")
	}
	tt.Frame()
	if _, ok := tt.Find("已关注（点击取消）"); ok {
		t.Fatal("unfollowed, the button still says followed")
	}
}

// pickHot opens 作品's choice and picks 最热.
func pickHot(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("作品排序"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("最热"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
}

// As the side panel opens or shuts the picture narrows or widens with it,
// over its slide, rather than jumps (MyDouyin's stage); the window resized
// it follows at once. Swiped, the pages do the same.
func TestStageSlidesWithSide(t *testing.T) {
	for _, swipe := range []bool{true, false} {
		p := hudVOD{id: "bilibili"}
		v := vod.Video{ID: "v1", Title: "测试视频", Author: vod.Author{Name: "作者"}}
		vw := &videoWindow{app: &App{}, st: &vodState{p: p}, key: "k", video: v, volume: 1, speed: 1,
			detail: &vod.Detail{Video: v}, player: fakePlayer(true), ctx: context.Background()}
		var stageW float32
		view := func(c *ui.Context) {
			c.SetTheme(appTheme)
			row := ui.Row(c).Fill().AlignItems(ui.Stretch)
			row.Children(func() {
				if swipe {
					// the swipe page's scroll, as swipe.go builds it
					s := ui.Box(c.Key("swipe-scroll")).Grow(1).Shrink(1).MinWidth(0)
					if vw.stageSlides(c) {
						s.Transition(stageMotion)
					}
					stageW = s.Bounds().W
				} else {
					vw.stage(c)
				}
				if vw.sidebar {
					vw.side_(c)
				}
			})
		}
		tt := ui.NewTester(view, hudTestW, 720)
		width := func() float32 {
			if swipe {
				return stageW
			}
			r, ok := tt.Find("全屏（F）")
			if !ok {
				t.Fatalf("no 全屏 button: %q", tt.Texts())
			}
			return r.X
		}
		tt.Frame()
		tt.Move(100, 300)
		tt.Frame()
		tt.Frame()
		wide := width()
		vw.sidebar = true
		tt.Frame()
		tt.Advance(sideMotion.Duration / 2)
		tt.Frame()
		tt.Frame()
		mid := width()
		tt.Advance(sideMotion.Duration * 3)
		tt.Frame()
		tt.Frame()
		narrow := width()
		if !(narrow < mid && mid < wide) {
			t.Fatalf("swipe %v: opening, the picture went %v → %v → %v; want it narrowing on the way", swipe, wide, mid, narrow)
		}
		tt.SetSize(hudTestW+200, 720)
		tt.Frame()
		tt.Frame()
		if got := width(); got != narrow+200 {
			t.Fatalf("swipe %v: resized, the picture is %v, want %v at once", swipe, got, narrow+200)
		}
		narrow = width()
		tt.Advance(resizeHold) // the size held: it eases again
		tt.Frame()
		vw.sidebar = false
		tt.Frame()
		tt.Advance(sideMotion.Duration / 2)
		tt.Frame()
		tt.Frame()
		mid = width()
		tt.Advance(sideMotion.Duration * 3)
		tt.Frame()
		tt.Frame()
		if wide = width(); !(narrow < mid && mid < wide) {
			t.Fatalf("swipe %v: shutting, the picture went %v → %v → %v; want it widening on the way", swipe, narrow, mid, wide)
		}
	}
}

// The side panel slides in as it opens, and its views slide and fade in
// as they change: a tab from the side of the one before, the uploader's
// page from the right.
func TestSidePanelMotion(t *testing.T) {
	v := vod.Video{ID: "v1", Title: "测试视频", Author: vod.Author{ID: "u", Name: "作者"}}
	vw := &videoWindow{app: &App{}, st: &vodState{p: hudVOD{id: "bilibili"}}, key: "k", video: v, volume: 1, speed: 1,
		detail: &vod.Detail{Video: v, Desc: "这是简介的文字", Parts: []vod.Part{{ID: "p1", Title: "第一集"}, {ID: "p2", Title: "第二集"}}},
		player: fakePlayer(true), ctx: context.Background(), side: 1, uploaderFor: "u"}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
			vw.stage(c)
			if vw.sidebar {
				vw.side_(c)
			}
		})
	}, hudTestW, 720)
	at := func(s string) float32 {
		r, ok := tt.Find(s)
		if !ok {
			t.Fatalf("no %q: %q", s, tt.Texts())
		}
		return r.X
	}
	// mid is where s is half way through a motion, and end where it rests.
	moving := func(s string, change func()) (mid, end float32) {
		change()
		tt.Frame()
		tt.Advance(sideMotion.Duration / 2)
		tt.Frame()
		mid = at(s)

		tt.Advance(time.Second)
		tt.Frame()
		tt.Frame()
		return mid, at(s)
	}
	tt.Frame()
	tt.Frame()
	if mid, end := moving("关闭侧栏", func() { vw.sidebar = true }); mid <= end {
		t.Fatalf("opening, the panel is at %v half way, %v at rest: want it coming from the right", mid, end)
	}
	if mid, end := moving("这是简介的文字", func() { _ = tt.Click("简介") }); mid >= end {
		t.Fatalf("简介 after 选集 is at %v half way, %v at rest: want it coming from the left", mid, end)
	}
	ap := &authorPage{id: "u", read: true, profile: &vod.Profile{Author: v.Author}, videos: &videoList{started: true}}
	if mid, end := moving("完整主页", func() { vw.author = ap }); mid <= end {
		t.Fatalf("the uploader's page is at %v half way, %v at rest: want it coming from the right", mid, end)
	}
	if mid, end := moving("这是简介的文字", func() { vw.author = nil }); mid >= end {
		t.Fatalf("back, the tabs are at %v half way, %v at rest: want them coming from the left", mid, end)
	}
}

// 相关推荐 shows shapes while it comes, why it did not come and a retry
// (not a spinner for ever), a word when there is none; its rows come in
// one after another.
func TestRelatedStates(t *testing.T) {
	v := vod.Video{ID: "v1", Title: "测试视频"}
	vw := &videoWindow{app: &App{}, st: &vodState{p: hudVOD{id: "bilibili"}}, key: "k", video: v, volume: 1, speed: 1,
		detail: &vod.Detail{Video: v}, ctx: context.Background(), sidebar: true, side: 3, relLoaded: true}
	tt := authorSideTester(vw)
	tt.Frame()
	if _, ok := tt.Find("正在加载"); !ok {
		t.Fatalf("no skeleton while it comes: %q", tt.Texts())
	}
	vw.relDone, vw.relErr = true, errors.New("网络不通")
	tt.Frame()
	if !tt.HasText("网络不通") {
		t.Fatalf("failed, it does not say why: %q", tt.Texts())
	}
	if _, ok := tt.Find("重试"); !ok {
		t.Fatal("failed, no retry")
	}
	vw.relErr = nil
	tt.Frame()
	if !tt.HasText("暂时没有相关推荐") {
		t.Fatalf("none, it does not say so: %q", tt.Texts())
	}
	for i := range 8 {
		vw.related = append(vw.related, vod.Video{ID: fmt.Sprint("r", i), Title: fmt.Sprint("相关视频", i)})
	}
	tt.Frame() // they show
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	first, _ := tt.Find("相关视频0")
	last, _ := tt.Find("相关视频7")
	tt.Advance(time.Second)
	tt.Frame()
	tt.Frame()
	first1, _ := tt.Find("相关视频0")
	last1, _ := tt.Find("相关视频7")
	if !(first.Y-first1.Y < last.Y-last1.Y && last.Y > last1.Y) {
		t.Fatalf("rows at %v, %v coming in, %v, %v at rest: want the last further from its place", first.Y, last.Y, first1.Y, last1.Y)
	}
}
