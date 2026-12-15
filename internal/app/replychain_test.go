package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// talk is replies as Douyin lists them, by time, after one seen in the
// app: two answered 天使 (one by name alone), 天使 answered one of them
// back, and another answered 天使 later, while xxxxx answered the comment.
func talk() []vod.Comment {
	a := func(n string) vod.Author { return vod.Author{Name: n} }
	return []vod.Comment{
		{ID: "1", Author: a("天使"), Content: "中泰混血"},
		{ID: "2", Author: a("夜时"), Content: "前几周直播还写八国混血", ReplyTo: "天使"}, // by name
		{ID: "3", Author: a("xxxxx"), Content: "古丽"},
		{ID: "4", Author: a("打箭炉"), Content: "男女混血", ReplyTo: "天使", ParentID: "1"},
		{ID: "5", Author: a("天使回"), Content: "哈哈哈", ReplyTo: "打箭炉", ParentID: "4"},
		{ID: "6", Author: a("路人"), Content: "混什么血", ReplyTo: "天使", ParentID: "1"},
		{ID: "7", Author: a("路人乙"), Content: "自说自话", ParentID: "9"}, // answers none shown
	}
}

// Replies to the comment come in their order, each with the talk under it
// (all that answer it, or answer those, each after what it answers),
// folded till asked; those answering the one just above them need not
// name it.
func TestArrangeReplies(t *testing.T) {
	desc := func(items []replyItem) string {
		var b strings.Builder
		for _, it := range items {
			switch {
			case it.fold:
				fmt.Fprintf(&b, " [%s+%d]", it.group, it.n)
			case it.sub:
				fmt.Fprintf(&b, " >%s", it.cm.ID)
				if it.cm.ReplyTo != "" {
					b.WriteString("▸" + it.cm.ReplyTo)
				}
			default:
				b.WriteString(" " + it.cm.ID)
			}
		}
		return b.String()
	}
	if got, want := desc(arrangeReplies(talk(), nil)), " 1 [1+4] 3 7"; got != want {
		t.Errorf("folded: %q, want %q", got, want)
	}
	if got, want := desc(arrangeReplies(talk(), map[string]bool{"1": true})), " 1 >2 >4▸天使 >5 >6▸天使 3 7"; got != want {
		t.Errorf("opened: %q, want %q", got, want)
	}
	// A parent named after the reply is no parent: no loop, no reply lost.
	loop := []vod.Comment{{ID: "a", ParentID: "b"}, {ID: "b", ParentID: "a"}}
	if got := desc(arrangeReplies(loop, map[string]bool{"a": true})); got != " a >b" {
		t.Errorf("loop: %q", got)
	}
}

// The talk under a reply is folded into 查看 N 条回复 under it, its faces
// under a line down from the reply's avatar; asked, it stands in the
// reply's column, as Threads', each avatar linked to the one above, the
// comment's line passing beside to the last reply to the comment and
// curving into each reply to it, not into those of a talk.
func TestReplyTalkShows(t *testing.T) {
	vw := &videoWindow{app: &App{}, st: &vodState{p: fakeVOD{id: "douyin"}}}
	th := &replyThread{started: true, open: true, items: talk(), limit: 10}
	vw.comments.threads = map[string]*replyThread{"r": th}
	cm := vod.Comment{ID: "r", Content: "哪国人", Author: vod.Author{Name: "自由"}, ReplyCount: 7}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appTheme).Fill().Background(appTheme.Background).Children(func() {
			ui.Scroll(c.Key("list")).Fill().Children(func() { vw.commentView(c, cm) })
		})
	}, 420, 1400)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	avatar := func(name string) ui.Rect {
		t.Helper()
		r, ok := tt.Find("查看 " + name + " 的主页")
		if !ok {
			t.Fatalf("no avatar of %s among %q", name, tt.Texts())
		}
		return r
	}
	lit := func(x, y float32) bool {
		r, _, _, _ := tt.Image().At(int(x), int(y)).RGBA()
		return r>>8 >= 0x20
	}
	runs := func(x, from, to float32) bool {
		for y := from; y < to; y += 2 {
			if !lit(x, y) {
				return false
			}
		}
		return true
	}
	// branched: a curve from the comment's line into the avatar at r.
	branched := func(r ui.Rect) bool { return lit(r.X-8, r.Y+r.H/2) }
	if tt.HasText("前几周直播还写八国混血") || tt.HasText("男女混血") {
		t.Fatalf("the talk under 天使 shows before asked: %q", tt.Texts())
	}
	angel := avatar("天使")
	chain := angel.X + angel.W/2
	fold, ok := tt.Find("查看 4 条回复")
	if !ok {
		t.Fatalf("no way to the talk under 天使: %q", tt.Texts())
	}
	if !runs(chain, angel.Y+angel.H+6, fold.Y) {
		t.Error("no line from 天使 down to the faces of 查看 4 条回复")
	}
	if !branched(angel) || !branched(avatar("xxxxx")) {
		t.Error("a reply to the comment, not the last, has no curve of its own")
	}
	if err := tt.Click("查看 4 条回复"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	night, arrow, xx := avatar("夜时"), avatar("打箭炉"), avatar("xxxxx")
	for _, r := range []ui.Rect{night, arrow, xx} {
		if r.X != angel.X {
			t.Errorf("a reply at %v, not in the column of 天使 at %v", r, angel)
		}
	}
	if !runs(chain, angel.Y+angel.H+6, night.Y-6) || !runs(chain, night.Y+night.H+6, arrow.Y-6) {
		t.Error("the talk under 天使 is not linked avatar to avatar")
	}
	if branched(night) || branched(arrow) {
		t.Error("the comment's line curves into a reply of the talk under 天使")
	}
	if lit(chain, xx.Y-6) {
		t.Error("天使's line runs on past the talk under it, into xxxxx")
	}
	if main := float32(cmPadX + cmAvatar/2); !runs(main, cmPadY+cmAvatar+8, xx.Y+xx.H/2-12) {
		t.Error("the comment's line breaks before its last reply")
	}
	if !tt.HasText("哈哈哈") || tt.HasText("查看 4 条回复") {
		t.Fatalf("opened: %q", tt.Texts())
	}
}

