package app

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/media"
	netimage "myvideo/internal/pics"
	"myvideo/internal/vod"
)

// A 图文 post (vod.Detail.Album) plays as a slideshow, after MyDouyin's:
// each picture shows for albumDwell, then the next fades in over it;
// after the last, a swiping window goes on to the next video and a window
// of its own shows the first again. Its music, if it has any, loops under
// it. A click on the picture or the space pauses, ← → and the arrows at
// its sides, a drag across the picture or a touchpad's swipe sideways
// step through the pictures, and the bar of segments over the
// controls tells where it is and takes a press or a drag to a picture,
// its thumbnail showing above the pointer. The next picture loads while
// this one shows, and one still loading leaves the one before in place.
// 查看原图 opens them all in the picture viewer.

const (
	albumSlideFor = 240 * time.Millisecond // a dragged picture sliding to its place
	albumWheelMin = 40                     // DIPs a touchpad swipes sideways to step
	albumDwell    = 3500 * time.Millisecond
	albumFade     = 280 * time.Millisecond // a picture fading in over the one before
	albumSegments = 20                     // up to this many pictures the bar has one segment each; more, one bar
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

	// drawn is the picture last shown whole: a picture that comes shows
	// over it, fading in from fadeAt, and while it loads that one stays.
	drawn  int
	fadeAt time.Time
	navHot bool // the pointer on an arrow, last frame: the overlays stay

	// After a drag across the picture (stageInput), the picture it pulled
	// in slides to its place, or the one showing slides back.
	slide albumSlide
	// A touchpad's swipe sideways steps a picture once a gesture.
	wheelAt       time.Time
	wheelSum      float32
	wheelStepped  bool
	wheelMomentum bool // the last scroll was a touchpad's momentum

	// The music opened off the window's thread waits in opened till the
	// window takes it; closed, the show lets go of it there, as the
	// window's update may never run (its window closed meanwhile).
	mu     sync.Mutex
	closed bool
	opened albumMusic
}

