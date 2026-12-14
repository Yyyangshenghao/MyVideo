package app

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"myvideo/internal/media"
	"myvideo/internal/vod"
)

// A 图文 post (vod.Detail.Album) plays as a slideshow, after MyDouyin's:
// each picture shows for albumDwell, then the next; after the last, a
// swiping window goes on to the next video and a window of its own shows
// the first again. Its music, if it has any, loops under it. A click on
// the picture or the space pauses, ← → and the arrows at its sides step
// through the pictures, and a bar of segments along its top tells where
// it is.

const (
	albumDwell    = 3500 * time.Millisecond
	albumSegments = 20 // up to this many pictures the bar has one segment each; more, one bar
	albumPicSide  = 2400
)

// albumLabel is a post's cover's word: 图文 and how many pictures.
func albumLabel(n int) string { return fmt.Sprintf("图文 %d", n) }

// albumMusic is a post's music playing: media.Music, a test's own.
type albumMusic interface {
	Play()
	Pause()
	SetMuted(bool)
	SetVolume(float64)
	Close()
}

// openMusic opens a post's music, paused; a test's own.
var openMusic = func(ctx context.Context, url string, opts media.StreamOptions, start, end time.Duration) (albumMusic, error) {
	m, err := media.OpenMusic(ctx, url, opts, start, end)
	if err != nil {
		return nil, err
	}
	return m, nil
}

// albumShow is a 图文 post showing in a videoWindow.
type albumShow struct {
	al     *vod.Album
	idx    int
	paused bool
	since  time.Time     // when the picture showing last ran on from, while it runs
	before time.Duration // how long it showed before
	music  albumMusic    // nil until it opens, and for a silent post
	cancel context.CancelFunc
	clock  func() time.Time // time.Now; a test's own

	// The music opened off the window's thread waits in opened till the
	// window takes it; closed, the show lets go of it there, as the
	// window's update may never run (its window closed meanwhile).
	mu     sync.Mutex
	closed bool
	opened albumMusic
}

// hold keeps m, opened, for the window to take; closed, it does not.
func (s *albumShow) hold(m albumMusic) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.opened = m
	return true
}

// take is the music opened, now the window's.
func (s *albumShow) take() albumMusic {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.opened
	s.opened = nil
	return m
}

func (s *albumShow) now() time.Time {
	if s.clock != nil {
		return s.clock()
	}
	return time.Now()
}

// shown is how long the picture showing has shown.
func (s *albumShow) shown(now time.Time) time.Duration {
	if s.paused || s.since.IsZero() {
		return s.before
	}
	return s.before + now.Sub(s.since)
}

func (s *albumShow) pause(now time.Time) {
	if s.paused {
		return
	}
	s.before, s.paused, s.since = s.shown(now), true, time.Time{}
	if s.music != nil {
		s.music.Pause()
	}
}

func (s *albumShow) play(now time.Time) {
	if !s.paused {
		return
	}
	s.paused, s.since = false, now
	if s.music != nil {
		s.music.Play()
	}
}

// show shows picture i from its start.
func (s *albumShow) show(i int, now time.Time) {
	s.idx, s.before, s.since = i, 0, time.Time{}
	if !s.paused {
		s.since = now
	}
}

func (s *albumShow) close() {
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Lock()
	s.closed = true
	opened := s.opened
	s.opened = nil
	s.mu.Unlock()
	if opened != nil {
		opened.Close()
	}
	if s.music != nil {
		s.music.Close()
		s.music = nil
	}
}

// startAlbum shows al in place of a stream, its music opening meanwhile.
func (vw *videoWindow) startAlbum(al *vod.Album) {
	s := &albumShow{al: al, clock: albumClock}
	s.since = s.now()
	if sw := vw.embed; sw != nil && sw.own == nil && sw.shown != vw.app.frame {
		s.paused, s.since = true, time.Time{} // as play does: on the page's return
		sw.resume = true
	}
	vw.album, vw.status, vw.err = s, "", nil
	vw.nextAt, vw.nextCanceled = time.Time{}, false
	if al.Music == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	gain := al.MusicGain
	if gain <= 0 {
		gain = 1
	}
	go func() {
		m, err := openMusic(ctx, al.Music, al.MusicOptions, al.MusicStart, al.MusicEnd)
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("%s music: %v", vw.key, err)
			}
			return // the pictures show silent
		}
		if !s.hold(m) {
			m.Close() // closed meanwhile
			return
		}
		vw.win.Update(func() {
			m := s.take()
			if m == nil {
				return // closed meanwhile: close let go of it
			}
			if vw.album != s {
				m.Close()
				return
			}
			s.music = quieter{m, gain}
			s.music.SetMuted(vw.muted)
			s.music.SetVolume(vw.volume)
			if !s.paused {
				s.music.Play()
			}
		})
	}()
}

// albumClock is the slideshows' clock: time.Now, a test's own.
var albumClock func() time.Time

// quieter is music the platform turned down: the player's volume times gain.
type quieter struct {
	albumMusic
	gain float64
}

func (m quieter) SetVolume(v float64) { m.albumMusic.SetVolume(v * m.gain) }

