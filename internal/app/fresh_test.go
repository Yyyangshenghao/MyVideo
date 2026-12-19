package app

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/site"
)

// freshSource is a list's rooms as the site has them now: round r's page
// p holds rooms "r-p-0", "r-p-1"; three pages in all.
type freshSource struct {
	endless atomic.Bool // pages without end, not three
	round   atomic.Int32
	reads   atomic.Int32
	fail    atomic.Bool
}

func (s *freshSource) fetch(_ context.Context, page int) (site.RoomPage, error) {
	s.reads.Add(1)
	if s.fail.Load() {
		return site.RoomPage{}, errors.New("down")
	}
	r := s.round.Load()
	return site.RoomPage{Rooms: []site.Room{{ID: fmt.Sprint(r, "-", page, "-0")}, {ID: fmt.Sprint(r, "-", page, "-1")}}, HasMore: page < 3 || s.endless.Load()}, nil
}

// freshList is a list of src's rooms read as far as pages, at readAt.
func freshList(src *freshSource, pages int, readAt time.Time) *roomList {
	l := newRoomList(src.fetch)
	for p := 1; p <= pages; p++ {
		rp, _ := src.fetch(context.Background(), p)
		for _, r := range rp.Rooms {
			l.seen[r.ID] = true
			l.items = append(l.items, r)
		}
		l.page, l.more = p, rp.HasMore
	}
	l.readAt = readAt
	src.reads.Store(0)
	return l
}

func ids(rs []site.Room) []string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = r.ID
	}
	return out
}

// Read again, a list keeps showing what it had till the rooms read again
// are swapped in whole: as many pages as it held, never emptied.
func TestRevalidateKeepsShownTillSwapped(t *testing.T) {
	src := &freshSource{}
	l := freshList(src, 2, time.Now())
	src.round.Store(1)
	done := make(chan struct{}, 1)
	revalidate(syncUpdate(done), l)
	waitDone(t, done)
	if got := ids(l.items); len(got) != 4 || got[0] != "0-1-0" {
		t.Fatalf("shown before swapped in: %v", got)
	}
	if l.fresh == nil || src.reads.Load() != 2 {
		t.Fatalf("read %d pages, fresh %v; want the 2 held", src.reads.Load(), l.fresh)
	}
	l.applyFresh()
	if got := ids(l.items); len(got) != 4 || got[0] != "1-1-0" || got[3] != "1-2-1" || l.page != 2 || !l.more {
		t.Fatalf("swapped in %v, page %d more %v", got, l.page, l.more)
	}
}

// However far down it was read, at most freshPages are read again: those
// further come as they are scrolled to.
func TestRevalidateReadsFewPages(t *testing.T) {
	src := &freshSource{}
	l := freshList(src, 3, time.Now())
	l.page = 9 // scrolled far down a list without end
	src.endless.Store(true)
	done := make(chan struct{}, 1)
	revalidate(syncUpdate(done), l)
	waitDone(t, done)
	if n := src.reads.Load(); n != freshPages {
		t.Fatalf("read %d pages again, want %d", n, freshPages)
	}
}

// A failed read keeps what is shown, says nothing, and waits till due again.
func TestRevalidateFailKeepsShown(t *testing.T) {
	src := &freshSource{}
	old := time.Now().Add(-time.Hour)
	l := freshList(src, 1, old)
	src.fail.Store(true)
	done := make(chan struct{}, 1)
	revalidate(syncUpdate(done), l)
	waitDone(t, done)
	if len(l.items) != 2 || l.err != nil || l.fresh != nil || l.revalidating {
		t.Fatalf("items %v err %v fresh %v", ids(l.items), l.err, l.fresh)
	}
	if !l.readAt.After(old) {
		t.Fatal("a failed read is tried again at once, over and over")
	}
}

// Emptied and read anew (刷新) while it was read again, what was read
// again is dropped.
func TestRevalidateDroppedByReset(t *testing.T) {
	src := &freshSource{}
	l := freshList(src, 1, time.Now())
	var queued func()
	ready := make(chan struct{})
	revalidate(func(f func()) { queued = f; close(ready) }, l)
	<-ready
	l.reset()
	queued()
	if l.fresh != nil || l.revalidating {
		t.Fatal("rooms read before 刷新 were kept")
	}
}

