package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// The comments lay out as Threads': when and where on the name's line, the
// likes under the words from their left edge, the replies' avatars level
// with the words, and a line down from the comment's avatar to them.
func TestCommentThreadLayout(t *testing.T) {
	vw := &videoWindow{app: &App{}, st: &vodState{p: fakeVOD{id: "douyin"}}}
	at := time.Now().AddDate(0, 0, -3)
	cm := vod.Comment{ID: "a", Content: "主评论的文字", Author: vod.Author{Name: "评论者"}, Likes: 16000, Created: at, Location: "湖南", ReplyCount: 1,
		Replies: []vod.Comment{{ID: "a1", Content: "回复的文字", Author: vod.Author{Name: "回复者"}, Likes: 3, Created: at}}}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appTheme).Fill().Background(appTheme.Background).Children(func() {
			ui.Column(c).Fill().Children(func() { vw.commentView(c, cm) })
		})
	}, 400, 400)
	tt.Frame()
	tt.Frame()
	find := func(s string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(s)
		if !ok {
			t.Fatalf("%q not found among %q", s, tt.Texts())
		}
		return r
	}
	mid := func(r ui.Rect) float32 { return r.Y + r.H/2 }
	near := func(a, b float32) bool { return a-b < 3 && b-a < 3 }
	name, when, words := find("评论者"), find(commentTime(at)+" · 湖南"), find("主评论的文字")
	if !near(mid(name), mid(when)) || when.X < name.X+name.W {
		t.Errorf("when and where at %v, not after the name at %v", when, name)
	}
	likes := find("1.6万")
	if likes.Y < words.Y+words.H || likes.X > words.X+30 {
		t.Errorf("likes at %v, not under the words at %v from their left", likes, words)
	}
	avatar := find("查看 回复者 的主页")
	if !near(avatar.X, words.X) {
		t.Errorf("the reply's avatar at %v, not level with the words at %v", avatar, words)
	}
	img := tt.Image()
	x, y := int(cmPadX+cmAvatar/2), int(avatar.Y-4)
	if r, _, _, _ := img.At(x, y).RGBA(); r>>8 < 0x20 {
		t.Errorf("no thread line at (%d, %d): %v", x, y, img.At(x, y))
	}
}
