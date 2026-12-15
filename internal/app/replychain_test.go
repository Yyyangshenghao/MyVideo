package app

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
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
	if got, want := desc(arrangeReplies(talk(), map[string]int{"1": 10})), " 1 >2 >4▸天使 >5 >6▸天使 3 7"; got != want {
		t.Errorf("opened: %q, want %q", got, want)
	}
	// A parent named after the reply is no parent: no loop, no reply lost.
	loop := []vod.Comment{{ID: "a", ParentID: "b"}, {ID: "b", ParentID: "a"}}
	if got := desc(arrangeReplies(loop, map[string]int{"a": 10})); got != " a >b" {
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
	if !tt.HasText("哈哈哈") || tt.HasText("混什么血") || !tt.HasText("另有 1 条回复") {
		t.Fatalf("opened, %d of the talk show: %q", subBatch, tt.Texts())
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
	if vw.comments.branches["1"] < 2 {
		t.Fatalf("the talk under 甲 stays folded: %v", vw.comments.branches)
	}
}

// A long talk under a reply opens a few at a time: the replies after it
// stay in view, not pushed far off by all of it at once.
func TestLongTalkOpensInBatches(t *testing.T) {
	vw := &videoWindow{app: &App{}, st: &vodState{p: fakeVOD{id: "douyin"}}}
	th := &replyThread{started: true, open: true}
	for i := range 6 {
		top := fmt.Sprint("t", i)
		th.items = append(th.items, vod.Comment{ID: top, Content: "一级" + top, Author: vod.Author{Name: top}})
		if i == 0 {
			for k := range 15 {
				th.items = append(th.items, vod.Comment{ID: fmt.Sprint("s", k), ParentID: "t0", Content: fmt.Sprint("子", k), Author: vod.Author{Name: fmt.Sprint("s", k)}})
			}
		}
	}
	vw.comments.threads = map[string]*replyThread{"r": th}
	cm := vod.Comment{ID: "r", Content: "主评论", Author: vod.Author{Name: "楼主"}, ReplyCount: 21}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appTheme).Fill().Children(func() {
			ui.Scroll(c.Key("list")).Fill().Children(func() { vw.commentView(c, cm) })
		})
	}, 420, 1000)
	tt.Frame()
	for _, step := range []struct {
		click, last, hidden, next string
	}{
		{"查看 15 条回复", "子2", "子3", "另有 12 条回复"},
		{"另有 12 条回复", "子5", "子6", "另有 9 条回复"},
	} {
		if err := tt.Click(step.click); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		tt.Frame()
		if !tt.HasText(step.last) || tt.HasText(step.hidden) || !tt.HasText(step.next) {
			t.Fatalf("after %s: %q", step.click, tt.Texts())
		}
		if r, ok := tt.Find("一级t1"); !ok || r.Y+r.H > 1000 {
			t.Fatalf("after %s, the next reply to the comment is at %v, out of the 1000 tall view", step.click, r)
		}
	}
}

// repliesVOD is a platform whose replies are asked, counted, and never
// answered.
type repliesVOD struct {
	fakeVOD
	asked *atomic.Int32
}

func (p repliesVOD) Replies(context.Context, vod.Target, string, string) (vod.CommentPage, error) {
	p.asked.Add(1)
	select {}
}

// 展开 reads on when too few replies to the comment are in, however many
// replies among others under them are: a page of one reply and the 19 of
// the talk under it holds 1, not the 6 the click asks.
func TestExpandReadsOnPastTalk(t *testing.T) {
	var asked atomic.Int32
	vw := &videoWindow{app: &App{}, st: &vodState{p: repliesVOD{fakeVOD{id: "douyin"}, &asked}}}
	th := &replyThread{started: true, open: true, next: "page2"}
	th.items = append(th.items, vod.Comment{ID: "t0", Content: "身材该说不说", Author: vod.Author{Name: "大勇家"}})
	for k := range 19 {
		th.items = append(th.items, vod.Comment{ID: fmt.Sprint("s", k), ParentID: "t0", Author: vod.Author{Name: fmt.Sprint("s", k)}})
	}
	vw.comments.threads = map[string]*replyThread{"r": th}
	cm := vod.Comment{ID: "r", Content: "主评论", Author: vod.Author{Name: "楼主"}, ReplyCount: 104}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appTheme).Fill().Children(func() {
			ui.Scroll(c.Key("list")).Fill().Children(func() { vw.commentView(c, cm) })
		})
	}, 420, 800)
	tt.Frame()
	if err := tt.Click("展开"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for i := 0; i < 100 && asked.Load() == 0; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if asked.Load() != 1 || !th.loading {
		t.Fatalf("展开 read %d pages, loading %v", asked.Load(), th.loading)
	}
}

