package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// 展开 N 条回复 opens a thread for good: its replies come into view one
// after another as the line runs down to them, and no 收起 folds them
// away again, however many show.
func TestRepliesOpenForGood(t *testing.T) {
	vw := &videoWindow{app: &App{}, st: &vodState{p: fakeVOD{id: "douyin"}}}
	th := &replyThread{started: true}
	for i := range 8 {
		th.items = append(th.items, vod.Comment{ID: fmt.Sprint("r", i), Content: fmt.Sprint("回复", i), Author: vod.Author{Name: "乙"}})
	}
	vw.comments.threads = map[string]*replyThread{"root": th}
	cm := vod.Comment{ID: "root", Content: "主评论", Author: vod.Author{Name: "甲"}, ReplyCount: 8}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appTheme).Fill().Children(func() {
			ui.Scroll(c.Key("list")).Fill().Children(func() { vw.commentView(c, cm) })
		})
	}, 420, 900)
	tt.Frame()
	if err := tt.Click("展开 8 条回复"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("回复0") {
		t.Fatal("opened, the replies do not show")
	}
	// The line runs down to them one after another, lineStep each: a
	// little after opening it has come down the first, not to the fifth.
	lineAt := func() bool {
		r, _ := tt.Find("回复4")
		v, _, _, _ := tt.Image().At(cmPadX+cmAvatar/2, int(r.Y)).RGBA()
		return v>>8 >= 0x20
	}
	tt.Advance(lineStep * 3 / 2)
	tt.Frame()
	if lineAt() {
		t.Error("the line shows at once down to the fifth reply, not running down to it")
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !lineAt() {
		t.Error("the line never comes down to the fifth reply")
	}
	tt.Advance(time.Second)
	tt.Frame()
	if tt.FramePending() {
		t.Error("the replies still move a second after opening")
	}
	if tt.HasText("收起") {
		t.Fatal("an opened thread offers 收起")
	}
	if err := tt.Click("展开"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText("回复7") || tt.HasText("收起") || tt.HasText("展开") {
		t.Fatalf("all opened, it shows %q", tt.Texts())
	}
}
