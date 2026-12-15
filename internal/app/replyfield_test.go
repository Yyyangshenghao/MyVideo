package app

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// commenterVOD is a platform one can comment on.
type commenterVOD struct{ fakeVOD }

func (commenterVOD) PostComment(context.Context, vod.Target, string, string, string) (vod.Comment, error) {
	return vod.Comment{}, nil
}

// Replying, the field flies from the foot of the comments to under the
// comment answered, focused, with none left at the foot; Esc flies it back.
func TestReplyFieldFliesToComment(t *testing.T) {
	vw := &videoWindow{app: &App{}, st: &vodState{p: commenterVOD{fakeVOD{id: "douyin"}}, auth: &fakeAuth{in: true}}}
	cms := []vod.Comment{
		{ID: "a", Content: "第一条评论", Author: vod.Author{Name: "评论甲"}, ReplyCount: 2, Replies: []vod.Comment{
			{ID: "a1", Content: "第一条回复", Author: vod.Author{Name: "回复乙"}},
			{ID: "a2", Content: "第二条回复", Author: vod.Author{Name: "回复丙"}},
		}},
		{ID: "b", Content: "第二条评论", Author: vod.Author{Name: "评论丁"}},
	}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appTheme).Fill().Children(func() {
			ui.Column(c).Fill().Children(func() {
				ui.Scroll(c.Key("list")).Grow(1).Children(func() {
					for _, cm := range cms {
						vw.commentView(c, cm)
					}
				})
				vw.composer(c)
			})
		})
	}, 420, 800)
	tt.Frame()
	field := func() ui.Rect {
		t.Helper()
		r, ok := tt.Find("评论内容")
		if !ok {
			t.Fatalf("no field among %q", tt.Texts())
		}
		return r
	}
	foot := field()
	if foot.Y < 700 {
		t.Fatalf("the field at %v, not at the foot", foot)
	}
	if err := tt.Click("回复 回复乙"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.FramePending() {
		t.Error("the field jumps to the comment rather than flying")
	}
	tt.Advance(time.Second)
	tt.Frame()
	under, _ := tt.Find("第一条回复")
	next, _ := tt.Find("第二条回复")
	if f := field(); f.Y < under.Y+under.H || f.Y+f.H > next.Y {
		t.Fatalf("the field at %v, not between the reply answered %v and the next %v", f, under, next)
	}
	if !tt.Focused("评论内容") {
		t.Error("the field flown to the comment is not focused")
	}
	if len(tt.Texts()) == 0 || countText(tt, "评论内容") != 1 {
		t.Errorf("%d fields show", countText(tt, "评论内容"))
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	tt.Frame()
	if f := field(); f.Y < 700 || vw.ix.replyTo != nil {
		t.Fatalf("after Esc the field is at %v, replying to %v", f, vw.ix.replyTo)
	}
}

func countText(tt *ui.Tester, s string) int {
	n := 0
	for _, x := range tt.Texts() {
		if x == s {
			n++
		}
	}
	return n
}

// Replying to the last reply, the thread's line still curves into that
// reply's avatar, and runs on to the field under it no further.
func TestReplyFieldOutsideThreadLine(t *testing.T) {
	vw := &videoWindow{app: &App{}, st: &vodState{p: commenterVOD{fakeVOD{id: "douyin"}}, auth: &fakeAuth{in: true}}}
	cm := vod.Comment{ID: "a", Content: "峰哥这波明显学生思维了", Author: vod.Author{Name: "无限进步"}, ReplyCount: 1, Replies: []vod.Comment{
		{ID: "a1", Content: "压抑了", Author: vod.Author{Name: "黄昏与猫"}},
	}}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appTheme).Fill().Background(appTheme.Background).Children(func() {
			ui.Column(c).Fill().Children(func() {
				ui.Scroll(c.Key("list")).Grow(1).Children(func() { vw.commentView(c, cm) })
				vw.composer(c)
			})
		})
	}, 420, 600)
	tt.Frame()
	if err := tt.Click("回复 黄昏与猫"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	avatar, _ := tt.Find("查看 黄昏与猫 的主页")
	field, ok := tt.Find("评论内容")
	if !ok || field.Y < avatar.Y+avatar.H {
		t.Fatalf("the field at %v, not under the reply at %v", field, avatar)
	}
	img := tt.Image()
	lit := func(x, y float32) bool {
		r, _, _, _ := img.At(int(x), int(y)).RGBA()
		return r>>8 > 0x20
	}
	x := float32(cmPadX + cmAvatar/2)
	if !lit(x, avatar.Y) {
		t.Error("the line does not run down to the reply answered")
	}
	for y := avatar.Y + avatar.H; y < field.Y+field.H; y += 2 {
		if lit(x, y) {
			t.Fatalf("the line runs on past the last reply, at y %v, to the field at %v", y, field)
		}
	}
}

