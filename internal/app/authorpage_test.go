package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// authorVOD is a platform whose uploaders can be followed, noting each
// follow asked; err, if set, refuses them.
type authorVOD struct {
	fakeVOD
	mu      *sync.Mutex
	follows *[]bool
	err     *error
}

func (p authorVOD) Follow(_ context.Context, _ string, follow bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	*p.follows = append(*p.follows, follow)
	return *p.err
}

// swipeAuthorVOD is authorVOD as Douyin: its videos stand upright.
type swipeAuthorVOD struct{ authorVOD }

func (swipeAuthorVOD) Swipe() {}

// hotAuthorVOD is authorVOD as Bilibili: it lists an uploader's most played.
type hotAuthorVOD struct{ authorVOD }

func (hotAuthorVOD) AuthorHotVideos(context.Context, string, string) (vod.Page, error) {
	return vod.Page{Videos: []vod.Video{{ID: "h1", Title: "播放最多的"}}}, nil
}

type authorScene struct {
	a       *App
	st      *vodState
	ap      *authorPage
	tt      *ui.Tester
	q       postQueue
	mu      sync.Mutex
	follows []bool
	err     error
}

func (s *authorScene) asked() []bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]bool(nil), s.follows...)
}

func (s *authorScene) click(t *testing.T, label string) {
	t.Helper()
	if err := s.tt.Click(label); err != nil {
		t.Fatalf("%v among %q", err, s.tt.Texts())
	}
	s.tt.Frame()
}

// newAuthorScene is the browser's page of uploader u, read, 10 fans, with
// three videos read: 新 (5 likes), 热 (900), 中 (40), newest first.
func newAuthorScene(t *testing.T, wrap func(authorVOD) vod.Provider, signed bool) *authorScene {
	s := &authorScene{q: make(postQueue, 16)}
	base := authorVOD{fakeVOD: fakeVOD{id: "douyin"}, mu: &s.mu, follows: &s.follows, err: &s.err}
	s.a = &App{post: s.q.post}
	s.st = &vodState{p: wrap(base), auth: &fakeAuth{in: signed}}
	l := fixedList([]vod.Video{{ID: "1", Title: "新", Likes: 5}, {ID: "2", Title: "热", Likes: 900}, {ID: "3", Title: "中", Likes: 40}})
	s.ap = &authorPage{id: "u", read: true, videos: l,
		profile: &vod.Profile{Author: vod.Author{ID: "u", Name: "作者"}, Fans: 10, Videos: 3, Sign: "签名"}}
	s.st.author = s.ap
	s.tt = ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appTheme).Fill().Children(func() {
			ui.Column(c).Fill().Children(func() { s.a.authorView(c, s.st, s.ap) })
		})
	}, 1100, 760)
	s.tt.Frame()
	return s
}

// The follow button follows, the fans count going up, and pressed again
// stops; a refusal leaves it as it was.
func TestAuthorPageFollow(t *testing.T) {
	s := newAuthorScene(t, func(p authorVOD) vod.Provider { return p }, true)
	s.click(t, "关注作者")
	s.q.until(t, "followed", func() bool { return s.ap.profile.Followed })
	s.tt.Frame()
	s.tt.Advance(time.Second)
	s.tt.Frame()
	shotTo(t, s.tt, "author-page.png")
	if got := s.asked(); len(got) != 1 || !got[0] {
		t.Fatalf("asked %v", got)
	}
	if s.ap.profile.Fans != 11 || !s.tt.HasText("11") || s.a.toastMsg != "已关注" {
		t.Errorf("fans %d, toast %q, texts %q", s.ap.profile.Fans, s.a.toastMsg, s.tt.Texts())
	}

	s.err = errors.New("操作太频繁")
	s.click(t, "已关注（点击取消）")
	s.q.until(t, "refused", func() bool { return !s.ap.following })
	if !s.ap.profile.Followed || s.ap.profile.Fans != 11 {
		t.Errorf("a refused unfollow kept: followed %v fans %d", s.ap.profile.Followed, s.ap.profile.Fans)
	}

	s.err = nil
	s.tt.Frame()
	s.click(t, "已关注（点击取消）")
	s.q.until(t, "unfollowed", func() bool { return !s.ap.profile.Followed })
	if got := s.asked(); len(got) != 3 || got[2] {
		t.Errorf("asked %v", got)
	}
}

// Signed out, or before the profile says whether they are followed, the
// button asks nothing of the platform.
func TestAuthorPageFollowNotYet(t *testing.T) {
	s := newAuthorScene(t, func(p authorVOD) vod.Provider { return p }, false)
	s.st.auth = nil // no sign-in to open, as a test's
	s.click(t, "关注作者")
	if s.a.toastMsg == "" {
		t.Error("signed out, nothing said")
	}
	s = newAuthorScene(t, func(p authorVOD) vod.Provider { return p }, true)
	s.ap.read = false
	s.click(t, "关注作者")
	if s.ap.following || len(s.asked()) != 0 {
		t.Error("followed before knowing whether they were")
	}
}

// Douyin's page stands its videos upright, and 最热 orders them by likes.
func TestAuthorPageSortByLikes(t *testing.T) {
	s := newAuthorScene(t, func(p authorVOD) vod.Provider { return swipeAuthorVOD{p} }, true)
	if !s.ap.videos.portrait {
		t.Error("Douyin's videos not upright")
	}
	if order(t, s.tt, "新", "热", "中") != "新热中" {
		t.Fatal("not newest first")
	}
	s.click(t, "最热")
	if got := order(t, s.tt, "新", "热", "中"); got != "热中新" {
		t.Errorf("最热 shows %s", got)
	}
	s.click(t, "最新")
	if got := order(t, s.tt, "新", "热", "中"); got != "新热中" {
		t.Errorf("back to 最新 shows %s", got)
	}
}

// Bilibili's 最热 is its own list of the most played.
func TestAuthorPageHotList(t *testing.T) {
	s := newAuthorScene(t, func(p authorVOD) vod.Provider {
		p.fakeVOD.id = "bilibili"
		return hotAuthorVOD{p}
	}, true)
	if !s.tt.HasText("投稿") {
		t.Errorf("Bilibili's videos not called 投稿: %q", s.tt.Texts())
	}
	s.click(t, "最热")
	s.q.until(t, "read the most played", func() bool { return s.ap.hot != nil && len(s.ap.hot.items) == 1 })
	s.tt.Frame()
	if !s.tt.HasText("播放最多的") || s.tt.HasText("中") {
		t.Errorf("最热 shows %q", s.tt.Texts())
	}
	if s.ap.videos.portrait {
		t.Error("Bilibili's videos upright")
	}
}

// order is the titles among names in the order the page shows them, by
// rows then columns.
func order(t *testing.T, tt *ui.Tester, names ...string) string {
	t.Helper()
	type at struct {
		name string
		x, y float32
	}
	var got []at
	for _, n := range names {
		r, ok := tt.Find(n)
		if !ok {
			t.Fatalf("%q not shown among %q", n, tt.Texts())
		}
		got = append(got, at{n, r.X, r.Y})
	}
	for i := range got {
		for j := i + 1; j < len(got); j++ {
			if got[j].y < got[i].y-1 || (got[j].y < got[i].y+1 && got[j].x < got[i].x) {
				got[i], got[j] = got[j], got[i]
			}
		}
	}
	s := ""
	for _, g := range got {
		s += g.name
	}
	return s
}