// Swapping in lets go of a page being read past what was shown, which
// would land after rooms it no longer follows.
func TestApplyFreshDropsPageInFlight(t *testing.T) {
	src := &freshSource{}
	l := freshList(src, 1, time.Now())
	l.loading = true
	gen := l.gen
	l.fresh = &freshRooms{rooms: []site.Room{{ID: "a"}, {ID: "a"}, {ID: ""}, {ID: "b"}}, page: 1, more: true, at: time.Now()}
	l.applyFresh()
	if l.loading || l.gen == gen {
		t.Fatal("the page in flight was kept")
	}
	if got := ids(l.items); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("swapped in %v, want a b once each", got)
	}
}

// freshView shows l, kept fresh, in a Tester, reading again through done:
// what a read hands the main thread waits there for waitRead to run it, on
// the test's goroutine, as the window's Update runs it on the main thread.
func freshView(l *roomList, done chan func()) *ui.Tester {
	return ui.NewTester(func(c *ui.Context) {
		keepFreshOn(c, func(f func()) { done <- f }, l)
	}, 200, 100)
}

// waitRead waits for a read again and hands on what it read, or reports
// none came.
func waitRead(done chan func()) bool {
	select {
	case f := <-done:
		f()
		return true
	case <-time.After(2 * time.Second):
		return false
	}
}

// 关注 shows who went live: read again each followPageFresh while it
// shows, without the view built again for it, and swapped in at once.
func TestFollowPageReadAgainWhileShown(t *testing.T) {
	src := &freshSource{}
	l := freshList(src, 1, time.Now())
	l.stale, l.anywhere = followPageFresh, true
	done := make(chan func(), 1)
	tt := freshView(l, done)
	tt.Frame()
	if src.reads.Load() != 0 {
		t.Fatal("read again while fresh")
	}
	src.round.Store(1)
	l.readAt = l.readAt.Add(-followPageFresh) // a minute on, by the wall's clock
	tt.Advance(followPageFresh + time.Second)
	if !waitRead(done) {
		t.Fatal("not read again once a minute old")
	}
	tt.Frame()
	if got := ids(l.items); got[0] != "1-1-0" {
		t.Fatalf("not swapped in: %v", got)
	}
}

// Behind another window, a list is not read again; coming back to the
// front, it is, once stale.
func TestFreshWaitsForWindowInFront(t *testing.T) {
	src := &freshSource{}
	l := freshList(src, 1, time.Now())
	l.stale = recommendPageFresh
	done := make(chan func(), 1)
	tt := freshView(l, done) // its first frame, in front and fresh
	tt.SetWindowActive(false)
	l.readAt = time.Now().Add(-time.Hour)
	tt.Frame()
	if waitReadShort(done) {
		t.Fatal("read again behind another window")
	}
	tt.SetWindowActive(true)
	tt.Frame()
	if !waitRead(done) {
		t.Fatal("not read again coming back to the front")
	}
}

func waitReadShort(done chan func()) bool {
	select {
	case f := <-done:
		f()
		return true
	case <-time.After(100 * time.Millisecond):
		return false
	}
}

// Chosen again (expire), a list is read again however fresh, as 历史 has
// no time of its own.
func TestExpireReadsAgain(t *testing.T) {
	src := &freshSource{}
	l := freshList(src, 1, time.Now())
	done := make(chan func(), 1)
	tt := freshView(l, done)
	tt.Frame()
	if waitReadShort(done) {
		t.Fatal("read again unasked")
	}
	l.expire()
	tt.Frame()
	if !waitRead(done) {
		t.Fatal("not read again once chosen again")
	}
}

// 推荐 read again is swapped in only with its first room in view, so what
// is looked at further down does not change under the pointer.
func TestRecommendSwapsOnlyAtTop(t *testing.T) {
	l := freshList(&freshSource{}, 1, time.Now())
	l.stale = recommendPageFresh
	l.fresh = &freshRooms{rooms: []site.Room{{ID: "new"}}, page: 1, at: time.Now()}
	tt := freshView(l, make(chan func(), 1))
	tt.Frame()
	if l.items[0].ID == "new" {
		t.Fatal("swapped in scrolled down")
	}
	l.topInView = true
	tt.Frame()
	if l.items[0].ID != "new" || l.fresh != nil {
		t.Fatal("not swapped in at the top")
	}
}

