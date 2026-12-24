package app

import (
	"image"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/media"
)

// clockedLive keeps the main thread off AVPlayer's getters. A *media.Live
// answers Position, Duration, UntilEnd, Seeking and Frame by asking AVPlayer
// under its own lock, and AVPlayer makes the asker wait while it loads,
// buffers or seeks: built each frame (the picture, the clock, danmaku at the
// display's rate), they held the main thread for up to a second (the dev
// monitor's stall reports). Here a goroutine of its own asks, and the main
// thread reads what it found; the position runs on between looks by the
// time gone at the speed set, for the danmaku to fly smoothly.
//
// Only a player whose layer shows its picture is wrapped: Frame then only
// services the clock and seeks. Once it falls back to pixels (UsePixels),
// Frame hands out pictures, and goes straight to the source on the caller's
// thread again.
//
// What changes the player (Play, Seek, SetVolume, …, and Close) waits on the
// same lock, for as long as a look or AVPlayer holds it: it is queued for
// the goroutine, which does it before its next look, in the order asked,
// while what the main thread reads tells at once what was asked for.
type clockedLive struct {
	liveSource

	// sampling is held for each look, so that UsePixels and Close wait for
	// the one under way.
	sampling sync.Mutex
	stop     chan struct{}
	stopOnce sync.Once
	// kick has the next look come now (a seek, play), not when due.
	kick chan struct{}

	mu sync.Mutex // guards what follows; never held while asking the source
	s  liveSample
	// todo are the changes asked for and not yet done, in order.
	todo []liveChange
	// closed is that Close was asked for: nothing is queued after it.
	closed bool
	// gen counts the changes that make a look under way out of date (a
	// seek, play, pause): its answer is dropped.
	gen int
	// pixels is that Frame goes to the source (UsePixels).
	pixels bool
	paused bool
	speed  float64
	// shown is the last position handed out, which it does not go back
	// behind but for a seek or a jump.
	shown time.Duration
	// wanted is when the main thread last read, readGap how long it was
	// since the read before (reads of the same frame count as one): looks
	// come as often as it reads, between clockLookEvery and clockIdleEvery.
	wanted  time.Time
	readGap time.Duration
	looks   int
}

// liveChange is something to do to the source. One of a kind asked for
// while the last asked for is of the same kind takes its place: of a drag
// along the seek bar or the volume, only where it got to matters.
type liveChange struct {
	kind string
	do   func(liveSource)
}

// liveSample is one look at the source.
type liveSample struct {
	at                 time.Time
	pos, dur, untilEnd time.Duration
	seeking, moving    bool
	maxSpeed           float64
	frameErr           error
	valid, hasMaxSpeed bool
}

// How often the source is looked at: while the player shows and plays, and
// while it is paused or out of sight (still often enough for its end, a
// failure, or a stall to be noticed well within stallAfter).
const (
	clockLookEvery = 16 * time.Millisecond
	clockIdleEvery = 250 * time.Millisecond
	// clockWantedFor is how long after a read the player counts as shown.
	clockWantedFor = time.Second
	// clockSameFrame is how close reads are to be of the same frame.
	clockSameFrame = 4 * time.Millisecond
	// clockAhead bounds how far the position runs on past the last look,
	// should the looks fall behind (AVPlayer making the looker wait).
	clockAhead = 250 * time.Millisecond
	// clockMaxSpeedEvery is every how many looks MaxSpeed is asked again:
	// it changes only as the item gets ready.
	clockMaxSpeedEvery = 30
)

// newClockedLive wraps src, looking at it once now (on the caller's
// goroutine, the opener's, not the main thread) and then on a goroutine of
// its own until Close.
func newClockedLive(src liveSource) *clockedLive {
	l := &clockedLive{liveSource: src, stop: make(chan struct{}), kick: make(chan struct{}, 1), speed: 1}
	l.look()
	go l.run()
	return l
}

