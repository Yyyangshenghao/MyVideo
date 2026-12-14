package app

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// A thread's replies run under its comment: 收起, at their end, folds them
// and brings the comment they answer back into view, rather than leaving
// the list scrolled past it among the comments after.
func TestRepliesFoldBackToComment(t *testing.T) {
	vw := &videoWindow{app: &App{}, st: &vodState{p: fakeVOD{id: "douyin"}}}
	th := &replyThread{open: true, started: true, limit: 30}
	for i := range 30 {
		th.items = append(th.items, vod.Comment{ID: fmt.Sprint("r", i), Content: fmt.Sprint("回复", i), Author: vod.Author{Name: "乙"}})
	}
	vw.comments.threads = map[string]*replyThread{"root": th}
	var cms []vod.Comment
	for i := range 60 {
		cm := vod.Comment{ID: fmt.Sprint("c", i), Content: fmt.Sprint("评论", i), Author: vod.Author{Name: "甲"}}
		if i == 3 {
			cm = vod.Comment{ID: "root", Content: "主评论", Author: vod.Author{Name: "甲"}, ReplyCount: 30}
		}
		cms = append(cms, cm)
	}
	var pos ui.ScrollState
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appTheme).Fill().Children(func() {
			ui.Scroll(c.Key("list")).TrackScroll(&pos).Fill().Children(func() {
				for _, cm := range cms {
					vw.commentView(c, cm)
				}
			})
		})
	}, 420, 600)
	tt.Frame()
	tt.Frame()
	// Scrolled down to the thread's end, its comment far above.
	for i := 0; i < 200; i++ {
		if r, ok := tt.Find("收起"); ok && r.Y > 0 && r.Y+r.H < 600 {
			break
		}
		pos.Y += 40
		tt.Frame()
	}
	if r, ok := tt.Find("主评论"); ok && r.Y+r.H > 0 {
		t.Fatalf("the comment shows at %v before folding: the thread is too short to test", r)
	}
	if err := tt.Click("收起"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if tt.HasText("回复0") {
		t.Fatal("replies still show once folded")
	}
	if r, ok := tt.Find("主评论"); !ok || r.Y < 0 || r.Y+r.H > 600 {
		t.Fatalf("folded, the comment is at %v (found %v), out of the 600 tall view", r, ok)
	}
}
