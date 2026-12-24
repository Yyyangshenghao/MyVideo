package app

import (
	"context"
	"errors"
	"image"
	"io"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/media"
)

// liveSource is what a streamPlayer plays: a *media.Live, or in tests a
// stand-in, so that the player windows can be built whole without media.
type liveSource interface {
	Sync()
	Position() time.Duration
	Duration() time.Duration
	UntilEnd() time.Duration
	Seeking() bool
	Seek(at time.Duration)
	SetSpeed(speed float64)
	MaxSpeed() float64
	SetMuted(muted bool)
	SetVolume(volume float64)
	Play()
	Pause()
	Player() *ui.VideoPlayer
	Frame() (ui.VideoFrame, error)
	NewLayer() (*media.Layer, error)
	UsePixels() error
	Snapshot() (*image.RGBA, error)
	Close() error
}

var _ liveSource = (*media.Live)(nil)

// streamPlayer shows a media.Live in the view. Adapted from MyDouyin's
// internal/app/stream.go (Apache-2.0): on macOS the decoder hands pixels
// to a Bitmap each frame; on Windows media.Live holds a ui.VideoPlayer
// that Media Foundation draws on the GPU.
type streamPlayer struct {
	live   liveSource
	engine *ui.VideoPlayer
	bitmap *ui.Bitmap   // nil until the first picture, and while a layer shows it
	native bool         // opened without pixels, for a layer (native.go) to show
	layer  *media.Layer // made as it first shows
	width  int          // the picture's size, of a native one
	height int
	// shownNative is whether its layer has shown a picture, logged once.
	shownNative bool
	// placedAt is when its layer last came into a window's sight
	// (nativeSurface.picture); zero while it is out of it.
	placedAt time.Time
	vod      bool // seekable, and ends
	ended    bool
	paused   bool
	closed   bool
	err      error
	// waitFrom is since when the playing stream has shown no new picture.
	waitFrom, lastUpdate time.Time
	lastPos              time.Duration
	hasPos               bool
}

// stallAfter is how long a playing live stream may show no new picture
// before the window tries its next line; a video on demand, which may be
// buffering, waits vodStallAfter (MyDouyin's noPictureFor).
const (
	stallAfter    = 10 * time.Second
	vodStallAfter = 20 * time.Second
)

var errStalled = errors.New("画面长时间没有更新")

// openStream opens a live stream and waits for its first picture; native
// opens it for a layer to show (native.go).
func openStream(ctx context.Context, rawURL string, headers map[string]string, native bool) (*streamPlayer, error) {
	return openMedia(ctx, rawURL, media.StreamOptions{Headers: headers}, false, native)
}

// openLive opens a live room's stream for a layer as openStream does,
// recording it into shift, if not nil (直播回看).
// A line that fails is not recorded on, its stream let go of.
func openLive(ctx context.Context, rawURL string, headers map[string]string, shift *media.Timeshift) (*streamPlayer, error) {
	p, err := liveOpener(ctx, rawURL, media.StreamOptions{Headers: headers, Timeshift: shift})
	if err != nil && shift != nil {
		shift.Detach()
	}
	return p, err
}

// liveOpener opens a live room's stream for openLive; tests stand in for it.
var liveOpener = func(ctx context.Context, rawURL string, opts media.StreamOptions) (*streamPlayer, error) {
	return openMedia(ctx, rawURL, opts, false, true)
}

// openMedia opens rawURL, a video on demand when vod, and waits for its
// first picture; native opens it without pixels, for a layer to show,
// where nativeVideo.
func openMedia(ctx context.Context, rawURL string, opts media.StreamOptions, vod, native bool) (*streamPlayer, error) {
	native = native && nativeVideo
	return openPlayer(ctx, vod, native, func() (*media.Live, error) {
		switch {
		case native:
			return media.OpenNativeWithOptions(ctx, rawURL, opts, vod)
		case vod:
			return media.OpenVideoWithOptions(ctx, rawURL, opts)
		}
		return media.OpenLiveWithOptions(ctx, rawURL, opts)
	})
}

