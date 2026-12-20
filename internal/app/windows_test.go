package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestPlayOnClick: a click opens in place of the last window, ⌘-click and
// a middle click in a window of their own, and with multiWindow any click.
func TestPlayOnClick(t *testing.T) {
	a := &App{}
	var got []bool // whether each open took a window of its own
	tt := ui.NewTester(func(c *ui.Context) {
		card := ui.ButtonBase(c.Key("card")).Size(200, 100).Label("card")
		a.playOnClick(card, func() { got = append(got, a.windowToReplace() == nil && (a.forceNew || a.multiWindow)) })
	}, 400, 300)
	tt.Frame()
	tt.ClickAt(50, 50)
	tt.Frame()
	tt.ClickAtWith(ui.Cmd, 50, 50)
	tt.Frame()
	tt.PressButton(2, 50, 50)
	tt.ReleaseButton(2, 50, 50)
	tt.Frame()
	a.multiWindow = true
	tt.ClickAt(50, 50)
	tt.Frame()
	want := []bool{false, true, true, true}
	if len(got) != len(want) {
		t.Fatalf("opened %d times, want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("open %d in a window of its own = %v, want %v", i, got[i], want[i])
		}
	}
	if a.forceNew {
		t.Error("forceNew left on")
	}
}

// A page that grows, as the swipe page goes full screen, keeps the video
// playing in view rather than resting on the one before.
func TestSwipeResizeKeepsPage(t *testing.T) {
	sw := &swipePane{}
	sw.resize(600, 0)
	sw.scroll.Y, sw.lastY = 3*600, 3*600
	sw.resize(900, 3)
	if sw.scroll.Y != 3*900 || sw.lastY != 3*900 || sw.h != 900 {
		t.Fatalf("Y %v lastY %v h %v, want 2700 2700 900", sw.scroll.Y, sw.lastY, sw.h)
	}
	if i := int(sw.scroll.Y/sw.h + 0.5); i != 3 {
		t.Fatalf("rests on page %d, want 3", i)
	}
	sw.resize(500, 3)
	if sw.scroll.Y != 3*500 {
		t.Fatalf("shrunk: Y %v, want 1500", sw.scroll.Y)
	}
}

// A Swiper's video (Douyin's) plays in the platform's one swiping window,
// but a ⌘-click or multiWindow opens it in a window of its own.
func TestSwipeKeyOwnWindow(t *testing.T) {
	a := &App{videos: map[string]*videoWindow{"douyin/swipe": {}}}
	if k := a.swipeKey("douyin"); k != "douyin/swipe" {
		t.Fatalf("a click: %q, want the one window", k)
	}
	a.forceNew = true
	k := a.swipeKey("douyin")
	if a.videos[k] != nil {
		t.Fatalf("⌘-click: %q is taken", k)
	}
	a.videos[k] = &videoWindow{}
	a.forceNew, a.multiWindow = false, true
	if k2 := a.swipeKey("douyin"); a.videos[k2] != nil {
		t.Fatalf("multiWindow: %q is taken", k2)
	}
}