// In the real grid of 推荐: scrolled down, its first room out of view, the
// rooms read again wait; scrolled back to the top, they are swapped in.
func TestRecommendGridSwapsAtTop(t *testing.T) {
	a := linkApp()
	a.sites = map[string]*siteState{}
	s := a.platforms[0].live
	l := newRoomList(nil)
	for i := range 80 {
		r := site.Room{ID: fmt.Sprint("old-", i), Title: "t", User: "u"}
		l.seen[r.ID] = true
		l.items = append(l.items, r)
	}
	l.page, l.more, l.readAt, l.stale = 1, false, time.Now(), recommendPageFresh
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appTheme).Fill().Children(func() { a.rooms(c, s, l) })
	}, 1000, 700)
	tt.Frame()
	tt.Frame()
	if !l.topInView {
		t.Fatal("at the top, its first room is not seen in view")
	}
	tt.Scroll(500, 350, 0, 3000)
	tt.Frame()
	tt.Frame()
	if l.topInView {
		t.Fatal("scrolled down, its first room is seen in view")
	}
	l.fresh = &freshRooms{rooms: []site.Room{{ID: "new-0"}, {ID: "new-1"}}, page: 1, at: time.Now()}
	tt.Frame()
	if l.items[0].ID != "old-0" {
		t.Fatal("swapped in while scrolled down")
	}
	tt.Scroll(500, 350, 0, -6000)
	for range 3 {
		tt.Frame()
	}
	if l.items[0].ID != "new-0" {
		t.Fatalf("not swapped in back at the top: %v", l.items[0].ID)
	}
}

// Choosing 关注 again reads it again with what it showed still shown,
// rather than emptying it to read it anew (a skeleton flashing each time).
func TestFollowPageShownKeepsRooms(t *testing.T) {
	a := linkApp()
	a.sites = map[string]*siteState{}
	var p *platform
	for _, q := range a.platforms {
		if q.live != nil && q.followPage() >= 0 {
			p = q
			break
		}
	}
	if p == nil {
		t.Skip("no platform with 关注")
	}
	st := a.state(p.live)
	l := freshList(&freshSource{}, 1, time.Now())
	st.followed = l
	p.page = p.followPage()
	a.pageShown(p)
	if st.followed != l || len(l.items) == 0 || !l.due {
		t.Fatalf("followed %p (was %p), %d rooms, due %v", st.followed, l, len(l.items), l.due)
	}
}

// A list read with no rooms (抖音's 关注 lists only those live, none at
// first) is kept fresh too, so those going live show; one being read, or
// failed, is not: it reads on its own, or offers 重试.
func TestSettledIncludesEmpty(t *testing.T) {
	for _, c := range []struct {
		name string
		l    roomList
		want bool
	}{
		{"rooms", roomList{pager: pager[site.Room]{items: []site.Room{{ID: "1"}}}, more: true}, true},
		{"none, all read", roomList{}, true},
		{"none yet", roomList{more: true}, false},
		{"being read", roomList{pager: pager[site.Room]{items: []site.Room{{ID: "1"}}, loading: true}}, false},
		{"failed", roomList{pager: pager[site.Room]{err: errors.New("down")}}, false},
	} {
		if got := c.l.settled(); got != c.want {
			t.Errorf("%s: settled %v, want %v", c.name, got, c.want)
		}
	}
	src := &freshSource{}
	l := newRoomList(src.fetch)
	l.more, l.page, l.readAt = false, 1, time.Now() // read: none live
	src.round.Store(1)
	done := make(chan struct{}, 1)
	revalidate(syncUpdate(done), l)
	waitDone(t, done)
	if l.fresh == nil {
		t.Fatal("an empty list is not read again")
	}
	l.applyFresh()
	if len(l.items) == 0 {
		t.Fatal("rooms read again into an empty list are not shown")
	}
}

