package app

import (
	"path/filepath"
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
