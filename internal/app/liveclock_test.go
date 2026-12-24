package app

import (
	"io"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// slowLive is a source whose getters wait, while held, as AVPlayer's do
// while it loads, buffers or seeks; its clock runs at 1× while playing.
type slowLive struct {
	fakeLive
	mu       sync.Mutex
	held     chan struct{} // closed: not held
	start    time.Time     // when the clock last started
	base     time.Duration // the position then
	dur      time.Duration
	playing  bool
	frameErr error
	frames   int // Frame calls
	gets     int // getter calls
}

func newSlowLive(dur time.Duration) *slowLive {
	free := make(chan struct{})
	close(free)
	return &slowLive{held: free, dur: dur}
}

func (l *slowLive) hold() func() {
	l.mu.Lock()
	ch := make(chan struct{})
	l.held = ch
	l.mu.Unlock()
	return func() { close(ch) }
}

func (l *slowLive) wait() {
	l.mu.Lock()
	ch := l.held
	l.gets++
	l.mu.Unlock()
	<-ch
}

func (l *slowLive) posLocked() time.Duration {
	if l.playing {
		return min(l.base+time.Since(l.start), l.dur)
	}
	return l.base
}

func (l *slowLive) Position() time.Duration {
	l.wait()
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.posLocked()
}
func (l *slowLive) Duration() time.Duration { l.wait(); return l.dur }
func (l *slowLive) UntilEnd() time.Duration {
	l.wait()
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.dur - l.posLocked()
}
func (l *slowLive) Seeking() bool     { l.wait(); return false }
func (l *slowLive) MaxSpeed() float64 { l.wait(); return 2 }
func (l *slowLive) Play() {
	l.mu.Lock()
	l.base, l.start, l.playing = l.posLocked(), time.Now(), true
	l.mu.Unlock()
}
func (l *slowLive) Pause() { l.mu.Lock(); l.base, l.playing = l.posLocked(), false; l.mu.Unlock() }
func (l *slowLive) Seek(at time.Duration) {
	l.mu.Lock()
	l.base, l.start, l.frameErr = at, time.Now(), nil
	l.mu.Unlock()
}
func (l *slowLive) Frame() (ui.VideoFrame, error) {
	l.wait()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.frames++
	return ui.VideoFrame{}, l.frameErr
}

func (l *slowLive) counts() (frames, gets int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.frames, l.gets
}

// within fails t unless f returns within d.
func within(t *testing.T, d time.Duration, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { f(); close(done) }()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatalf("%s waited on the player for over %v: the main thread would stall", what, d)
	}
}

// What a player window builds each frame — the picture's update, its end,
// the clock, the danmaku's clock, the speed menu — must not wait on a
// player that makes its askers wait (the stalls the dev monitor recorded,
// the main thread in AVPlayer's currentTime).
func TestNativePlayerFrameDoesNotWaitOnPlayer(t *testing.T) {
	src := newSlowLive(5 * time.Minute)
	src.Play()
	p := newNativePlayer(src, true, 1920, 1080)
	defer p.Close()
	release := src.hold()
	defer release()

	within(t, 200*time.Millisecond, "a frame's reads", func() {
		for range 10 {
			p.update(time.Now())
			_ = nearEnd(p)
			_ = p.Position()
			_ = p.Duration()
			_ = p.Seeking()
			_ = p.MaxSpeed()
		}
	})
	if p.err != nil || p.ended {
		t.Fatalf("player err=%v ended=%v after reads while the source was held", p.err, p.ended)
	}
}