// preroll plays a video opened ahead, silent, until its picture moves, so
// that it is paused with its sound's pipeline built: on macOS AVPlayer
// rebuilds it once the loudness tap goes on, half a second without a
// picture moving, and would again after a seek back to 0. Engines that
// open paused (Windows, Linux) have nothing to roll.
func (p *streamPlayer) preroll(ctx context.Context) {
	if p.engine != nil {
		return
	}
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end) && ctx.Err() == nil; time.Sleep(10 * time.Millisecond) {
		p.live.Sync() // puts the tap on once the item is ready
		if p.live.Position() > 0 {
			return
		}
	}
}

func openPlayer(ctx context.Context, vod, native bool, open func() (*media.Live, error)) (p *streamPlayer, err error) {
	defer func() {
		if err == nil && p != nil {
			devAdd(devPlayers, 1)
		}
	}()
	live, err := open()
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { live.Close() })
	defer stop()
	if vp := live.Player(); vp != nil {
		return &streamPlayer{live: live, engine: vp, vod: vod, waitFrom: time.Now()}, nil
	}
	if native { // the layer draws the first picture itself: wait until the item can play
		w, h, err := live.WaitReady()
		if err != nil {
			live.Close()
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, err
		}
		return newNativePlayer(live, vod, w, h), nil
	}
	f, err := live.Next()
	if err != nil {
		live.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	return &streamPlayer{live: live, bitmap: ui.NewBitmap(f.Image), vod: vod, waitFrom: time.Now()}, nil
}

// pictureShown is whether p shows a picture of its own yet: its layer
// ready to display one and in sight long enough to have, or its first
// frame in pixels. An engine of the system's (Windows, Linux) has one only
// once it was built into a window, which takes its pictures.
func (p *streamPlayer) pictureShown() bool {
	switch {
	case p.engine != nil:
		return engineReady(p.engine)
	case p.native:
		return p.layer != nil && layerReady(p.layer) && layerSettled(p.placedAt, time.Now())
	}
	return p.bitmap != nil
}

// engineReady is whether an engine's video has a picture (a var for tests,
// which can make none without).
var engineReady = (*ui.VideoPlayer).Ready

// layerReady is whether l has a picture to display (a var for tests: a
// layer is only made in a window).
var layerReady = func(l *media.Layer) bool { return l.Ready() }

// layerSettle is how long a layer is in sight before its picture is taken
// to show. A video opened ahead is ready for display before its layer is
// ever placed in the window; placed as the swipe hands it over, the layer
// showed its black background a frame or more before the picture, and the
// cover over it went as it came: the swipe flashed black.
const layerSettle = 120 * time.Millisecond

// layerSettled is whether a layer placed in sight at placedAt (zero: not
// in sight) has been there layerSettle by now.
func layerSettled(placedAt, now time.Time) bool {
	return !placedAt.IsZero() && now.Sub(placedAt) >= layerSettle
}

// newNativePlayer is a player of live, opened for a layer to show its
// w×h picture, read off the main thread (clockedLive).
func newNativePlayer(live liveSource, vod bool, w, h int) *streamPlayer {
	return &streamPlayer{live: newClockedLive(live), native: true, vod: vod, width: w, height: h, waitFrom: time.Now()}
}

func (p *streamPlayer) Position() time.Duration { return p.live.Position() }
func (p *streamPlayer) Duration() time.Duration { return p.live.Duration() }
func (p *streamPlayer) Seeking() bool           { return p.live.Seeking() }
func (p *streamPlayer) SetSpeed(s float64)      { p.live.SetSpeed(s) }
func (p *streamPlayer) MaxSpeed() float64       { return p.live.MaxSpeed() }
func (p *streamPlayer) Ended() bool             { return p.ended }
func (p *streamPlayer) Paused() bool            { return p.paused }

// Seek moves a video on demand to at, and plays on from it if it ended.
func (p *streamPlayer) Seek(at time.Duration) {
	if !p.vod {
		return
	}
	p.ended = false
	p.waitFrom = time.Now()
	p.live.Seek(at)
}

func (p *streamPlayer) Err() error {
	if p.err != nil {
		return p.err
	}
	if p.engine != nil {
		return p.engine.Err()
	}
	return nil
}