func (l *clockedLive) run() {
	t := time.NewTimer(clockLookEvery)
	defer t.Stop()
	for {
		select {
		case <-l.stop:
			l.catchUp() // Close, all that is left
			return
		case <-t.C:
		case <-l.kick:
		}
		l.look()
		l.mu.Lock()
		every := clockIdleEvery
		switch {
		case l.s.seeking:
			every = clockLookEvery
		case !l.paused && time.Since(l.wanted) < clockWantedFor:
			// As often as the window reads: each frame while danmaku fly,
			// seldom while only the clock or the watch reads.
			every = min(max(l.readGap, clockLookEvery), clockIdleEvery)
		}
		l.mu.Unlock()
		t.Reset(every)
	}
}

// queueLocked has the goroutine do c soon; the caller holds mu.
func (l *clockedLive) queueLocked(kind string, do func(liveSource)) {
	if l.closed {
		return
	}
	if n := len(l.todo); n > 0 && l.todo[n-1].kind == kind {
		l.todo[n-1].do = do
	} else {
		l.todo = append(l.todo, liveChange{kind, do})
	}
	l.kickLook()
}

func (l *clockedLive) queue(kind string, do func(liveSource)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.queueLocked(kind, do)
}

// catchUp does what is queued; the caller holds sampling, or is the last to
// use the source.
func (l *clockedLive) catchUp() {
	for {
		l.mu.Lock()
		if len(l.todo) == 0 {
			l.mu.Unlock()
			return
		}
		c := l.todo[0]
		l.todo = l.todo[1:]
		l.mu.Unlock()
		c.do(l.liveSource)
	}
}

// look does what is queued, then asks the source what the main thread
// reads.
func (l *clockedLive) look() {
	l.sampling.Lock()
	defer l.sampling.Unlock()
	select {
	case <-l.stop:
		return
	default:
	}
	l.catchUp()
	l.mu.Lock()
	if len(l.todo) > 0 { // asked for since: done before the next look
		l.mu.Unlock()
		l.kickLook()
		return
	}
	gen, pixels, prev := l.gen, l.pixels, l.s
	l.looks++
	askMax := !prev.hasMaxSpeed || l.looks%clockMaxSpeedEvery == 0
	l.mu.Unlock()

	var s liveSample
	if !pixels {
		// With a layer it hands out no picture: it services the clock and
		// the seeks, notices the end and a failure.
		_, s.frameErr = l.liveSource.Frame()
	}
	s.pos = l.liveSource.Position()
	s.dur = l.liveSource.Duration()
	s.untilEnd = l.liveSource.UntilEnd()
	s.seeking = l.liveSource.Seeking()
	if askMax {
		s.maxSpeed, s.hasMaxSpeed = l.liveSource.MaxSpeed(), true
	} else {
		s.maxSpeed, s.hasMaxSpeed = prev.maxSpeed, prev.hasMaxSpeed
	}
	s.at, s.valid = time.Now(), true

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.gen != gen {
		return // seeked, played or paused meanwhile: the next look tells
	}
	s.moving = prev.valid && !s.seeking && !l.paused && s.pos > prev.pos
	l.s = s
}

// sample is the last look, noting the main thread wants the player.
func (l *clockedLive) sample() liveSample {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.wantLocked(time.Now())
	return l.s
}

// wantLocked notes a read at now.
func (l *clockedLive) wantLocked(now time.Time) {
	if gap := now.Sub(l.wanted); gap >= clockSameFrame {
		l.readGap, l.wanted = gap, now
	}
}

// kickLook has the looker look now.
func (l *clockedLive) kickLook() {
	select {
	case l.kick <- struct{}{}:
	default:
	}
}

// ahead is how far the clock ran on since look s, while it plays.
func (l *clockedLive) aheadLocked(s liveSample, now time.Time) time.Duration {
	if !s.moving || l.paused {
		return 0
	}
	return time.Duration(float64(min(now.Sub(s.at), clockAhead)) * l.speed)
}

func (l *clockedLive) Position() time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	l.wantLocked(now)
	return l.positionLocked(now)
}

// positionLocked is where the clock stands at now, noted as shown.
func (l *clockedLive) positionLocked(now time.Time) time.Duration {
	s := l.s
	pos := s.pos + l.aheadLocked(s, now)
	if s.dur > 0 && pos > s.dur {
		pos = s.dur
	}
	// A look a little behind what was shown (a speed AVPlayer capped, a
	// look made late) holds the clock rather than running it back: the
	// danmaku would judder. A seek or a jump moves it; paused, it stands
	// where the player stopped.
	if !l.paused && pos < l.shown && l.shown-pos <= time.Duration(float64(clockAhead)*l.speed) {
		pos = l.shown
	}
	l.shown = pos
	return pos
}

