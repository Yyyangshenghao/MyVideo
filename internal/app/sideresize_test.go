package app

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// Dragging the window's edge, the side panel keeps to the window at once,
// though the drag's steps come with frames between them at the same size:
// neither the picture's width nor the panel eases then, trailing behind,
// shaking. Once the size holds, they ease again (as the panel opens).
func TestSidePanelKeepsToWindowResized(t *testing.T) {
	a := &App{}
	v := vod.Video{ID: "v1", Title: "测试视频", Author: vod.Author{ID: "u", Name: "作者"}}
	vw := &videoWindow{app: a, st: &vodState{p: hudVOD{id: "douyin"}}, key: "k", video: v, volume: 1, speed: 1, sidebar: true, side: 2,
		detail: &vod.Detail{Video: v}, player: fakePlayer(true), ctx: context.Background()}
	vw.comments.target, vw.comments.started, vw.comments.searchAsked = vw.target(), true, true
	vw.comments.items = []vod.Comment{{ID: "c1", Content: "一条评论", Author: vod.Author{Name: "甲"}}}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
			vw.stage(c)
			vw.side_(c)
		})
	}, 1300, 700)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	// edge is the panel's left as it shows, across row 300.
	edge := func(w int) int {
		img, left := tt.Image(), -1
		for x := w - 1; x >= 0; x-- {
			if r, g, b, _ := img.At(x, 300).RGBA(); r>>8 == 0x18 && g>>8 == 0x18 && b>>8 == 0x18 {
				left = x
			} else if left >= 0 {
				break
			}
		}
		return left
	}
	for w := 1300; w >= 900; w -= 25 {
		want := w - 16 - int(a.sideWidth(float32(w)))
		tt.SetSize(w, 700)
		tt.Advance(8 * time.Millisecond)
		tt.Frame()
		tt.Advance(8 * time.Millisecond)
		tt.Frame() // between the drag's steps
		if got := edge(w); got < want-1 || got > want+1 {
			t.Fatalf("window %d wide: the panel shows from %d, want %d", w, got, want)
		}
	}
	if vw.stageWas.still() {
		t.Error("taken as still right after the drag's last step")
	}
	tt.Advance(resizeHold + 50*time.Millisecond)
	tt.Frame()
	if !vw.stageWas.still() {
		t.Error("the size held, the picture and the panel do not ease again")
	}
}
