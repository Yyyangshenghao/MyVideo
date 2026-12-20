package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

type likeCall struct {
	id          string
	reply, like bool
}

// likerVOD is Douyin, its comments to like, noting each like asked.
type likerVOD struct {
	commenterVOD
	mu    *sync.Mutex
	calls *[]likeCall
	err   *error
}

func (v likerVOD) LikeComment(_ context.Context, _ vod.Target, id string, reply, like bool) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	*v.calls = append(*v.calls, likeCall{id, reply, like})
	return *v.err
}

type likeScene struct {
	vw    *videoWindow
	tt    *ui.Tester
	q     postQueue
	mu    sync.Mutex
	calls []likeCall
	err   error
}

func (s *likeScene) called() []likeCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]likeCall(nil), s.calls...)
}

// newLikeScene is a comment, a, with one reply, a1, the account liked.
func newLikeScene(t *testing.T, p vod.Provider, signed bool) *likeScene {
	s := &likeScene{q: make(postQueue, 16)}
	if lv, ok := p.(likerVOD); ok {
		lv.mu, lv.calls, lv.err = &s.mu, &s.calls, &s.err
		p = lv
	}
	s.vw = &videoWindow{app: &App{}, st: &vodState{p: p, auth: &fakeAuth{in: signed}}, post: s.q.post}
	cms := []vod.Comment{{ID: "a", Content: "第一条评论", Author: vod.Author{Name: "评论甲"}, Likes: 5, ReplyCount: 1,
		Replies: []vod.Comment{{ID: "a1", Content: "第一条回复", Author: vod.Author{Name: "回复乙"}, Likes: 2, Liked: true}}}}
	s.tt = ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appTheme).Fill().Children(func() {
			ui.Scroll(c.Key("list")).Fill().Children(func() {
				for _, cm := range cms {
					s.vw.commentView(c, cm)
				}
			})
		})
	}, 420, 600)
	s.tt.Frame()
	return s
}

func (s *likeScene) click(t *testing.T, label string) {
	t.Helper()
	if err := s.tt.Click(label); err != nil {
		t.Fatalf("%v among %q", err, s.tt.Texts())
	}
	s.tt.Frame()
}

// The heart likes a comment at once, and a reply as a reply; pressed
// again it takes the like back. A liked heart is the platform's red.
func TestCommentLike(t *testing.T) {
	s := newLikeScene(t, likerVOD{commenterVOD: commenterVOD{fakeVOD{id: "douyin"}}}, true)
	if !s.tt.HasText("5") || !s.tt.HasText("2") {
		t.Fatalf("counts read: %q", s.tt.Texts())
	}
	if !heartIs(s.tt, "取消点赞", colDYRed) {
		t.Error("the liked reply's heart is not Douyin's red")
	}

	s.click(t, "点赞") // a, the only one not liked
	if !s.tt.HasText("6") {
		t.Errorf("the count did not go up at once: %q", s.tt.Texts())
	}
	s.q.until(t, "liked a", func() bool { return len(s.called()) == 1 })
	shotTo(t, s.tt, "comment-like.png")
	if got := s.called()[0]; got != (likeCall{"a", false, true}) {
		t.Errorf("asked %+v", got)
	}

	// The reply's like taken back: the first 取消点赞 is now a's, so take
	// a's back first, then a1's.
	s.click(t, "取消点赞")
	s.q.until(t, "took a's back", func() bool { return len(s.called()) == 2 })
	s.click(t, "取消点赞")
	s.q.until(t, "took a1's back", func() bool { return len(s.called()) == 3 })
	if got := s.called()[1:]; got[0] != (likeCall{"a", false, false}) || got[1] != (likeCall{"a1", true, false}) {
		t.Errorf("asked %+v", got)
	}
	if !s.tt.HasText("5") || !s.tt.HasText("1") || s.tt.HasText("取消点赞") {
		t.Errorf("after taking both back: %q", s.tt.Texts())
	}
}

// A like the platform refuses goes back, and says why.
func TestCommentLikeRefused(t *testing.T) {
	s := newLikeScene(t, likerVOD{commenterVOD: commenterVOD{fakeVOD{id: "douyin"}}}, true)
	s.err = errors.New("操作太频繁")
	s.click(t, "点赞")
	s.q.until(t, "told the refusal", func() bool { return s.vw.ix.notice != "" })
	s.tt.Frame()
	if s.tt.HasText("6") || !s.tt.HasText("5") {
		t.Errorf("the count kept a like refused: %q", s.tt.Texts())
	}
	if !strings.Contains(s.vw.ix.notice, "点赞失败") {
		t.Errorf("notice %q", s.vw.ix.notice)
	}
}

// Signed out, the heart asks for a login and likes nothing.
func TestCommentLikeSignedOut(t *testing.T) {
	s := newLikeScene(t, likerVOD{commenterVOD: commenterVOD{fakeVOD{id: "douyin"}}}, false)
	s.click(t, "点赞")
	if len(s.called()) != 0 || s.vw.ix.notice != "登录douyin后可以给评论点赞" || s.tt.HasText("6") {
		t.Errorf("calls %v notice %q texts %q", s.called(), s.vw.ix.notice, s.tt.Texts())
	}
}

// A platform that cannot like comments only counts them.
func TestCommentLikeCountOnly(t *testing.T) {
	s := newLikeScene(t, commenterVOD{fakeVOD{id: "douyin"}}, true)
	if _, ok := s.tt.Find("5 个赞"); !ok {
		t.Fatalf("no count-only heart among %q", s.tt.Texts())
	}
	if err := s.tt.Click("点赞"); err == nil {
		t.Error("a heart to press where the platform likes no comment")
	}
}

// heartIs says whether the heart of the button labelled label has ink in it.
func heartIs(tt *ui.Tester, label string, ink ui.Color) bool {
	r, ok := tt.Find(label)
	if !ok {
		return false
	}
	img := tt.Image()
	scale := float32(img.Bounds().Dx()) / 420
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.H; x++ { // the icon, at the button's left
			c := img.RGBAAt(int(x*scale), int(y*scale))
			if nearByte(c.R, ink.R) && nearByte(c.G, ink.G) && nearByte(c.B, ink.B) {
				return true
			}
		}
	}
	return false
}

func nearByte(a, b uint8) bool { return int(a) > int(b)-12 && int(a) < int(b)+12 }