// stepAlbum shows the picture d on, within the post.
func (vw *videoWindow) stepAlbum(d int) {
	s := vw.album
	vw.hud.poke(time.Now())
	if i := s.idx + d; i >= 0 && i < len(s.al.Pictures) {
		s.show(i, s.now())
		vw.bar.say(iconPicNext, fmt.Sprintf("%d / %d", i+1, len(s.al.Pictures)))
	}
}

// albumView is the picture showing, over a blur of itself, with the
// arrows at its sides and the bar of segments along its top. It goes on
// to the next picture once this one has shown long enough.
func (vw *videoWindow) albumView(c *ui.Context) {
	s := vw.album
	n := len(s.al.Pictures)
	if n == 0 {
		return
	}
	now := s.now()
	if !s.paused {
		if s.shown(now) >= albumDwell {
			switch {
			case s.idx+1 < n:
				s.show(s.idx+1, now)
			case vw.swipe != nil && vw.step(1):
				return
			default:
				s.show(0, now)
			}
		}
		c.After(50 * time.Millisecond) // the segment fills, and the dwell ends
		if vw.swipe != nil {
			vw.preloadNext() // the video after it opens meanwhile
		}
	}
	pic := s.al.Pictures[s.idx].Large()
	area := ui.Box(c.Key("album")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Clip().Background(ui.RGB(0, 0, 0)).
		Label(fmt.Sprintf("图文 %d / %d", s.idx+1, n)).OnClick(vw.togglePlay)
	if area.DoubleClicked() {
		vw.toggleFull()
	}
	area.Children(func() {
		if pic == "" {
			return
		}
		netPic(c, pic, netimage.Options{MaxSide: 480}).Absolute().Top(-60).Left(-60).Right(-60).Bottom(-60).
			Blur(48).Opacity(0.5).IgnoreInput(true)
		netPic(c, pic, netimage.Options{MaxSide: albumPicSide, Fit: ui.Contain}).Absolute().Top(0).Left(0).Right(0).Bottom(0).IgnoreInput(true)
	})
	if n > 1 {
		vw.albumProgress(c, now)
		if s.idx > 0 && viewerNav(c, "album-prev", iconPicPrev, "上一张（←）").Absolute().Left(16).Top(0).Bottom(0).MarginY(ui.Auto).Clicked() {
			vw.stepAlbum(-1)
		}
		if s.idx+1 < n && viewerNav(c, "album-next", iconPicNext, "下一张（→）").Absolute().Right(albumNextRight(vw)).Top(0).Bottom(0).MarginY(ui.Auto).Clicked() {
			vw.stepAlbum(1)
		}
	}
	if s.paused {
		ui.Box(c.Key("album-paused")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().IgnoreInput(true).Children(func() {
			ui.Icon(c, iconPlay).Size(56, 56).TextColor(ui.RGBA(255, 255, 255, 0.8))
		})
	}
}

// albumNextRight is how far from the right the next arrow sits: clear of
// the action rail of a swiped post.
func albumNextRight(vw *videoWindow) float32 {
	if vw.swipe != nil {
		return captionRight
	}
	return 16
}

// albumProgress is the bar of segments along the picture's top: those
// shown full, the one showing as far as it has, those to come faint.
func (vw *videoWindow) albumProgress(c *ui.Context, now time.Time) {
	s := vw.album
	n := len(s.al.Pictures)
	part := min(float32(s.shown(now))/float32(albumDwell), 1)
	ui.Row(c.Key("album-bar")).Absolute().Top(8).Left(16).Right(16).Height(2).Gap(4).IgnoreInput(true).Children(func() {
		seg := func(key string, fill float32) {
			ui.Box(c.Key(key)).Grow(1).Height(2).Radius(1).Background(ui.RGBA(255, 255, 255, 0.28)).Children(func() {
				if fill > 0 {
					ui.Box(c).Absolute().Top(0).Bottom(0).Left(0).WidthPercent(fill * 100).Radius(1).Background(colOnMedia)
				}
			})
		}
		if n > albumSegments {
			seg("all", (float32(s.idx)+part)/float32(n))
			return
		}
		for i := range n {
			fill := float32(0)
			switch {
			case i < s.idx:
				fill = 1
			case i == s.idx:
				fill = part
			}
			seg(fmt.Sprint("s", i), fill)
		}
	})
}

// albumControls are the control bar of a post: play, stepping through
// the list, which picture of how many, the music's volume, then as ever.
func (vw *videoWindow) albumControls(c *ui.Context) {
	s := vw.album
	b := &vw.bar
	vw.typing = false
	barRow(c, b, func() {
		if barPlay(c, !s.paused).Clicked() {
			vw.togglePlay()
		}
		vw.swipeButtons(c)
		ui.Text(c, fmt.Sprintf("图文 %d / %d", s.idx+1, len(s.al.Pictures))).FontSize(12).FontFeatures("tnum").
			TextColor(colOnMedia).Shrink(0).SingleLine().Margin(0, 4)
		ui.Spacer(c)
		barVolume(c, b, &vw.muted, &vw.volume, vw.setSound)
		vw.barTail(c)
	})
}
