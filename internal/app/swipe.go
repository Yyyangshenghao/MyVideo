package app

import (
	"context"
	"errors"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"myvideo/internal/media"
	"myvideo/internal/vod"
)

// A Swiper's videos (Douyin's) play in one window that steps through the
// list they were chosen from, ↑ and ↓ or 上一条 and 下一条, and goes on to
// the next when one ends.

// swipeQueue is where in a list a swiping window is. The list is the
// browser's own, so that both read its pages through the same cursor.
type swipeQueue struct {
	list *videoList
	idx  int
	warm *warmNext // the next video, preloaded while this one plays
}

// warmNext is a video whose stream was opened ahead (media.PreloadStream),
// as MyDouyin's preloadNextVideo does, so that going on to it starts at
// once instead of after its CDN's redirects and first bytes.
type warmNext struct {
	id, url string
	w       *media.WarmVideo // nil while its address is read
}

func (q *swipeQueue) closeWarm() {
	if q.warm != nil {
		q.warm.w.Close() // a nil WarmVideo closes as nothing
		q.warm = nil
	}
}

// takeWarm hands over the preloaded stream of video id, if it is that one.
func (q *swipeQueue) takeWarm(id string) *warmNext {
	wn := q.warm
	if wn == nil || wn.id != id || wn.w == nil {
		return nil
	}
	q.warm = nil
	return wn
}

// preloadNext opens the stream of the video after the one playing, once
// that one plays.
func (vw *videoWindow) preloadNext() {
	q := vw.swipe
	if q == nil || vw.player == nil {
		return
	}
	i := q.idx + 1
	if i >= len(q.list.videos) {
		return // the next page will bring it: this asks again each frame
	}
	id := q.list.videos[i].ID
	if q.warm != nil && q.warm.id == id {
		return
	}
	q.closeWarm()
	wn := &warmNext{id: id}
	q.warm = wn
	p := vw.st.p
	go func() {
		ctx := context.Background()
		d, err := p.Detail(ctx, id)
		if err != nil || len(d.Parts) == 0 {
			return
		}
		s, err := p.Stream(ctx, id, d.Parts[0].ID, 0)
		if err != nil || len(s.Candidates) == 0 {
			return
		}
		c := s.Candidates[0]
		w := media.PreloadStream(ctx, c.URL, c.Options)
		vw.win.Update(func() {
			if q.warm != wn {
				w.Close() // the window went elsewhere meanwhile
				return
			}
			wn.url, wn.w = c.URL, w
		})
	}()
}

// swipeAhead is how near its end a list reads its next page. Douyin's
// recommend feed takes 2 s and more a page and brings 3 to 5 videos that
// play: kept this far ahead, a quick swiper does not catch it up.
const swipeAhead = 8

// fixedList is a list of vs that reads no more.
func fixedList(vs []vod.Video) *videoList {
	l := newVideoList(nil)
	l.started = true
	for _, v := range vs {
		if !l.seen[v.ID] {
			l.seen[v.ID] = true
			l.videos = append(l.videos, v)
		}
	}
	return l
}

// openSwipe plays v in the platform's swiping window, stepping through l.
func (a *App) openSwipe(st *vodState, l *videoList, v vod.Video) {
	if l == nil || !l.seen[v.ID] {
		l = fixedList([]vod.Video{v})
	}
	q := &swipeQueue{list: l}
	for i, x := range l.videos {
		if x.ID == v.ID {
			q.idx = i
		}
	}
	key := st.p.ID() + "/swipe"
	if vw := a.videos[key]; vw != nil && !vw.win.IsDestroyed() {
		vw.swipe = q
		vw.show(q.idx)
		vw.win.Focus()
		return
	}
	a.newVideoWindow(st, key, v, q)
	a.readAhead(q)
}

// readAhead reads the list's next page when the window nears its end.
func (a *App) readAhead(q *swipeQueue) {
	if q.idx >= len(q.list.videos)-swipeAhead && q.list.fetch != nil {
		a.loadVideos(q.list)
	}
}

// step goes d videos on, and says whether there was one to go to.
func (vw *videoWindow) step(d int) bool {
	q := vw.swipe
	if q == nil {
		return false
	}
	i := q.idx + d
	if i < 0 || i >= len(q.list.videos) {
		switch {
		case d < 0:
			vw.say("已经是第一条")
		case q.list.loading:
			vw.say("正在加载更多…")
		default:
			vw.say("没有更多了")
		}
		vw.app.readAhead(q)
		return false
	}
	vw.show(i)
	return true
}

// show plays the list's i-th video in place of the one playing.
func (vw *videoWindow) show(i int) {
	q := vw.swipe
	if i < 0 || i >= len(q.list.videos) {
		return
	}
	vw.report(true)
	q.idx = i
	v := q.list.videos[i]
	vw.video, vw.detail, vw.part, vw.stream = v, nil, 0, vod.Stream{}
	vw.related, vw.relLoaded, vw.ix = nil, false, interactState{}
	vw.setTitle(v.Title)
	vw.load(0, 0, -1)
	vw.app.readAhead(q)
	if sw := vw.embed; sw != nil {
		sw.scrollTo(i) // ↑ ↓ and a video ending: where the wheel would have gone
	}
}