// Replying in an opened thread, the thread's line runs on unbroken while
// the field flies in, and a line draws itself from under the avatar of
// the one answered into the field, the reply hanging under them.
func TestReplyFieldLinkedUnbroken(t *testing.T) {
	vw := &videoWindow{app: &App{}, st: &vodState{p: commenterVOD{fakeVOD{id: "douyin"}}, auth: &fakeAuth{in: true}}}
	th := &replyThread{started: true, open: true}
	for _, n := range []string{"回复甲", "回复乙", "回复丙", "回复丁"} {
		th.items = append(th.items, vod.Comment{ID: n, Content: n + "的话", Author: vod.Author{Name: n}})
	}
	vw.comments.threads = map[string]*replyThread{"a": th}
	cm := vod.Comment{ID: "a", Content: "主评论", Author: vod.Author{Name: "评论者"}, ReplyCount: 4}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appTheme).Fill().Background(appTheme.Background).Children(func() {
			ui.Column(c).Fill().Children(func() {
				ui.Scroll(c.Key("list")).Grow(1).Children(func() { vw.commentView(c, cm) })
				vw.composer(c)
			})
		})
	}, 420, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	lit := func(x, y float32) bool {
		r, _, _, _ := tt.Image().At(int(x), int(y)).RGBA()
		return r>>8 > 0x20
	}
	avatar, _ := tt.Find("查看 回复乙 的主页")
	link := float32(cmReplyIndent + cmReplyAvatar/2)
	if lit(link, avatar.Y+avatar.H+12) {
		t.Fatal("a line hangs under the reply before it is answered")
	}
	if err := tt.Click("回复 回复乙"); err != nil {
		t.Fatal(err)
	}
	// unbroken checks the thread's line, in frames through a flight, runs
	// whole from the comment's avatar to the last reply's, neither gone
	// in places nor doubled, as pieces moving apart would leave it.
	unbroken := func(when string) {
		t.Helper()
		x := float32(cmPadX + cmAvatar/2)
		for _, ms := range []int{0, 30, 60, 90, 130, 200, 300} {
			tt.Advance(time.Duration(ms) * time.Millisecond)
			tt.Frame()
			last, _ := tt.Find("查看 回复丁 的主页")
			img := tt.Image()
			for y := float32(cmPadY + cmAvatar + 8); y < last.Y; y += 2 {
				r, _, _, _ := img.At(int(x), int(y)).RGBA()
				if r >>= 8; r < 0x20 || r > 0x40 {
					t.Fatalf("%s, %d ms in, the thread's line is %s at y %v (ink %#x)", when, ms, map[bool]string{true: "broken", false: "doubled"}[r < 0x20], y, r)
				}
			}
		}
	}
	unbroken("flying to the reply")
	tt.Advance(time.Second)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	unbroken("flying back")
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("回复 回复乙"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	avatar, _ = tt.Find("查看 回复乙 的主页")
	field, _ := tt.Find("评论内容")
	for y := avatar.Y + avatar.H + 6; y < field.Y; y += 2 {
		if !lit(link, y) {
			t.Fatalf("no line from the one answered down to the field, at y %v (avatar %v, field %v)", y, avatar, field)
		}
	}
	if field.X < link {
		t.Errorf("the field at %v does not hang right of the line at x %v", field, link)
	}
}

// Choosing whom to answer anew in the same thread, the field moves there
// and keeps the focus: typing goes on in it, Esc still stops.
func TestReplyFieldRefocusesInThread(t *testing.T) {
	vw := &videoWindow{app: &App{}, st: &vodState{p: commenterVOD{fakeVOD{id: "douyin"}}, auth: &fakeAuth{in: true}}}
	cm := vod.Comment{ID: "a", Content: "主评论", Author: vod.Author{Name: "评论甲"}, ReplyCount: 2, Replies: []vod.Comment{
		{ID: "a1", Content: "第一条回复", Author: vod.Author{Name: "回复乙"}},
		{ID: "a2", Content: "第二条回复", Author: vod.Author{Name: "回复丙"}},
	}}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appTheme).Fill().Children(func() {
			ui.Column(c).Fill().Children(func() {
				ui.Scroll(c.Key("list")).Grow(1).Children(func() { vw.commentView(c, cm) })
				vw.composer(c)
			})
		})
	}, 420, 700)
	tt.Frame()
	for _, who := range []string{"回复乙", "回复丙", "评论甲"} {
		if err := tt.Click("回复 " + who); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		tt.Frame()
		if vw.ix.replyTo == nil || vw.ix.replyTo.Author.Name != who {
			t.Fatalf("answering %v, not %s", vw.ix.replyTo, who)
		}
		if !tt.Focused("评论内容") {
			t.Fatalf("answering %s, the field is not focused", who)
		}
	}
}

