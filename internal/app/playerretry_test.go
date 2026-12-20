package app

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"myvideo/internal/media"
	"myvideo/internal/site"
)

// lineSite is a live room with three lines, off air while offline.
type lineSite struct {
	site.Site
	mu      sync.Mutex
	offline bool
	details int
	streams int
}

func (*lineSite) ID() string   { return "huya" }
func (*lineSite) Name() string { return "虎牙" }
func (s *lineSite) Detail(_ context.Context, id string) (*site.Detail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.details++
	if s.offline {
		return nil, site.ErrOffline
	}
	return &site.Detail{ID: id, Title: "直播间", User: "主播"}, nil
}
func (*lineSite) Qualities(context.Context, *site.Detail) ([]site.Quality, error) {
	return []site.Quality{{Name: "原画"}}, nil
}
func (s *lineSite) Stream(context.Context, *site.Detail, site.Quality) (site.Stream, error) {
	s.mu.Lock()
	s.streams++
	s.mu.Unlock()
	return site.Stream{URLs: []string{"l1", "l2", "l3"}}, nil
}
func (s *lineSite) LiveStatus(context.Context, string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.offline, nil
}
func (s *lineSite) count(n *int) int { s.mu.Lock(); defer s.mu.Unlock(); return *n }
func (s *lineSite) setOffline(o bool) {
	s.mu.Lock()
	s.offline = o
	s.mu.Unlock()
}

// fakeLines opens the lines but those failing, noting each tried.
type fakeLines struct {
	mu      sync.Mutex
	failing map[string]bool
	tried   []string
}

func (f *fakeLines) open(_ context.Context, url string, _ media.StreamOptions) (*streamPlayer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tried = append(f.tried, url)
	if f.failing[url] {
		return nil, errors.New("连不上")
	}
	return &streamPlayer{live: &fakeLive{}}, nil
}

func (f *fakeLines) triedSoFar() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.tried)
}

func useLines(t *testing.T, failing ...string) *fakeLines {
	f := &fakeLines{failing: map[string]bool{}}
	for _, u := range failing {
		f.failing[u] = true
	}
	old := liveOpener
	liveOpener = f.open
	t.Cleanup(func() { liveOpener = old })
	return f
}

func newLinePlayer(s *lineSite) (*playerWindow, postQueue) {
	q := make(postQueue, 64)
	a := &App{}
	pw := &playerWindow{app: a, key: "huya/1", site: s, room: site.Room{ID: "1"}, chat: newLiveDanmaku(&a.danmaku), post: q.post}
	return pw, q
}

// A line that cannot connect gives way to the next.
func TestLiveTriesLines(t *testing.T) {
	lines := useLines(t, "l1")
	s := &lineSite{}
	pw, q := newLinePlayer(s)
	pw.load(-1)
	q.until(t, "played", func() bool { return pw.player != nil })
	if pw.line != 1 || pw.status != "" || pw.err != nil || pw.detail == nil || pw.quality != "原画" {
		t.Errorf("line %d status %q err %v detail %v quality %q", pw.line, pw.status, pw.err, pw.detail, pw.quality)
	}
	if got := lines.triedSoFar(); !slices.Equal(got, []string{"l1", "l2"}) {
		t.Errorf("tried %v", got)
	}
	pw.stop()
}

// With no line connecting, the window says so.
func TestLiveAllLinesFail(t *testing.T) {
	useLines(t, "l1", "l2", "l3")
	pw, q := newLinePlayer(&lineSite{})
	pw.load(-1)
	q.until(t, "failed", func() bool { return pw.err != nil })
	if pw.err.Error() != "所有线路都连不上" || pw.player != nil {
		t.Errorf("err %v player %v", pw.err, pw.player)
	}
}

// A streamer off air is waited for, and played once on again, read anew.
func TestLiveWaitsForStreamer(t *testing.T) {
	old := offlinePoll
	offlinePoll = 5 * time.Millisecond
	t.Cleanup(func() { offlinePoll = old })
	useLines(t)
	s := &lineSite{offline: true}
	pw, q := newLinePlayer(s)
	pw.load(-1)
	q.until(t, "waited for the streamer", func() bool { return pw.offline })
	if pw.err != nil {
		t.Errorf("off air shown as an error: %v", pw.err)
	}
	s.setOffline(false)
	q.until(t, "played once on air", func() bool { return pw.player != nil })
	if pw.offline || s.count(&s.details) != 2 {
		t.Errorf("offline %v, detail read %d times", pw.offline, s.count(&s.details))
	}
	pw.stop()
}

// A drop plays on from the next line at once; past the last, after a
// wait, on lines asked anew.
func TestLiveDropsReconnect(t *testing.T) {
	lines := useLines(t)
	s := &lineSite{}
	pw, q := newLinePlayer(s)
	pw.load(-1)
	q.until(t, "played", func() bool { return pw.player != nil })

	for want := 1; want <= 2; want++ {
		pw.dropped()
		q.until(t, "played on", func() bool { return pw.player != nil && pw.line == want })
	}
	if s.count(&s.streams) != 1 {
		t.Fatalf("lines asked %d times on going to the next", s.count(&s.streams))
	}

	pw.dropped() // the third in a row, past the last line
	if pw.player != nil || pw.status != "连接中断，2 秒后重连（第 3 次）…" {
		t.Fatalf("player %v status %q", pw.player, pw.status)
	}
	q.until(t, "reconnected", func() bool { return pw.player != nil })
	if pw.line != 0 || s.count(&s.streams) != 2 {
		t.Errorf("line %d, lines asked %d times", pw.line, s.count(&s.streams))
	}
	if got := lines.triedSoFar(); !slices.Equal(got, []string{"l1", "l2", "l3", "l1"}) {
		t.Errorf("tried %v", got)
	}
	pw.stop()
}

// A retry waiting does nothing once the window loaded anew or stopped.
func TestLiveRetryCancelled(t *testing.T) {
	lines := useLines(t)
	pw, q := newLinePlayer(&lineSite{})
	pw.load(-1)
	q.until(t, "played", func() bool { return pw.player != nil })
	pw.drops, pw.line = 2, 2
	pw.dropped() // waits 2s
	pw.stop()    // as closing does
	tried := len(lines.triedSoFar())
	deadline := time.After(2500 * time.Millisecond)
	for done := false; !done; {
		select {
		case f := <-q:
			f()
		case <-deadline:
			done = true
		}
	}
	if pw.player != nil || len(lines.triedSoFar()) != tried {
		t.Errorf("a retry from before the stop played: tried %v", lines.triedSoFar())
	}
}