// swipeButtons are 上一条 and 下一条, and where in the list the window is.
func (vw *videoWindow) swipeButtons(c *ui.Context) {
	q := vw.swipe
	if q == nil {
		return
	}
	if iconButton(c.Key("swipe-prev"), iconPrev, "上一条（↑）", nil).Disabled(q.idx <= 0).Clicked() {
		vw.step(-1)
	}
	if iconButton(c.Key("swipe-next"), iconNext, "下一条（↓）", nil).Clicked() {
		vw.step(1)
	}
}

// A Swipe feed (vod.Feed.Swipe) plays in the browser itself, as Douyin's
// own page does: a page the height of the view for each video of the list,
// which the wheel, the touchpad and ↑ ↓ snap from one to the next. The one
// at rest plays, its neighbours show their covers, and the list reads its
// next page while a few are left, so that a page that is slow to come
// (2 s and more for Douyin's) comes while one watches.

// swipeRelease is how long the swipe page keeps its player out of sight,
// paused, before letting it go.
const swipeRelease = 3 * time.Minute

// swipePane is a vodState's swipe page.
type swipePane struct {
	a     *App
	st    *vodState
	list  *videoList
	gen   int          // list's gen when vw was made: another means the list was read anew
	vw    *videoWindow // what plays; nil until the list has a video
	full  bool         // it fills the browser, in full screen
	fullT time.Time    // when full was asked, as the window takes a while to get there

	scroll ui.ScrollState
	h      float32 // a page's height: the view's, as the last frame laid it out
	lastY  float32

	shown    uint64 // the browser frame that last built it
	resume   bool   // paused as it went out of sight, to play on its return
	released bool   // its player let go while out of sight
	release  *time.Timer
}

func (a *App) swipePane(st *vodState, l *videoList) *swipePane {
	if st.swipe == nil || st.swipe.list != l {
		if st.swipe != nil {
			st.swipe.drop()
		}
		st.swipe = &swipePane{a: a, st: st, list: l, gen: l.gen}
	}
	return st.swipe
}

// drop stops what plays, as the list it steps through is gone.
func (sw *swipePane) drop() {
	if sw.vw != nil {
		sw.vw.swipe.closeWarm()
		sw.vw.report(true)
		sw.vw.stop()
		sw.vw = nil
	}
	sw.scroll.Y = 0
	sw.lastY = 0
}

func (sw *swipePane) scrollTo(i int) {
	if sw.h > 0 {
		sw.scroll.ScrollTo(0, float32(i)*sw.h, ui.Smooth)
	}
}

func (sw *swipePane) toggleFull() {
	a := sw.a
	sw.full = !sw.full
	sw.fullT = time.Now()
	if sw.full != a.win.IsFullScreen() {
		a.win.ToggleFullScreen()
	}
}

// hide pauses what plays, as the browser shows another page or another
// video plays: resume says whether to play on when it shows again.
func (sw *swipePane) hide(resume bool) {
	vw := sw.vw
	if vw == nil || vw.player == nil {
		return
	}
	if !vw.player.Paused() {
		vw.player.Pause()
		vw.report(true)
		sw.resume = sw.resume || resume
	}
}

// pauseSwipes pauses the swipe pages, as another video or room plays.
func (a *App) pauseSwipes() {
	for _, st := range a.vods {
		if sw := st.swipe; sw != nil {
			sw.hide(false)
			sw.resume = false
		}
	}
}

// swipesOutOfSight pauses the swipe pages the frame just built left out,
// and lets their players go after swipeRelease.
func (a *App) swipesOutOfSight() {
	for _, st := range a.vods {
		sw := st.swipe
		if sw == nil || sw.shown == a.frame || sw.vw == nil || sw.release != nil || sw.released {
			continue
		}
		sw.hide(true)
		var t *time.Timer
		t = time.AfterFunc(swipeRelease, func() {
			a.win.Update(func() {
				if sw.release != t || sw.vw == nil {
					return
				}
				sw.release = nil
				sw.vw.swipe.closeWarm()
				sw.vw.report(true)
				sw.vw.stop()
				sw.released = true
			})
		})
		sw.release = t
	}
}

// fullSwipe is the swipe page filling the browser, if one does.
func (a *App) fullSwipe() *swipePane {
	for _, st := range a.vods {
		sw := st.swipe
		if sw == nil || !sw.full {
			continue
		}
		// Left by the window's own button or Esc: the page goes back in.
		if !a.win.IsFullScreen() && time.Since(sw.fullT) > 2*time.Second {
			sw.full = false
			continue
		}
		return sw
	}
	return nil
}

