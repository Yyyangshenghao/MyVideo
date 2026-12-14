package app

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"myvideo/internal/vod"
	"myvideo/internal/webpage"
)

type verifyVOD struct{ fakeVOD }

func (verifyVOD) Verify(context.Context, string) error { return nil }

// The comments bring Douyin's check up themselves, once a read: a read held
// back again after one was passed is the user's to decide (去验证). A read
// coming while a check is open goes on with it, told as it ends.
func TestAutoVerifyOnce(t *testing.T) {
	st := &vodState{p: verifyVOD{fakeVOD{id: "douyin"}}, page: &webpage.Page{}}
	a := &App{}
	held := &vod.VerifyRequired{Key: "/aweme/v1/web/comment/list/"}
	if a.autoVerify(st, errors.New("网络错误"), false, func(error) {}) {
		t.Fatal("a check opened for a read not held back for one")
	}
	if a.autoVerify(st, held, true, func(error) {}) {
		t.Fatal("a check opened again for a read verified already")
	}

	vs := &verifySheet{st: st, cancel: func() {}}
	a.verify = vs
	var got []error
	if !a.autoVerify(st, held, false, func(err error) { got = append(got, err) }) {
		t.Fatal("no check for a read held back")
	}
	if len(vs.done) != 1 {
		t.Fatalf("the read did not go on with the open check: %d", len(vs.done))
	}
	a.endVerify(vs, nil)
	if a.verify != nil || len(got) != 1 || got[0] != nil {
		t.Fatalf("passing the check: open %v, reads told %v", a.verify != nil, got)
	}

	vs = &verifySheet{st: st, cancel: func() {}}
	a.verify = vs
	a.autoVerify(st, held, false, func(err error) { got = append(got, err) })
	a.closeVerify()
	if len(got) != 2 || !errors.Is(got[1], context.Canceled) {
		t.Fatalf("a check let go does not tell its reads: %v", got)
	}
}

// Replies open in batches, as MyDouyin 0.3.14's (#708): 5, then 5 more a
// click from what was read, reading a page only once the batch runs past
// it, till none are left: 展开 every time, beside 收起.
func TestRepliesInBatches(t *testing.T) {
	for _, tc := range []struct {
		total, pageSize int
		steps           []int
	}{
		{3, 20, []int{3}},
		{20, 20, []int{5, 10, 15, 20}},
		{32, 20, []int{5, 10, 15, 20, 25, 30, 32}},
		{24, 20, []int{5, 10, 15, 20, 24}},
		{19, 8, []int{5, 8, 13, 16, 19}},
	} {
		t.Run(fmt.Sprint(tc.total), func(t *testing.T) {
			pages := 0
			th := &replyThread{open: true}
			read := func() { // loadReplies, reading on while the batch runs past what was read
				for {
					start := pages * tc.pageSize
					pages++
					for i := start; i < min(start+tc.pageSize, tc.total); i++ {
						th.items = append(th.items, vod.Comment{ID: fmt.Sprint(i + 1)})
					}
					th.started, th.next = true, ""
					if start+tc.pageSize < tc.total {
						th.next = "more"
					}
					if th.next == "" || len(th.items) >= th.limit {
						return
					}
				}
			}
			read()
			for i, want := range tc.steps {
				if i > 0 {
					note, n := th.nextBatch(int64(tc.total))
					if note != "展开" {
						t.Fatalf("step %d offers %q, want 展开", i, note)
					}
					th.limit = n
					if n > len(th.items) {
						read()
					}
				}
				if got := th.visible(); got != want {
					t.Fatalf("step %d shows %d, want %d", i, got, want)
				}
				if wantPages := (want + tc.pageSize - 1) / tc.pageSize; pages != wantPages {
					t.Fatalf("%d shown after reading %d pages, want %d", want, pages, wantPages)
				}
			}
			if note, _ := th.nextBatch(int64(tc.total)); note != "" {
				t.Fatalf("offers %q after the last reply", note)
			}
		})
	}
}

// Douyin's page is kept while the comments show to someone signed in: their
// replies and reads held back go through the page that passed its check,
// and one made anew would be held back again (MyDouyin #645).
func TestCommentsNeedPage(t *testing.T) {
	acct := &fakeAuth{}
	st := &vodState{p: fakeVOD{id: "douyin"}, auth: acct}
	vw := &videoWindow{st: st, sidebar: true, side: 2}
	a := &App{videos: map[string]*videoWindow{"k": vw}}
	if a.commentsNeedPage(st) {
		t.Fatal("kept for someone signed out")
	}
	acct.in = true
	if !a.commentsNeedPage(st) {
		t.Fatal("not kept while the comments show")
	}
	vw.side = 3
	if a.commentsNeedPage(st) {
		t.Fatal("kept on another tab")
	}
	vw.side, vw.sidebar = 2, false
	if a.commentsNeedPage(st) {
		t.Fatal("kept with the side panel shut")
	}
	delete(a.videos, "k")
	vw.sidebar = true
	st.swipe = &swipePane{vw: vw}
	if !a.commentsNeedPage(st) {
		t.Fatal("not kept while the swipe page's comments show")
	}
}

type fakeAuth struct {
	vod.Auth
	in bool
}

func (f *fakeAuth) Account() (vod.Account, bool) { return vod.Account{}, f.in }
