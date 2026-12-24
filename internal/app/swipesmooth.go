package app

import (
	"context"
	"log"
	"runtime"
	"time"

	"github.com/egoist/mygo/ui"

	netimage "myvideo/internal/pics"
	"myvideo/internal/vod"
)

// 视频预加载 (设置 › 抖音 › 推荐), off by default as it costs memory and
// traffic, has the swipe pages open what is swiped to well before it is:
// several videos on at once rather than the next once this one plays, the
// one before kept where it was left, the first one before the page is
// opened, a 图文 post's pictures and music, and the list read further
// ahead. Measured on macOS (2026-12-24, 1003 swipes, 6 videos): 18% of
// swipes came within 2 s of the last, and a video took 1.4 s to open, 1.9 s
// at worst; three opened at once took no longer each, some 15 MB apiece.
const (
	smoothAhead     = 3
	smoothBehind    = 1
	smoothAtOnce    = 3
	smoothListAhead = 16
	// firstKeep is how long the first video waits for its page, opened
	// ahead of it, before it is let go of.
	firstKeep = 10 * time.Minute
	// stallHold is how long the picture playing may stand still before
	// nothing more is opened ahead, to leave it the network.
	stallHold = time.Second
)

// swipeReach is how many videos after and before the one playing are kept
// open, and how many open at once.
func (a *App) swipeReach() (ahead, behind, atOnce int) {
	if a.smooth && !a.fewer {
		return smoothAhead, smoothBehind, smoothAtOnce
	}
	return readyAhead, readyBehind, 1
}

// starveAfter is how long the video playing may show no picture at all,
// others open ahead, before those are let go of.
const starveAfter = 3 * time.Second

// starved reports, having it opened again, that pl, playing, cannot show a
// picture while others are open ahead. Each of Media Foundation's and
// GStreamer's players may hold a hardware decoder, of which some GPUs have
// few: one more plays its sound with no picture, or fails. Those ahead are
// let go of, and no more than the next is opened for the rest of this run.
// AVFoundation shares its decoders out by itself.
func (vw *videoWindow) starved(pl *streamPlayer) bool {
	q := vw.swipe
	if q == nil || pl.engine == nil || !vw.app.smooth || vw.app.fewer || pl.pictureShown() {
		return false
	}
	if pl.Err() == nil && (pl.paused || pl.lastUpdate.Sub(pl.waitFrom) < starveAfter) {
		return false
	}
	held := 0
	for _, r := range q.ready {
		if r.pl != nil {
			held++
		}
	}
	if held == 0 {
		return false
	}
	log.Printf("%s: no picture with %d more open: only the next is opened ahead from now on", vw.key, held)
	vw.app.fewer = true
	q.closeWarm()
	cand := vw.cand
	if vw.room != nil {
		cand = vw.room.line
	}
	vw.loadFrom(vw.part, 0, pl.Position(), cand, true)
	return true
}

// coverUntilShown keeps the video's cover over pl's picture until it has
// one, as MyDouyin's playbackCover, rather than its black.
func (vw *videoWindow) coverUntilShown(c *ui.Context, pl *streamPlayer) {
	if pl.pictureShown() {
		return
	}
	stagePoster(c, vw.video)
	if pl.engine == nil { // an engine wakes the window as its picture comes
		c.After(16 * time.Millisecond)
	}
}

// smoothRow is 视频预加载 in the page of a platform one swipes through.
func (a *App) smoothRow(c *ui.Context, p *platform) {
	what := "预加载后续视频并保留上一条，减少切换时的等待；内存占用约增加 60–120 MB，流量消耗相应增加"
	if runtime.GOOS != "darwin" { // not measured there
		what = "预加载后续视频并保留上一条，减少切换时的等待；内存占用和流量消耗相应增加"
	}
	settingRow(c, "setting-smooth-"+p.id, "视频预加载", what, func() {
		on := a.smooth
		if ui.Switch(c.Key("setting-smooth-switch-"+p.id), &on).Label("视频预加载").Changed() {
			a.setSmooth(on)
		}
	})
}

// swipes reports whether the platform's videos are swiped through.
func (p *platform) swipes() bool {
	if p.vod == nil {
		return false
	}
	_, ok := p.vod.p.(vod.Swiper)
	return ok
}

// setSmooth turns 视频预加载 on or off: off, what it opened further ahead
// is let go of (the next preloadNext would only come as the page shows).
func (a *App) setSmooth(on bool) {
	a.smooth, a.fewer = on, false
	a.savePrefs()
	if on {
		return
	}
	for _, st := range a.vods {
		for _, sw := range []*swipePane{st.swipe, st.swipeWin} {
			if sw == nil {
				continue
			}
			sw.first.closeWarm()
			sw.first = nil
			if sw.vw != nil {
				sw.vw.closeAhead()
			}
		}
	}
	for _, vw := range a.videos {
		vw.closeAhead()
	}
}