// swipeView is the swipe page of l.
func (a *App) swipeView(c *ui.Context, st *vodState, l *videoList) {
	sw := a.swipePane(st, l)
	sw.shown = a.frame
	if sw.release != nil {
		sw.release.Stop()
		sw.release = nil
	}
	if sw.gen != l.gen { // read anew, as after a sign-in
		sw.drop()
		sw.gen = l.gen
	}
	if len(l.videos) == 0 {
		a.swipeEmpty(c, st, l)
		return
	}
	vw := sw.vw
	if vw == nil {
		q := &swipeQueue{list: l}
		vw = &videoWindow{app: a, st: st, key: st.p.ID() + "/swipe-page", video: l.videos[0], win: a.win, embed: sw,
			volume: 1, speed: "1.0x", status: "正在读取视频…", swipe: q}
		sw.vw = vw
		vw.load(0, 0, -1)
		a.readAhead(q)
	}
	switch {
	case sw.released:
		sw.released, sw.resume = false, false
		vw.load(vw.part, 0, -1)
	case sw.resume:
		sw.resume = false
		if vw.player != nil {
			vw.player.Play()
		}
	}
	q := vw.swipe
	a.readAhead(q) // and again once a page that came short is in
	vw.keys(c)
	ui.Row(c.Key("swipe-" + st.p.ID())).Grow(1).Shrink(1).AlignItems(ui.Stretch).Background(colSidebar).Children(func() {
		sc := ui.Scroll(c.Key("swipe-scroll")).Grow(1).Shrink(1).ScrollSnap(ui.SnapMandatory).TrackScroll(&sw.scroll).Scrollbars(false)
		if b := sc.Bounds(); b.H > 0 {
			sw.h = b.H
		}
		sc.Children(func() {
			if sw.h <= 0 {
				c.After(time.Millisecond) // the view's height comes with the next frame
				return
			}
			for i, v := range l.videos {
				page := ui.Column(c.Key("sp-" + v.ID)).Height(sw.h).Shrink(0).SnapAlign(ui.Start).Clip()
				switch {
				case i == q.idx:
					page.Children(func() { vw.stage(c) })
				case i >= q.idx-1 && i <= q.idx+1:
					page.Children(func() { swipeCover(c, v) })
				}
			}
			if l.more() || l.err != nil {
				ui.Column(c.Key("sp-tail")).Height(sw.h).Shrink(0).SnapAlign(ui.Start).Center().Gap(10).Children(func() {
					if l.err != nil {
						ui.Text(c, l.err.Error()).TextColor(colOnMediaMuted).MaxLines(2)
						a.retryButton(c, st, "swipe-more", l.err, func() { l.err = nil }, "加载失败，重试")
						return
					}
					ui.Spinner(c) // readAhead reads it: built off sight, the page must not
					ui.Text(c, "正在加载更多推荐…").TextColor(colOnMediaMuted)
				})
			}
		})
		if vw.sidebar {
			vw.side_(c)
		}
	})
	sw.settle(c)
}

// settle plays the page the scrolling came to rest at.
func (sw *swipePane) settle(c *ui.Context) {
	y := sw.scroll.Y
	moved := y != sw.lastY
	sw.lastY = y
	if moved {
		c.After(50 * time.Millisecond) // whether it rests is for the next frame to tell
		return
	}
	if sw.h <= 0 || sw.scroll.Scrolling() {
		return
	}
	i := int(y/sw.h + 0.5)
	if d := y - float32(i)*sw.h; d > 1 || d < -1 {
		return // between pages, as a page taller than the view lets it rest
	}
	if q := sw.vw.swipe; i != q.idx && i < len(q.list.videos) {
		sw.vw.show(i)
	}
}

// swipeCover is a page's cover while another plays.
func swipeCover(c *ui.Context, v vod.Video) {
	ui.Box(c).Grow(1).Clip().Children(func() {
		stageWait(c, v.Cover, func() {})
		if v.Cover != "" {
			netimage.Image(c, v.Cover, netimage.Options{MaxSide: 960, Fit: ui.Contain}).Absolute().Top(0).Left(0).Right(0).Bottom(0)
		}
		ui.Text(c, v.Title).FontSize(15).FontWeight(700).TextColor(colOnMedia).MaxLines(2).Ellipsis("…").
			Absolute().Left(20).Right(20).Bottom(28)
	})
}

// swipeEmpty is the swipe page before its first video.
func (a *App) swipeEmpty(c *ui.Context, st *vodState, l *videoList) {
	ui.Column(c.Key("swipe-empty-" + st.p.ID())).Grow(1).Center().Gap(10).Background(colSidebar).Children(func() {
		switch {
		case l.err != nil:
			msg := l.err.Error()
			if errors.Is(l.err, vod.ErrLoginRequired) {
				msg = "需要登录"
			}
			emptyNote(c, msg).MaxLines(3)
			a.retryButton(c, st, "swipe-empty", l.err, func() {
				if l.next != "" {
					l.err = nil
				} else {
					l.reset()
				}
			}, "重试")
		case l.more():
			a.loadVideos(l)
			ui.Spinner(c)
			ui.Text(c, "正在获取推荐…").TextColor(colOnMediaMuted)
		default:
			emptyNote(c, "这里还没有视频")
		}
	})
}