func (l *clockedLive) Duration() time.Duration { return l.sample().dur }
func (l *clockedLive) Seeking() bool           { return l.sample().seeking }

func (l *clockedLive) UntilEnd() time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	l.wantLocked(now)
	s := l.s
	if !s.valid {
		return time.Hour
	}
	if !s.moving || l.paused || s.untilEnd >= time.Hour {
		return s.untilEnd
	}
	return max(0, s.untilEnd-min(now.Sub(s.at), clockAhead))
}

func (l *clockedLive) MaxSpeed() float64 {
	if s := l.sample(); s.hasMaxSpeed {
		return s.maxSpeed
	}
	return l.liveSource.MaxSpeed()
}

// Frame is the last look's: no picture, and the source's error, if any.
// After UsePixels it is the source's.
func (l *clockedLive) Frame() (ui.VideoFrame, error) {
	l.mu.Lock()
	pixels := l.pixels
	l.wantLocked(time.Now())
	err := l.s.frameErr
	l.mu.Unlock()
	if pixels {
		return l.liveSource.Frame()
	}
	return ui.VideoFrame{}, err
}

// changed drops the look under way and what the looks said that s
// overrides; the caller holds mu.
func (l *clockedLive) changedLocked() {
	l.gen++
	l.s.frameErr = nil
	l.s.moving = false
}

func (l *clockedLive) Seek(at time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	to := at
	l.queueLocked("seek", func(src liveSource) { src.Seek(to) })
	l.changedLocked()
	// AVPlayer's clock stands at the target while it seeks.
	if l.s.dur > 0 {
		at = min(at, l.s.dur)
	}
	l.s.pos, l.s.seeking, l.s.at = at, true, time.Now()
	if l.s.dur > 0 {
		l.s.untilEnd = time.Duration(float64(l.s.dur-at) / l.speed)
	}
	l.shown = at
	l.kickLook()
}

func (l *clockedLive) Play() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.queueLocked("play", liveSource.Play)
	l.changedLocked()
	l.paused = false
	l.kickLook()
}

func (l *clockedLive) Pause() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.queueLocked("pause", liveSource.Pause)
	// Stops where the clock stands; the next look tells where it is.
	now := time.Now()
	l.s.pos, l.s.at = l.positionLocked(now), now
	l.changedLocked()
	l.paused = true
}

func (l *clockedLive) SetSpeed(speed float64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.queueLocked("speed", func(src liveSource) { src.SetSpeed(speed) })
	if speed > 0 {
		// The clock runs on from where it stands, at the new speed.
		now := time.Now()
		l.s.pos, l.s.at = l.positionLocked(now), now
		l.speed = speed
	}
}

func (l *clockedLive) SetMuted(muted bool) {
	l.queue("muted", func(src liveSource) { src.SetMuted(muted) })
}

func (l *clockedLive) SetVolume(volume float64) {
	l.queue("volume", func(src liveSource) { src.SetVolume(volume) })
}

// UsePixels has Frame go to the source again, once the look under way is
// done: from now on it hands out pictures, which only the caller may take.
func (l *clockedLive) UsePixels() error {
	l.sampling.Lock()
	l.mu.Lock()
	l.pixels = true
	l.s.frameErr = nil
	l.mu.Unlock()
	l.sampling.Unlock()
	return l.liveSource.UsePixels()
}

func (l *clockedLive) Snapshot() (*image.RGBA, error) { return l.liveSource.Snapshot() }

func (l *clockedLive) NewLayer() (*media.Layer, error) { return l.liveSource.NewLayer() }

// Close stops the looks, and has the source closed once the look under way
// and what was asked of it before are done.
func (l *clockedLive) Close() error {
	l.stopOnce.Do(func() {
		l.mu.Lock()
		l.todo = nil // it goes silent and away: no use doing them first
		l.queueLocked("close", func(src liveSource) { src.Close() })
		l.closed = true
		l.mu.Unlock()
		close(l.stop)
	})
	return nil
}