// 展开 shows the next replies to the comment, each with its talk folded:
// the replies among others under them take nothing from the batch.
func TestBatchesCountRepliesToComment(t *testing.T) {
	th := &replyThread{started: true, open: true}
	for i := range 12 {
		top := fmt.Sprint("t", i)
		th.items = append(th.items,
			vod.Comment{ID: top, Author: vod.Author{Name: top}},
			vod.Comment{ID: top + "a", ParentID: top, Author: vod.Author{Name: top + "a"}},
			vod.Comment{ID: top + "b", ParentID: top + "a", Author: vod.Author{Name: top + "b"}})
	}
	if got := th.visible(); got != replyBatch {
		t.Fatalf("first shows %d replies to the comment, want %d", got, replyBatch)
	}
	vw := &videoWindow{app: &App{}, st: &vodState{p: fakeVOD{id: "douyin"}}}
	vw.comments.threads = map[string]*replyThread{"r": th}
	cm := vod.Comment{ID: "r", Content: "主评论", Author: vod.Author{Name: "楼主"}, ReplyCount: 36}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appTheme).Fill().Children(func() {
			ui.Scroll(c.Key("list")).Fill().Children(func() { vw.commentView(c, cm) })
		})
	}, 420, 3000)
	tt.Frame()
	if !tt.HasText("查看 t4 的主页") || tt.HasText("查看 t5 的主页") || tt.HasText("查看 t0a 的主页") {
		t.Fatalf("the first batch shows %q", tt.Texts())
	}
	for _, want := range []int{10, 12} {
		note, n := th.nextBatch(36)
		if note != "展开" {
			t.Fatalf("offers %q with %d shown", note, th.visible())
		}
		th.limit = n
		if got := th.visible(); got != want {
			t.Fatalf("shows %d, want %d", got, want)
		}
	}
	if note, _ := th.nextBatch(36); note != "" {
		t.Fatalf("offers %q with all shown", note)
	}
	items := firstTops(arrangeReplies(th.items, nil), th.visible())
	if len(items) != 24 { // 12 replies, each with its talk folded
		t.Fatalf("%d rows", len(items))
	}
}

// A reply sent to a reply shows in the talk it answers, the talk opened
// so it is not folded away.
func TestSentReplyJoinsTalk(t *testing.T) {
	vw := &videoWindow{app: &App{}, st: &vodState{p: fakeVOD{id: "douyin"}}}
	th := &replyThread{started: true, items: []vod.Comment{
		{ID: "1", Author: vod.Author{Name: "甲"}},
		{ID: "2", ParentID: "1", Author: vod.Author{Name: "乙"}},
	}}
	vw.comments.threads = map[string]*replyThread{"r": th}
	vw.commentSent(sentComment{answering: &th.items[1], root: "r"}, vod.Comment{ID: "9"}, nil)
	if len(th.items) != 3 || th.items[2].ParentID != "2" {
		t.Fatalf("sent reply: %+v", th.items)
	}
	if !vw.comments.branches["1"] {
		t.Fatalf("the talk under 甲 stays folded: %v", vw.comments.branches)
	}
}