// albumSlide is the picture showing sliding to its place from from (its
// offset at the release), other beside it, on its side (1 right, -1
// left), going with it; at is when it started, zero till its first frame.
type albumSlide struct {
	active bool
	from   float32
	other  int
	side   float32
	at     time.Time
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
	s.idx, s.before, s.since, s.fadeAt = i, 0, time.Time{}, time.Time{}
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
	s := &albumShow{al: al, clock: albumClock, drawn: -1}
	s.since = s.now()
	if sw := vw.embed; sw != nil && sw.own == nil && sw.shown != vw.app.frame {
		s.paused, s.since = true, time.Time{} // as play does: on the page's return
		sw.resume = true
	}
	vw.album, vw.status, vw.err = s, "", nil
	vw.nextAt, vw.nextCanceled = time.Time{}, false
	early := vw.swipe.takeAlbum(vw.video.ID)
	if al.Music == "" {
		if early != nil {
			early.close()
		}
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	gain := al.MusicGain
	if gain <= 0 {
		gain = 1
	}
	go func() {
		var m albumMusic
		if early != nil {
			m = early.wait(ctx)
		}
		var err error
		if m == nil {
			m, err = openMusic(ctx, al.Music, al.MusicOptions, al.MusicStart, al.MusicEnd)
		}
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
		vw.update(func() {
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

// showPicture shows picture i from its start, as a press chose it.
func (vw *videoWindow) showPicture(i int) {
	s := vw.album
	if i < 0 || i >= len(s.al.Pictures) || i == s.idx {
		return
	}
	vw.hud.poke(time.Now())
	s.show(i, s.now())
}

// stepAlbum shows the picture d on, within the post. It flashes nothing
// over the picture: the count in the control bar says where it is.
func (vw *videoWindow) stepAlbum(d int) {
	s := vw.album
	vw.hud.poke(time.Now())
	if i := s.idx + d; i >= 0 && i < len(s.al.Pictures) {
		s.show(i, s.now())
	}
}

// albumView is the picture showing, over a blur of itself, with the
// arrows at its sides. It goes on to the next picture once this one has
// shown long enough.
func (vw *videoWindow) albumView(c *ui.Context) {
	s := vw.album
	n := len(s.al.Pictures)
	if n == 0 {
		return
	}
	now := s.now()
	if !s.paused && !vw.drag.sideways() {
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
	area := ui.Box(c.Key("album")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Clip().Background(ui.RGB(0, 0, 0)).
		Label(fmt.Sprintf("图文 %d / %d", s.idx+1, n)).OnClick(vw.clicked(vw.togglePlay))
	w, h := area.Bounds().W, area.Bounds().H
	area.HandleInput(func(ev ui.InputEvent) bool { return vw.albumInput(ev, w, h) })
	area.Children(func() { vw.albumPictures(c, w) })
	s.navHot = false
	if n > 1 {
		if s.idx > 0 {
			b := albumNav(c, "album-prev", iconPicPrev, "上一张（←）", vw.hud.shown).Left(16)
			s.navHot = s.navHot || b.Hovered()
			if b.Clicked() {
				vw.stepAlbum(-1)
			}
		}
		if s.idx+1 < n {
			b := albumNav(c, "album-next", iconPicNext, "下一张（→）", vw.hud.shown).Right(albumNextRight(vw))
			s.navHot = s.navHot || b.Hovered()
			if b.Clicked() {
				vw.stepAlbum(1)
			}
		}
	}
	if s.paused {
		ui.Box(c.Key("album-paused")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().IgnoreInput(true).Children(func() {
			ui.Box(c).Size(64, 64).Radius(32).Background(colScrim).Center().Children(func() {
				ui.Icon(c, iconPlay).Size(28, 28).TextColor(colOnMedia)
			})
		})
	}
}

// albumLoad is picture url as the slideshow shows it, and its blur.
func albumLoad(c *ui.Context, url string) (pic, blur ui.ImageSource, err error) {
	if url == "" {
		return nil, nil, nil
	}
	blur, _ = netPicLoad(c, url, netimage.Options{MaxSide: 480})
	pic, err = netPicLoad(c, url, netimage.Options{MaxSide: albumPicSide})
	return pic, blur, err
}

// albumInput takes a drag on the picture, w by h (stageInput), and a
// touchpad's swipe sideways.
func (vw *videoWindow) albumInput(ev ui.InputEvent, w, h float32) bool {
	s := vw.album
	switch ev.Kind {
	case ui.InputScroll:
		if ev.DX == 0 || abs32(ev.DX) <= abs32(ev.DY) {
			return false // up and down are the list's
		}
		now := ev.Time
		if now.IsZero() {
			now = time.Now()
		}
		if now.Sub(s.wheelAt) > gestureGap || s.wheelMomentum && !ev.Momentum { // a new gesture: fingers down again
			s.wheelSum, s.wheelStepped = 0, false
		}
		s.wheelAt, s.wheelMomentum = now, ev.Momentum
		if !s.wheelStepped {
			if s.wheelSum += ev.DX; abs32(s.wheelSum) >= albumWheelMin {
				s.wheelStepped = true
				vw.stepAlbum(int(sign32(s.wheelSum)))
			}
		}
		return true
	}
	return vw.stageInput(ev, w, h)
}

// releaseDrag ends a drag dx across the picture, w wide: past an eighth of
// it (50 DIPs at least) towards a picture there is, that one slides in;
// else this one slides back.
func (vw *videoWindow) releaseDrag(dx, w float32) {
	s := vw.album
	n := len(s.al.Pictures)
	dir := 0 // the picture it goes to: 1 the next, -1 the one before
	switch {
	case dx < -max(50, w/8) && s.idx+1 < n:
		dir = 1
	case dx > max(50, w/8) && s.idx > 0:
		dir = -1
	}
	if dir == 0 {
		other, side, off := s.dragNeighbour(dx, w)
		s.slide = albumSlide{active: off != 0, from: off, other: other, side: side}
		return
	}
	old := s.idx
	s.show(old+dir, s.now())
	s.drawn = s.idx // slid in, not faded
	vw.hud.poke(time.Now())
	s.slide = albumSlide{active: true, from: dx + float32(dir)*w, other: old, side: -float32(dir)}
}

// dragNeighbour is, for a drag dx, the picture beside the one showing and
// its side, and where the one showing is: past either end it gives as a
// rubber band, with none beside it.
func (s *albumShow) dragNeighbour(dx, w float32) (other int, side, off float32) {
	switch {
	case dx < 0 && s.idx+1 < len(s.al.Pictures):
		return s.idx + 1, 1, dx
	case dx > 0 && s.idx > 0:
		return s.idx - 1, -1, dx
	}
	return -1, 0, dx * 0.3
}

func sign32(f float32) float32 {
	if f < 0 {
		return -1
	}
	return 1
}

// albumPictures draws the picture showing, w wide: following a drag, the
// picture it goes to beside it, or sliding to its place after one, or
// fading in over the one shown before, which stays while it loads. The
// next picture loads meanwhile (asked first, as netimage brings the last
// asked for first), the one before it comes to the disk.
func (vw *videoWindow) albumPictures(c *ui.Context, w float32) {
	s := vw.album
	n := len(s.al.Pictures)
	if n > 1 {
		albumLoad(c, s.al.Pictures[(s.idx+1)%n].Large())
		if n > 2 {
			if u := s.al.Pictures[(s.idx-1+n)%n].Large(); u != "" {
				netimage.Preload(sized(u, albumPicSide))
			}
		}
	}
	pic, blur, err := albumLoad(c, s.al.Pictures[s.idx].Large())
	if s.drawn >= n {
		s.drawn = -1
	}
	if off, other, side, ok := vw.albumOffset(c, w); ok {
		if blur != nil {
			ui.Image(c.Key("pic-blur"), blur).Fit(ui.Cover).Absolute().Top(-60).Left(-60).Right(-60).Bottom(-60).
				Blur(48).Opacity(0.5).IgnoreInput(true)
		}
		at := func(key string, pic ui.ImageSource, x float32) {
			if pic != nil {
				ui.Image(c.Key(key), pic).Fit(ui.Contain).Absolute().Top(0).Left(0).Right(0).Bottom(0).
					Translate(x, 0).IgnoreInput(true)
			}
		}
		if other >= 0 && other < n {
			op, _, _ := albumLoad(c, s.al.Pictures[other].Large())
			at("pic-beside", op, off+side*w)
		}
		at("pic", pic, off)
		return
	}
	var before, beforeBlur ui.ImageSource
	if s.drawn >= 0 && s.drawn != s.idx {
		before, beforeBlur, _ = albumLoad(c, s.al.Pictures[s.drawn].Large())
	}
	k := float32(1) // how far the picture showing has faded in
	switch {
	case pic == nil:
		k = 0
	case s.drawn != s.idx:
		at := c.Now()
		if s.fadeAt.IsZero() {
			s.fadeAt = at
		}
		if k = min(1, float32(at.Sub(s.fadeAt))/float32(albumFade)); k < 1 {
			c.AnimationFrame()
		} else {
			s.drawn, s.fadeAt = s.idx, time.Time{}
		}
	}
	layer := func(key string, pic, blur ui.ImageSource, op float32) {
		if blur != nil {
			ui.Image(c.Key(key+"-blur"), blur).Fit(ui.Cover).Absolute().Top(-60).Left(-60).Right(-60).Bottom(-60).
				Blur(48).Opacity(0.5 * op).IgnoreInput(true)
		}
		if pic != nil {
			ui.Image(c.Key(key), pic).Fit(ui.Contain).Absolute().Top(0).Left(0).Right(0).Bottom(0).Opacity(op).IgnoreInput(true)
		}
	}
	if before != nil && k < 1 {
		layer("pic-before", before, beforeBlur, 1)
	}
	if k > 0 {
		layer("pic", pic, blur, k)
	}
	if pic == nil && before == nil {
		ui.Column(c.Key("album-wait")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(10).IgnoreInput(true).Children(func() {
			if err != nil {
				ui.Text(c, "图片没载入，稍后自动重试").FontSize(13).TextColor(colOnMediaMuted)
				return
			}
			ui.Spinner(c)
		})
	}
}

// albumOffset is where the picture showing is, w wide, while a drag moves
// it or it slides to its place, and the picture beside it (other, -1 for
// none) on its side; ok is false while it is in its place.
func (vw *videoWindow) albumOffset(c *ui.Context, w float32) (off float32, other int, side float32, ok bool) {
	s := vw.album
	if vw.drag.sideways() {
		other, side, off = s.dragNeighbour(vw.drag.dx, w)
		return off, other, side, true
	}
	sl := &s.slide
	if !sl.active {
		return 0, -1, 0, false
	}
	now := c.Now()
	if sl.at.IsZero() {
		sl.at = now
	}
	k := min(1, float32(now.Sub(sl.at))/float32(albumSlideFor))
	if k >= 1 {
		*sl = albumSlide{}
		return 0, -1, 0, false
	}
	c.AnimationFrame()
	e := 1 - (1-k)*(1-k)*(1-k) // eases out
	return sl.from * (1 - e), sl.other, sl.side, true
}

// albumNav is a round arrow at a side of the picture: dark, to be seen
// over a bright one, showing with the overlays.
func albumNav(c *ui.Context, key string, icon *ui.SVG, label string, shown bool) ui.Element {
	b := playerButton(c.Key(key)).Absolute().Top(0).Bottom(0).MarginY(ui.Auto).Size(40, 40).Radius(20).Center().
		Cursor(ui.CursorPointer).Label(label).Tooltip(label)
	bg := ui.RGBA(0, 0, 0, 0.35)
	if b.Hovered() {
		bg = ui.RGBA(0, 0, 0, 0.6)
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond})).TextColor(colOnMedia).
		Children(func() { pressedIcon(c, b, icon, 18) })
	return fade(b, shown)
}

// albumNextRight is how far from the right the next arrow sits: clear of
// the action rail of a swiped post.
func albumNextRight(vw *videoWindow) float32 {
	if vw.swipe != nil {
		return captionRight
	}
	return 16
}

// albumSeek is the post's progress over the control bar, edge to edge as
// a video's: a segment a picture, the one showing filling over its dwell
// (one line for more than albumSegments). A press goes to the picture
// under it, a drag through them; the pointer on it shows that picture's
// thumbnail above it.
func (vw *videoWindow) albumSeek(c *ui.Context, now time.Time) {
	s := vw.album
	b := &vw.bar
	n := len(s.al.Pictures)
	if n < 2 {
		return
	}
	bar := ui.Box(c.Key("album-seek")).Height(16).Cursor(ui.CursorPointer).Label("图片进度")
	w := bar.Bounds().W
	at := func(x float32) int {
		if w <= 0 {
			return 0
		}
		return min(n-1, max(0, int(x/w*float32(n))))
	}
	bar.HandleInput(func(ev ui.InputEvent) bool {
		switch {
		case ev.Kind == ui.InputPointerDown && ev.Button == 0:
			b.dragging = true
			vw.showPicture(at(ev.X))
			return true
		case ev.Kind == ui.InputPointerMove && b.dragging:
			vw.showPicture(at(ev.X))
			return true
		case ev.Kind == ui.InputPointerUp && b.dragging:
			b.dragging = false
			return true
		}
		return false
	})
	px, _, over := bar.PointerPosition()
	hot := over || b.dragging
	under := at(px)
	if b.dragging {
		under = s.idx
	}
	idx := s.idx
	part := min(float32(s.shown(now))/float32(albumDwell), 1)
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		h := float32(3)
		if hot {
			h = 5
		}
		y := r.Y + r.H/2 - h/2
		track := ui.RGBA(255, 255, 255, 0.28)
		if n > albumSegments {
			p.Fill(ui.Rect{X: r.X - 1, Y: y - 1, W: r.W + 2, H: h + 2}, ui.RGBA(0, 0, 0, 0.25), h/2+1)
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: h}, track, h/2)
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W * (float32(idx) + part) / float32(n), H: h}, colOnMedia, h/2)
			return
		}
		const gap = 3
		segW := (r.W - gap*float32(n-1)) / float32(n)
		for i := range n {
			x := r.X + float32(i)*(segW+gap)
			p.Fill(ui.Rect{X: x - 1, Y: y - 1, W: segW + 2, H: h + 2}, ui.RGBA(0, 0, 0, 0.25), h/2+1)
			p.Fill(ui.Rect{X: x, Y: y, W: segW, H: h}, track, h/2)
			switch {
			case i < idx:
				p.Fill(ui.Rect{X: x, Y: y, W: segW, H: h}, colOnMedia, h/2)
			case i == idx:
				p.Fill(ui.Rect{X: x, Y: y, W: segW * part, H: h}, colOnMedia, h/2)
			case hot && i == under:
				p.Fill(ui.Rect{X: x, Y: y, W: segW, H: h}, ui.RGBA(255, 255, 255, 0.5), h/2)
			}
		}
	})
	if !hot || w <= 0 {
		return
	}
	bar.Children(func() {
		const tipW, tipH = 96, 120
		x := max(0, min(w-tipW, w*(float32(under)+0.5)/float32(n)-tipW/2))
		ui.Column(c.Key("tip")).Absolute().Bottom(20).Left(x).Width(tipW).Padding(4).Gap(4).Radius(10).
			Background(ui.RGBA(0, 0, 0, 0.78)).Shadow(0, 4, 12, 0, ui.RGBA(0, 0, 0, 0.4)).AlignItems(ui.Center).PassThrough().
			Children(func() {
				if u := s.al.Pictures[under].Large(); u != "" {
					netPic(c, u, netimage.Options{MaxSide: 240, Fit: ui.Cover, Placeholder: ui.RGBA(255, 255, 255, 0.08)}).
						Size(tipW-8, tipH-8-22).Radius(6)
				}
				ui.Text(c, fmt.Sprintf("%d / %d", under+1, n)).FontSize(12).FontWeight(700).FontFeatures("tnum").TextColor(colOnMedia)
			})
	})
}

// albumControls are the progress and the control bar of a post: play,
// stepping through the list, which picture of how many and the music's
// name, then 查看原图, the music's volume and as ever.
func (vw *videoWindow) albumControls(c *ui.Context) {
	s := vw.album
	b := &vw.bar
	vw.typing = false
	vw.albumSeek(c, s.now())
	barRow(c, b, func() {
		if barPlay(c, !s.paused).Clicked() {
			vw.togglePlay()
		}
		vw.swipeButtons(c)
		ui.Text(c, fmt.Sprintf("%d / %d", s.idx+1, len(s.al.Pictures))).FontSize(12).FontWeight(600).FontFeatures("tnum").
			TextColor(colOnMedia).Shrink(0).SingleLine().Margin(0, 4)
		if t := s.al.MusicTitle; t != "" && s.al.Music != "" {
			ui.Row(c.Key("album-music")).Gap(4).AlignItems(ui.Center).Shrink(1).MinWidth(0).Margin(0, 4).Children(func() {
				ui.Icon(c, iconMusicNote).Size(14, 14).TextColor(colOnMediaMuted).Shrink(0)
				ui.Text(c, t).FontSize(12).TextColor(colOnMediaMuted).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
			})
		}
		ui.Spacer(c)
		if iconButton(c.Key("album-whole"), iconPicWhole, "查看原图", nil).Clicked() {
			vw.openAlbumPictures()
		}
		barVolume(c, b, &vw.muted, &vw.volume, vw.setSound)
		vw.barTail(c)
	})
}

var (
	iconPicWhole  = svgIcon(`<circle cx="10.5" cy="10.5" r="6.5"/><path d="M20 20l-4.8-4.8M10.5 8v5M8 10.5h5"/>`)
	iconMusicNote = svgIcon(`<path d="M9 18V6l11-2v12"/><circle cx="6.5" cy="18" r="2.5"/><circle cx="17.5" cy="16" r="2.5"/>`)
)

// openAlbumPictures opens the post's pictures in the picture viewer, the
// one showing first, the slideshow waiting meanwhile; closed, it goes on
// from the picture the viewer showed last, playing again if it played.
func (vw *videoWindow) openAlbumPictures() {
	s := vw.album
	if s == nil || len(s.al.Pictures) == 0 {
		return
	}
	resume := !s.paused
	s.pause(s.now())
	vw.openPictures(s.al.Pictures, s.idx)
	vw.viewer.label = "查看图文图片"
	vw.viewer.closed = func(at int) {
		if vw.album != s {
			return
		}
		if at != s.idx {
			s.show(at, s.now())
		}
		if resume {
			s.play(s.now())
		}
	}
}