// The field of a reply goes back to the foot once the comment it answers
// is gone from the list, as reread in the other order; else it would
// show nowhere.
func TestStaleReplyDropped(t *testing.T) {
	vw := &videoWindow{}
	r := vod.Comment{ID: "a1"}
	vw.comments.items = []vod.Comment{{ID: "a"}}
	vw.ix.replyTo, vw.ix.replyRoot = &r, "a"
	vw.dropStaleReply()
	if vw.ix.replyTo == nil {
		t.Fatal("dropped while its comment shows")
	}
	vw.comments.items = []vod.Comment{{ID: "b"}}
	vw.dropStaleReply()
	if vw.ix.replyTo != nil || vw.ix.replyRoot != "" {
		t.Fatalf("still answering %v under %q, gone from the list", vw.ix.replyTo, vw.ix.replyRoot)
	}
}

// stuckVOD takes comments, counting them, and never answers.
type stuckVOD struct {
	fakeVOD
	posts *atomic.Int32
}

func (v stuckVOD) PostComment(context.Context, vod.Target, string, string, string) (vod.Comment, error) {
	v.posts.Add(1)
	select {} // on its way for good: the window is never told
}

// A comment on its way is sent once: Enter or 发送 again meanwhile do
// nothing, rather than post it twice over a slow network.
func TestCommentSendsOnce(t *testing.T) {
	var posts atomic.Int32
	vw := &videoWindow{app: &App{}, st: &vodState{p: stuckVOD{fakeVOD{id: "douyin"}, &posts}, auth: &fakeAuth{in: true}}}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appTheme).Fill().Children(func() {
			ui.Column(c).Fill().Children(func() {
				ui.Spacer(c)
				vw.composer(c)
			})
		})
	}, 420, 300)
	tt.Frame()
	if err := tt.Click("评论内容"); err != nil {
		t.Fatal(err)
	}
	tt.Type("说两句")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Click("发送")
	tt.Frame()
	for i := 0; i < 100 && posts.Load() == 0; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	if n := posts.Load(); n != 1 {
		t.Fatalf("sent %d times", n)
	}
}

// A reply is written apart from the comment begun at the foot: the field
// flies to the reply empty, and the comment is there still once back.
func TestReplyDraftApart(t *testing.T) {
	vw := &videoWindow{app: &App{}, st: &vodState{p: commenterVOD{fakeVOD{id: "douyin"}}, auth: &fakeAuth{in: true}}}
	cm := vod.Comment{ID: "a", Content: "主评论", Author: vod.Author{Name: "评论甲"}}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appTheme).Fill().Children(func() {
			ui.Column(c).Fill().Children(func() {
				ui.Scroll(c.Key("list")).Grow(1).Children(func() { vw.commentView(c, cm) })
				vw.composer(c)
			})
		})
	}, 420, 500)
	vw.ix.draft = "写了一半的评论"
	tt.Frame()
	if err := tt.Click("回复 评论甲"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if vw.ix.replyDraft != "" {
		t.Fatalf("the reply starts as %q", vw.ix.replyDraft)
	}
	tt.Type("回复的话")
	tt.Frame()
	if vw.ix.replyDraft != "回复的话" || vw.ix.draft != "写了一半的评论" {
		t.Fatalf("reply %q, comment %q", vw.ix.replyDraft, vw.ix.draft)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	tt.Frame()
	if vw.ix.replyTo != nil || vw.ix.draft != "写了一半的评论" {
		t.Fatalf("back at the foot, answering %v, the comment begun is %q", vw.ix.replyTo, vw.ix.draft)
	}
}

// The answer to a comment sent clears what it was written in only where
// the window still is: not after a swipe to another video, nor a reply
// turned to another meanwhile.
func TestCommentSentLate(t *testing.T) {
	vw := &videoWindow{app: &App{}, st: &vodState{p: fakeVOD{id: "douyin"}}}
	r1, r2 := &vod.Comment{ID: "r1"}, &vod.Comment{ID: "r2"}

	sc := sentComment{text: "旧视频的评论", token: new(struct{})}
	vw.ix = interactState{draft: "新视频的评论"} // swiped on meanwhile
	vw.commentSent(sc, vod.Comment{}, nil)
	if vw.ix.draft != "新视频的评论" {
		t.Errorf("swiped on, the new video's comment became %q", vw.ix.draft)
	}

	sc = sentComment{text: "回复一", answering: r1, root: "a", token: new(struct{})}
	vw.ix = interactState{replyTo: r2, replyRoot: "a", replyDraft: "回复二", sending: sc.token}
	vw.commentSent(sc, vod.Comment{}, nil)
	if vw.ix.replyTo != r2 || vw.ix.replyDraft != "回复二" || vw.ix.sending != nil {
		t.Errorf("turned to another, the reply is to %v, %q, sending %v", vw.ix.replyTo, vw.ix.replyDraft, vw.ix.sending)
	}

	sc = sentComment{text: "回复一", answering: r1, root: "a", token: new(struct{})}
	vw.ix = interactState{replyTo: r1, replyRoot: "a", replyDraft: "回复一", sending: sc.token}
	vw.commentSent(sc, vod.Comment{}, nil)
	if vw.ix.replyTo != nil || vw.ix.replyDraft != "" {
		t.Errorf("sent, the reply is still to %v, %q", vw.ix.replyTo, vw.ix.replyDraft)
	}
}