// The clock runs on between looks, never back, and stands still paused.
func TestClockedLiveRunsSmoothly(t *testing.T) {
	src := newSlowLive(5 * time.Minute)
	src.Play()
	l := newClockedLive(src)
	defer l.Close()

	var last time.Duration
	for i := range 40 {
		pos := l.Position()
		if pos < last {
			t.Fatalf("read %d: clock went back from %v to %v", i, last, pos)
		}
		last = pos
		time.Sleep(3 * time.Millisecond)
	}
	if last < 60*time.Millisecond {
		t.Fatalf("clock at %v after ~120ms of play: it does not run", last)
	}
	if real := src.Position(); last-real > clockAhead || real-last > 100*time.Millisecond {
		t.Fatalf("clock %v strays from the player's %v", last, real)
	}

	l.Pause()
	time.Sleep(50 * time.Millisecond) // a look finds where it stopped
	at := l.Position()
	if real := src.Position(); at != real {
		t.Fatalf("paused clock %v, the player stopped at %v", at, real)
	}
	time.Sleep(50 * time.Millisecond)
	if again := l.Position(); again != at {
		t.Fatalf("paused clock moved from %v to %v", at, again)
	}
}

// A seek shows its target at once, and an end the looks found before it
// does not end the video again.
func TestClockedLiveSeek(t *testing.T) {
	src := newSlowLive(5 * time.Minute)
	l := newClockedLive(src)
	defer l.Close()
	src.mu.Lock()
	src.frameErr = io.EOF
	src.mu.Unlock()
	l.look()
	if _, err := l.Frame(); err != io.EOF {
		t.Fatalf("Frame err = %v, want the end the look found", err)
	}
	release := src.hold() // still seeking, as it is asked below
	defer release()
	l.Seek(2 * time.Minute)
	if pos := l.Position(); pos != 2*time.Minute {
		t.Fatalf("Position after seek = %v, want 2m0s", pos)
	}
	if !l.Seeking() {
		t.Fatal("not seeking right after the seek")
	}
	if _, err := l.Frame(); err != nil {
		t.Fatalf("Frame after seek = %v, want the end forgotten", err)
	}
}

// Once it shows pixels, Frame goes to the source on the caller's thread:
// only it takes the pictures.
func TestClockedLiveUsePixels(t *testing.T) {
	src := newSlowLive(time.Minute)
	l := newClockedLive(src)
	defer l.Close()
	if err := l.UsePixels(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * clockLookEvery)
	before, _ := src.counts()
	time.Sleep(clockIdleEvery + 50*time.Millisecond)
	if after, _ := src.counts(); after != before {
		t.Fatalf("looks took %d frames after UsePixels", after-before)
	}
	l.Frame()
	if after, _ := src.counts(); after != before+1 {
		t.Fatal("Frame after UsePixels did not go to the source")
	}
}

// Closed, it stops looking, its goroutine gone; unshown, it looks seldom.
func TestClockedLiveStopsAndIdles(t *testing.T) {
	base := runtime.NumGoroutine()
	src := newSlowLive(time.Minute)
	l := newClockedLive(src)

	// Not read, paused: a look every clockIdleEvery, not every frame.
	_, g0 := src.counts()
	time.Sleep(600 * time.Millisecond)
	_, g1 := src.counts()
	if looks := (g1 - g0) / 5; looks > 4 {
		t.Fatalf("%d looks in 600ms unshown: should be idle", looks)
	}

	l.Close()
	time.Sleep(50 * time.Millisecond)
	_, g2 := src.counts()
	time.Sleep(clockIdleEvery + 50*time.Millisecond)
	if _, g3 := src.counts(); g3 != g2 {
		t.Fatal("still looking after Close")
	}
	if n := runtime.NumGoroutine(); n > base {
		t.Fatalf("%d goroutines after Close, %d before: the looker leaked", n, base)
	}
}

// Read seldom (the quiet picture's watch, the HUD clock), it looks as
// seldom, not at each display frame: AVPlayer is asked no more than
// before.
func TestClockedLiveLooksAsOftenAsRead(t *testing.T) {
	src := newSlowLive(5 * time.Minute)
	src.Play()
	l := newClockedLive(src)
	defer l.Close()
	l.Position()
	time.Sleep(100 * time.Millisecond)
	l.Position() // reads 100ms apart, then again within a second
	_, g0 := src.counts()
	time.Sleep(500 * time.Millisecond)
	l.Position()
	_, g1 := src.counts()
	// At 100ms a look, some 5 in 500ms; each frame (16ms) would be ~30.
	if looks := (g1 - g0) / 5; looks > 10 {
		t.Fatalf("%d looks in 500ms read every 100ms: looks at each frame", looks)
	}
}