// Chosen again after its read failed, a list is read anew (its error
// gone), as before; read, it is kept, shown while read again.
func TestPageShownDropsFailed(t *testing.T) {
	if l := expireOrDrop(&roomList{pager: pager[site.Room]{err: errors.New("down")}}); l != nil {
		t.Fatal("a failed list is kept, its error shown till ⌘R")
	}
	l := &roomList{}
	if expireOrDrop(l) != l || !l.due {
		t.Fatal("a list read is dropped, or not read again")
	}
	if expireOrDrop(nil) != nil {
		t.Fatal("none made")
	}
}

// ⌘R empties a list to read anew: what was read again before is dropped,
// not swapped in over what ⌘R reads.
func TestResetDropsFresh(t *testing.T) {
	l := freshList(&freshSource{}, 1, time.Now())
	l.fresh = &freshRooms{rooms: []site.Room{{ID: "before"}}, page: 1, at: time.Now()}
	l.due = true
	l.reset()
	if l.fresh != nil || l.due {
		t.Fatal("what was read before ⌘R is kept to swap in")
	}
}

// 关注 read again past freshPagesAnywhere pages keeps those shown further
// down, rather than shrinking under the pointer; read again whole, it is
// as read.
func TestApplyFreshKeepsShownPastRead(t *testing.T) {
	l := &roomList{page: 12, more: true}
	l.seen = map[string]bool{}
	for _, id := range []string{"a", "b", "c", "d"} {
		l.seen[id] = true
		l.items = append(l.items, site.Room{ID: id})
	}
	l.fresh = &freshRooms{rooms: []site.Room{{ID: "b"}, {ID: "x"}}, page: freshPagesAnywhere, more: true, at: time.Now()}
	l.applyFresh()
	if got := ids(l.items); fmt.Sprint(got) != "[b x a c d]" || l.page != 12 || !l.more {
		t.Fatalf("items %v page %d more %v; want [b x a c d] 12 true", got, l.page, l.more)
	}
	l.fresh = &freshRooms{rooms: []site.Room{{ID: "x"}}, page: 2, more: false, at: time.Now()}
	l.applyFresh()
	if got := ids(l.items); fmt.Sprint(got) != "[x]" || l.page != 2 || l.more {
		t.Fatalf("read again whole: items %v page %d more %v", got, l.page, l.more)
	}
}

// 关注, swapped in wherever it is scrolled, is read again further than 推荐:
// all the pages a long list of followed holds, up to freshPagesAnywhere.
func TestRevalidateFollowReadsItsPages(t *testing.T) {
	src := &freshSource{}
	src.endless.Store(true)
	l := freshList(src, 3, time.Now())
	l.page, l.anywhere = 7, true
	done := make(chan struct{}, 1)
	revalidate(syncUpdate(done), l)
	waitDone(t, done)
	if n := src.reads.Load(); n != 7 {
		t.Fatalf("read %d pages again, want the 7 shown", n)
	}
}

// waitDone waits for a read again to hand on what it read, failing the test
// rather than hanging when none was started.
func waitDone(t *testing.T, done chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("not read again")
	}
}

// Scrolled down a little, the first row cut at the top, 推荐 is not at its
// top: the rows below are being looked at, and nothing is swapped in.
func TestRecommendGridNotTopWhenFirstCut(t *testing.T) {
	a := linkApp()
	a.sites = map[string]*siteState{}
	s := a.platforms[0].live
	l := newRoomList(nil)
	for i := range 80 {
		r := site.Room{ID: fmt.Sprint("old-", i), Title: "t", User: "u"}
		l.seen[r.ID] = true
		l.items = append(l.items, r)
	}
	l.page, l.more, l.readAt, l.stale = 1, false, time.Now(), recommendPageFresh
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appTheme).Fill().Children(func() { a.rooms(c, s, l) })
	}, 1000, 700)
	tt.Frame()
	tt.Scroll(500, 350, 0, 80) // some of the first row still shows
	tt.Frame()
	tt.Frame()
	if l.topInView {
		t.Fatal("with the first row cut, the list is taken to be at its top")
	}
}