// openFirsts opens the first video of each swipe page not shown yet, once
// its list has one, so that the page plays as it is opened. It does so
// once a list, and not while a player window is open, which may need the
// decoder.
func (a *App) openFirsts() {
	if !a.smooth || len(a.videos)+len(a.players) > 0 {
		return
	}
	for _, st := range a.vods {
		if _, ok := st.p.(vod.Swiper); !ok || st.swipeWin != nil || st.swipe != nil && st.swipe.vw != nil {
			continue
		}
		for _, f := range st.p.Feeds() {
			l := st.feeds[f.ID]
			if !f.Swipe || l == nil || len(l.items) == 0 {
				continue
			}
			sw := a.swipePane(st, l)
			if sw.first != nil && sw.gen != l.gen { // read anew
				sw.first.closeWarm()
				sw.first = nil
			}
			sw.gen = l.gen
			if sw.first == nil && sw.start == 0 {
				sw.openFirst()
			}
		}
	}
}

// openFirst opens the list's first video ahead of the page showing.
func (sw *swipePane) openFirst() {
	v := sw.list.items[0]
	q := &swipeQueue{list: sw.list}
	sw.first = q
	vw := &videoWindow{app: sw.a, st: sw.st, win: sw.window(), video: v, swipe: q, post: sw.post}
	switch {
	case v.LiveRoom != "": // its stream would go stale in a moment
	case v.Pictures > 0:
		vw.openAlbumAhead(q, v.ID)
	default:
		vw.open(q, v.ID)
	}
	time.AfterFunc(firstKeep, func() {
		vw.update(func() {
			if sw.first == q {
				q.closeWarm()
			}
		})
	})
}

// takeFirst hands q, the page's own as it first shows, what openFirst
// opened, if it starts there.
func (sw *swipePane) takeFirst(q *swipeQueue) {
	f := sw.first
	if f == nil {
		return
	}
	sw.first = nil
	if q.idx != 0 {
		f.closeWarm()
		return
	}
	// The maps themselves: what still opens looks itself up in them.
	q.ready, q.albums = f.ready, f.albums
}

// albumAhead is a 图文 post got ready ahead of being gone to: its first
// pictures on the disk, its music open and paused.
type albumAhead struct {
	cancel context.CancelFunc
	first  string        // its first picture; "" until it was read
	done   chan struct{} // closed once the music opened, or did not
	music  albumMusic    // once done; nil: none, or it would not open
}

// close lets go of what it opened, or will have.
func (r *albumAhead) close() {
	r.cancel()
	go func() {
		<-r.done
		if r.music != nil {
			r.music.Close()
		}
	}()
}

// wait is the music, now the caller's, once it opened: nil when it did
// not, or ctx ended first, r then being let go of.
func (r *albumAhead) wait(ctx context.Context) albumMusic {
	select {
	case <-r.done:
		return r.music
	case <-ctx.Done():
		r.close()
		return nil
	}
}

// albumPicsAhead is how many of a post's pictures come to the disk ahead.
const albumPicsAhead = 3

// openAlbumAhead gets post id of q ready ahead, as albumAhead says.
func (vw *videoWindow) openAlbumAhead(q *swipeQueue, id string) {
	if q.albums == nil {
		q.albums = map[string]*albumAhead{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &albumAhead{cancel: cancel, done: make(chan struct{})}
	q.albums[id] = r
	p := vw.st.p
	go func() {
		defer close(r.done)
		d, err := p.Detail(ctx, id)
		if err != nil || d.Album == nil || ctx.Err() != nil {
			return
		}
		al := d.Album
		for i := min(albumPicsAhead, len(al.Pictures)) - 1; i >= 0; i-- { // the last asked for comes first
			if u := al.Pictures[i].Large(); u != "" {
				netimage.Preload(sized(u, albumPicSide))
			}
		}
		if len(al.Pictures) > 0 {
			vw.update(func() { r.first = al.Pictures[0].Large() })
		}
		if al.Music == "" {
			return
		}
		m, err := openMusic(ctx, al.Music, al.MusicOptions, al.MusicStart, al.MusicEnd)
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("%s music ahead: %v", id, err)
			}
			return
		}
		r.music = m
	}()
}

// takeAlbum hands over the post id got ready ahead; nil when it was not.
func (q *swipeQueue) takeAlbum(id string) *albumAhead {
	if q == nil {
		return nil
	}
	r := q.albums[id]
	delete(q.albums, id)
	return r
}

// decodeAhead has the next page's first picture, when it is a post, in
// memory as it comes in, rather than a spinner between its cover and it.
func (q *swipeQueue) decodeAhead(c *ui.Context, id string) {
	if r := q.albums[id]; r != nil && r.first != "" {
		albumLoad(c, r.first)
	}
}

// postersAhead has the covers of the videos after the one playing come to
// the disk, past those opened ahead: a quick swiper gets to them first.
func (q *swipeQueue) postersAhead() {
	if q.posterTo < q.idx {
		q.posterTo = q.idx
	}
	for to := min(q.idx+2*smoothAhead, len(q.list.items)-1); q.posterTo < to; {
		q.posterTo++
		v := q.list.items[q.posterTo]
		if u := v.Poster; u != "" {
			netimage.Preload(sized(u, posterSide))
		}
	}
}

// loading is whether the video showing is still being opened.
func (vw *videoWindow) loading() bool {
	return vw.player == nil && vw.album == nil && vw.cancel != nil && vw.err == nil
}

// stalling is whether the picture playing stands still, as for want of
// the network.
func (p *streamPlayer) stalling() bool {
	return !p.paused && !p.lastUpdate.IsZero() && p.lastUpdate.Sub(p.waitFrom) > stallHold
}