// The line grows only down rows that come in as replies are asked: not
// on the 展开 line when the field of a reply opens above it, nor on a
// folded talk's way in a list just read.
func TestLineGrowsOnlyWhenAsked(t *testing.T) {
	lit := func(tt *ui.Tester, x, y float32) bool {
		v, _, _, _ := tt.Image().At(int(x), int(y)).RGBA()
		return v>>8 >= 0x20
	}

	// A list just read: the talk under 甲 folded, its line there at once.
	vw := &videoWindow{app: &App{}, st: &vodState{p: commenterVOD{fakeVOD{id: "douyin"}}, auth: &fakeAuth{in: true}}}
	cm := vod.Comment{ID: "r", Content: "主评论", Author: vod.Author{Name: "楼主"}, ReplyCount: 2, Replies: []vod.Comment{
		{ID: "a", Content: "一级", Author: vod.Author{Name: "甲"}},
		{ID: "b", Content: "二级", Author: vod.Author{Name: "乙"}, ParentID: "a"},
	}}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appTheme).Fill().Background(appTheme.Background).Children(func() {
			ui.Scroll(c.Key("list")).Fill().Children(func() { vw.commentView(c, cm) })
		})
	}, 420, 600)
	tt.Frame()
	fold, ok := tt.Find("查看 1 条回复")
	if !ok {
		t.Fatalf("no fold: %q", tt.Texts())
	}
	if !lit(tt, cmChainX, fold.Y+fold.H/2-foldFace/2-8) {
		t.Error("in a list just read, the line to a folded talk is not there at once")
	}

	// Opened, 展开 under the replies: the field of a reply opening above
	// leaves its line as it is.
	th := &replyThread{started: true, open: true, next: "more"}
	for i := range 6 {
		th.items = append(th.items, vod.Comment{ID: fmt.Sprint("t", i), Content: fmt.Sprint("回复", i), Author: vod.Author{Name: fmt.Sprint("人", i)}})
	}
	vw = &videoWindow{app: &App{}, st: &vodState{p: commenterVOD{fakeVOD{id: "douyin"}}, auth: &fakeAuth{in: true}}}
	vw.comments.threads = map[string]*replyThread{"r": th}
	cm = vod.Comment{ID: "r", Content: "主评论", Author: vod.Author{Name: "楼主"}, ReplyCount: 30}
	tt = ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appTheme).Fill().Background(appTheme.Background).Children(func() {
			ui.Column(c).Fill().Children(func() {
				ui.Scroll(c.Key("list")).Grow(1).Children(func() { vw.commentView(c, cm) })
				vw.composer(c)
			})
		})
	}, 420, 1200)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("回复 人0"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	more, ok := tt.Find("展开")
	if !ok {
		t.Fatalf("no 展开: %q", tt.Texts())
	}
	if !lit(tt, cmPadX+cmAvatar/2, more.Y) {
		t.Error("the field of a reply opened, the line down to 展开 goes and grows again")
	}
}

// Many rows coming in at once wait lineTurns turns at most: the last of a
// long talk shown whole (as after a reply sent in it) is there soon, not
// seconds after the first.
func TestManyRowsComeInSoon(t *testing.T) {
	vw := &videoWindow{app: &App{}, st: &vodState{p: fakeVOD{id: "douyin"}}}
	cm := vod.Comment{ID: "r", Content: "主评论", Author: vod.Author{Name: "楼主"}, ReplyCount: 21,
		Replies: []vod.Comment{{ID: "a", Content: "一级", Author: vod.Author{Name: "甲"}}}}
	for k := range 20 {
		cm.Replies = append(cm.Replies, vod.Comment{ID: fmt.Sprint("s", k), ParentID: "a", Content: fmt.Sprint("子", k), Author: vod.Author{Name: fmt.Sprint("s", k)}})
	}
	vw.comments.branches = map[string]int{"a": 20}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appTheme).Fill().Background(appTheme.Background).Children(func() {
			ui.Scroll(c.Key("list")).Fill().Children(func() { vw.commentView(c, cm) })
		})
	}, 420, 2400)
	tt.Frame()
	tt.Advance(lineStep*(lineTurns+2) + contentIn + lineStep)
	tt.Frame()
	last, ok := tt.Find("查看 s19 的主页")
	if !ok {
		t.Fatalf("no last row: %q", tt.Texts())
	}
	if v, _, _, _ := tt.Image().At(int(cmChainX), int(last.Y)-6).RGBA(); v>>8 < 0x20 {
		t.Error("the line has not come down to the last of 20 rows long after the first")
	}
}