func (p *streamPlayer) Close() {
	if p.closed {
		return
	}
	p.closed = true
	devAdd(devPlayers, -1)
	p.bitmap = nil
	if p.layer != nil {
		p.layer.Close()
		p.layer = nil
		devAdd(devLayers, -1)
	}
	p.live.Close()
}

func (p *streamPlayer) SetMuted(m bool)     { p.live.SetMuted(m) }
func (p *streamPlayer) SetVolume(v float64) { p.live.SetVolume(v) }
func (p *streamPlayer) Play() {
	p.paused = false
	p.waitFrom, p.lastUpdate = time.Now(), time.Time{}
	p.live.Play()
}
func (p *streamPlayer) Pause() { p.paused = true; p.live.Pause() }
func (p *streamPlayer) Size() (w, h int) {
	if p.engine != nil {
		return p.engine.Size()
	}
	if p.bitmap != nil {
		return p.bitmap.Size()
	}
	return p.width, p.height
}

// update takes the decoder's newest picture and notes a stall.
func (p *streamPlayer) update(now time.Time) {
	if p.closed || p.err != nil || p.ended {
		return
	}
	hasPicture := p.engine == nil
	if p.engine != nil {
		w, h := p.engine.Size()
		hasPicture = w > 0 && h > 0
	}
	switch gap := now.Sub(p.lastUpdate); {
	case p.paused || p.live.Seeking() || gap > time.Second && hasPicture:
		p.waitFrom = now // not shown, paused or seeking: nothing was due
	case gap > time.Second && !p.lastUpdate.IsZero():
		// Not shown before its first picture: the time out of sight does
		// not count, what it waited in sight before does.
		if p.waitFrom = p.waitFrom.Add(gap); p.waitFrom.After(now) {
			p.waitFrom = now
		}
	}
	p.lastUpdate = now
	if p.engine != nil {
		p.live.Sync()
		if vp := p.live.Player(); vp != nil && vp != p.engine {
			p.engine, p.hasPos = vp, false
			p.waitFrom = now
		}
		pos := p.engine.Position()
		w, h := p.engine.Size()
		hasPicture = w > 0 && h > 0
		// A video on demand plays once its picture moves: its position may
		// run on with the sound alone. A live stream may have no picture
		// (a radio room): its position running on is enough.
		if hasPicture || !p.vod {
			if !p.hasPos || pos != p.lastPos {
				p.waitFrom = now
			}
			p.lastPos, p.hasPos = pos, true
		} else {
			p.hasPos = false
		}
		if p.vod && !p.engine.Playing() && p.engine.Ready() && !p.paused && p.Duration() > 0 && p.Duration()-pos < time.Second {
			p.ended = true
		}
	} else {
		f, err := p.live.Frame() // with a layer, it services the clock and the seeks
		if err == io.EOF && p.vod {
			p.ended = true
			return
		}
		if err != nil {
			p.err = err
			return
		}
		switch {
		case f.Image != nil:
			if p.bitmap == nil {
				p.bitmap = ui.NewBitmap(f.Image)
			} else {
				p.bitmap.Update(f.Image)
			}
			p.waitFrom = now
		case p.native:
			// No pixels: the picture moves as the position does, and
			// nothing is due before the layer shows.
			pos := p.live.Position()
			if p.layer == nil || p.layer.Hidden() || !p.layer.Ready() && !p.hasPos || p.hasPos && pos != p.lastPos {
				p.waitFrom = now
			}
			p.lastPos, p.hasPos = pos, true
		}
	}
	limit := stallAfter
	if p.vod {
		limit = vodStallAfter
	}
	if !p.paused && now.Sub(p.waitFrom) > limit {
		p.err = errStalled
	}
}

// view shows the picture, fitted into what it is given.
func (p *streamPlayer) view(c *ui.Context) ui.Element {
	p.update(c.Now())
	if p.engine != nil {
		if !p.paused {
			c.After(500 * time.Millisecond) // Media Foundation can stop waking the window on a stall.
		}
		return ui.Video(c, p.engine).Fill().Fit(ui.Contain)
	}
	if !p.paused {
		c.AnimationFrame()
	}
	if p.bitmap == nil {
		return ui.Box(c).Fill()
	}
	return ui.Image(c, p.bitmap).Fill().Fit(ui.Contain)
}