// Played again, the clock runs at once, not after the paused looks' wait.
func TestClockedLivePlayLooksAtOnce(t *testing.T) {
	src := newSlowLive(5 * time.Minute)
	l := newClockedLive(src)
	defer l.Close()
	l.Pause()
	// Just into the paused looks' wait: one has come, and is over.
	_, was := src.counts()
	for deadline := time.Now().Add(5 * time.Second); ; {
		_, g := src.counts()
		time.Sleep(40 * time.Millisecond)
		if _, now := src.counts(); g > was && now == g {
			was = g
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no look while paused")
		}
	}
	l.Play()
	time.Sleep(clockIdleEvery / 3) // the wait has longer to go
	if _, g := src.counts(); g == was {
		t.Fatalf("no look %v after Play", clockIdleEvery/3)
	}
	at := l.Position()
	for deadline := time.Now().Add(5 * time.Second); l.Position() == at; time.Sleep(2 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("clock still at %v", at)
		}
	}
}

// busyLive is a source whose changes, too, wait while held, as a
// *media.Live's do for the lock a look at AVPlayer holds, noting them.
type busyLive struct {
	*slowLive
	did []string
}

func (l *busyLive) do(what string, f func()) {
	l.mu.Lock()
	ch := l.held
	l.mu.Unlock()
	<-ch
	if f != nil {
		f()
	}
	l.mu.Lock()
	l.did = append(l.did, what)
	l.mu.Unlock()
}

func (l *busyLive) Play()                 { l.do("play", l.slowLive.Play) }
func (l *busyLive) Pause()                { l.do("pause", l.slowLive.Pause) }
func (l *busyLive) Seek(at time.Duration) { l.do("seek "+at.String(), func() { l.slowLive.Seek(at) }) }
func (l *busyLive) SetSpeed(float64)      { l.do("speed", nil) }
func (l *busyLive) SetMuted(bool)         { l.do("muted", nil) }
func (l *busyLive) SetVolume(float64)     { l.do("volume", nil) }
func (l *busyLive) Close() error          { l.do("close", nil); return nil }

func (l *busyLive) done() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.did)
}

// What the viewer does to a player that makes its askers wait — playing,
// seeking, the volume, closing the window — returns at once, tells at once
// where it stands, and is done in the order asked once the player answers;
// of a drag, only where it got to.
func TestClockedLiveChangesDoNotWaitOnPlayer(t *testing.T) {
	src := &busyLive{slowLive: newSlowLive(5 * time.Minute)}
	l := newClockedLive(src)
	release := src.hold()
	time.Sleep(2 * clockIdleEvery) // a look is under way, waiting
	within(t, 200*time.Millisecond, "the player's controls", func() {
		l.Play()
		for i := range 10 {
			l.Seek(time.Duration(i+1) * time.Second)
		}
		l.SetSpeed(2)
		l.SetVolume(0.2)
		l.SetVolume(0.4)
		l.SetMuted(true)
		l.Pause()
	})
	if at := l.Position(); at != 10*time.Second {
		t.Errorf("stands at %v right after the seek, want 10s", at)
	}
	if did := src.done(); len(did) > 0 {
		t.Fatalf("done while the player was held: %v", did)
	}
	release()
	want := []string{"play", "seek 10s", "speed", "volume", "muted", "pause"}
	for end := time.Now().Add(3 * time.Second); len(src.done()) < len(want) && time.Now().Before(end); {
		time.Sleep(5 * time.Millisecond)
	}
	if did := src.done(); !slices.Equal(did, want) {
		t.Fatalf("did %v, want %v", did, want)
	}

	release = src.hold()
	time.Sleep(2 * clockIdleEvery)
	within(t, 200*time.Millisecond, "closing", func() {
		l.Play()
		l.Close()
		l.Play() // too late
	})
	release()
	want = append(want, "close")
	for end := time.Now().Add(3 * time.Second); len(src.done()) < len(want) && time.Now().Before(end); {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	if did := src.done(); !slices.Equal(did, want) {
		t.Fatalf("did %v, want %v", did, want)
	}
}
