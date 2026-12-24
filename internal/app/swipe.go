package app

import (
	"cmp"
	"context"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	netimage "myvideo/internal/pics"
	"myvideo/internal/vod"
)

// A Swiper's videos (Douyin's) play in one window that steps through the
// list they were chosen from, ↑ and ↓ or 上一条 and 下一条, and goes on to
// the next when one ends.

// swipeQueue is where in a list a swiping window is. The list is the
// browser's own, so that both read its pages through the same cursor.
type swipeQueue struct {
	list  *videoList
	idx   int
	dir   int                    // which way it last went: 1 down, -1 up (0: not yet, as down)
	ready map[string]*readyVideo // the videos about idx opened ahead, by ID
	// cold are the rooms opened ahead that went stale, let go of and not
	// opened again (a paused room's stream still comes in): what they
	// read, for going to them to open from.
	cold map[string]*swipeRoom
	// With 视频预加载 (swipesmooth.go): the 图文 posts got ready ahead, by ID,
	// and the item up to which covers were asked for.
	albums   map[string]*albumAhead
	posterTo int
}

// readyVideo is a video of the list opened ahead of being gone to, as
// Douyin's own app keeps the next ones: its detail, its stream and a player
// paused on its first picture, with its sound's pipeline built, so that
// going to it plays at once. Measured on macOS (2026-12): opened cold, a
// feed video shows its first picture after 0.4 to 6 s and moves 0.5 s
// later; handed over from here, it moves within a frame.
type readyVideo struct {
	detail *vod.Detail
	stream vod.Stream
	cand   int
	pl     *streamPlayer // nil while it opens
	failed bool          // it would not open: going to it opens it anew
	room   *swipeRoom    // a room on air opened ahead (swipelive.go): what it plays, its chat not read till gone to
	at     time.Time     // when the room's stream opened: a live picture goes stale paused
	cancel context.CancelFunc
	then   func() // what the window gone to it meanwhile does once it opened, or failed
}

// drawnAhead is whether r's page is built though out of view: an engine of
// the system's gives its first picture only to a window that builds it.
func (r *readyVideo) drawnAhead() bool { return r != nil && r.pl != nil && r.pl.engine != nil }

func (r *readyVideo) close() {
	if r.cancel != nil {
		r.cancel()
	}
	if r.pl != nil {
		r.pl.Close()
		r.pl = nil
	}
}

// Which videos about the one playing are kept open: the next one only.
// Each holds a player, its decoder and AVFoundation's cache of what it
// read, some 20 to 30 MB at 1080p: a second ahead cost that for a swiper
// going on twice, and the one before, kept to go back to, cost it for
// every swipe on to save a reload on the rarer one back. 视频预加载 keeps
// more (swipeReach).
const (
	readyAhead  = 1
	readyBehind = 0
)

// closeWarm lets go of the videos opened ahead.
func (q *swipeQueue) closeWarm() {
	if q == nil {
		return
	}
	for id, r := range q.ready {
		r.close()
		delete(q.ready, id)
	}
	q.cold = nil
	for id, r := range q.albums {
		r.close()
		delete(q.albums, id)
	}
}

// closeAhead lets go of what was opened ahead, but for the video showing
// while it waits for that: let go of, it would never come.
func (vw *videoWindow) closeAhead() {
	q := vw.swipe
	if q == nil {
		return
	}
	id := vw.video.ID
	r, al := q.ready[id], q.albums[id]
	if vw.loading() {
		delete(q.ready, id)
		delete(q.albums, id)
	} else {
		r, al = nil, nil
	}
	q.closeWarm()
	if r != nil {
		q.ready[id] = r
	}
	if al != nil {
		q.albums[id] = al
	}
}

// takeWarm hands over the opened video id, if it is ready.
func (q *swipeQueue) takeWarm(id string) *readyVideo {
	r := q.ready[id]
	if r == nil || r.pl == nil {
		return nil
	}
	delete(q.ready, id)
	return r
}

// opening is video id while it is being opened ahead.
func (q *swipeQueue) opening(id string) *readyVideo {
	if r := q.ready[id]; r != nil && r.pl == nil && !r.failed {
		return r
	}
	return nil
}

// keep holds what played, paused where it is, as the window goes on to
// video to of the list, if swipeReach keeps it from there:
// going back one, it is the next.
func (vw *videoWindow) keep(to int) {
	q, pl := vw.swipe, vw.player
	if q == nil || pl == nil || vw.detail == nil || pl.Err() != nil || vw.part != 0 {
		return
	}
	ahead, behind, _ := vw.app.swipeReach()
	if d := q.idx - to; d > ahead || -d > behind {
		return // load lets go of it
	}
	if q.ready == nil {
		q.ready = map[string]*readyVideo{}
	}
	if old := q.ready[vw.video.ID]; old != nil {
		old.close()
	}
	pl.Pause()
	if pl.Ended() {
		pl.Seek(0)
	}
	q.ready[vw.video.ID] = &readyVideo{detail: vw.detail, stream: vw.stream, cand: vw.cand, pl: pl}
	vw.player = nil
}

// preloadNext opens the videos about the one playing, nearest first, once
// that one plays, and lets go of those further off: one at a time, or, with
// 视频预加载, several and as the one showing still opens.
func (vw *videoWindow) preloadNext() {
	q := vw.swipe
	// Paused (by the user, or as another video or room plays), it opens
	// none: each holds a hardware decoder, which on Windows the other
	// player may need (Douyin's swipe page left open, Bilibili's would not play).
	playing := vw.player != nil && !vw.player.Paused() || vw.album != nil && !vw.album.paused
	smooth, loading := vw.app.smooth, vw.loading()
	if q == nil || !playing && !(smooth && loading) {
		return
	}
	ahead, behind, atOnce := vw.app.swipeReach()
	want := map[string]bool{}
	var order []vod.Video
	live := vw.liveSite()
	opening := 0
	if loading { // it may be waiting for what was opened of it ahead
		want[vw.video.ID] = true
		opening++
	}
	for d := 1; d <= ahead+behind; d++ {
		i := q.idx + d
		if d > ahead {
			i = q.idx - (d - ahead) // those before come last
		}
		if i < 0 || i >= len(q.list.items) {
			continue
		}
		v := q.list.items[i]
		if r := q.ready[v.ID]; i < q.idx && loading && (r == nil || r.pl == nil) {
			continue // gone past before it opened: what comes is first
		}
		switch {
		case v.Pictures > 0:
			if !smooth {
				continue
			}
		case v.LiveRoom != "":
			if live == nil || i != q.idx+1 { // its stream comes in paused all the same, and goes stale
				continue
			}
		}
		want[v.ID] = true
		order = append(order, v)
	}
	for id, r := range q.ready {
		switch {
		case !want[id]:
			r.close()
			delete(q.ready, id)
		case id == vw.video.ID: // counted as loading
		case r.pl == nil && !r.failed:
			opening++
		case r.pl != nil && r.pl.Err() != nil: // gone to, it is opened anew
			r.close()
			r.failed = true
		case r.room != nil && r.pl != nil && time.Since(r.at) > liveStale:
			// A room's picture paused this long is behind its live edge,
			// and its stream comes in paused all the same: let go of, and
			// not opened again, else it is read the whole time the video
			// plays. Gone to, it opens from the lines it read.
			r.close()
			delete(q.ready, id)
			if q.cold == nil {
				q.cold = map[string]*swipeRoom{}
			}
			q.cold[id] = r.room
		}
	}
	for id := range q.cold {
		if !want[id] {
			delete(q.cold, id)
		}
	}
	for id, r := range q.albums {
		if !want[id] {
			r.close()
			delete(q.albums, id)
		}
	}
	if smooth {
		if vw.player != nil && vw.player.stalling() {
			return // it needs the network first
		}
		q.postersAhead()
	}
	for _, v := range order {
		if opening >= atOnce {
			return // the one playing needs the network too
		}
		switch {
		case v.Pictures > 0: // no picture's decoder: not one of atOnce
			if q.albums[v.ID] == nil {
				vw.openAlbumAhead(q, v.ID)
			}
		case q.ready[v.ID] != nil || q.cold[v.ID] != nil:
		case v.LiveRoom != "":
			vw.openRoomAhead(q, v, live)
			opening++
		default:
			vw.open(q, v.ID)
			opening++
		}
	}
}

// open opens video id of q ahead, as readyVideo says.
func (vw *videoWindow) open(q *swipeQueue, id string) {
	if q.ready == nil {
		q.ready = map[string]*readyVideo{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &readyVideo{cancel: cancel}
	q.ready[id] = r
	p, pref, prepare := vw.st.p, vw.app.qualityFor(vw.st.p.ID()), prepareVideo
	go func() {
		d, s, pl, cand := prepare(ctx, p, id, pref)
		vw.update(func() {
			if q.ready[id] != r || ctx.Err() != nil {
				if pl != nil {
					pl.Close() // let go of meanwhile
				}
				return
			}
			r.opened(d, s, pl, cand)
			if r.then != nil {
				r.then()
			}
		})
	}()
}

// opened takes what prepare opened, pl nil if it would not open. A
// picture shown by a layer (native.go) gets it now, while the video before
// plays: made as the swipe hands it over, the layer took 5 to 55 ms of the
// main thread (measured on macOS, 2026-12), a frame or more of the swipe
// stuck.
func (r *readyVideo) opened(d *vod.Detail, s vod.Stream, pl *streamPlayer, cand int) {
	if pl == nil {
		r.failed = true
		return
	}
	pl.enableNative()
	r.detail, r.stream, r.pl, r.cand = d, s, pl, cand
}

// prepareVideo is prepare; tests stand in for it.
var prepareVideo = prepare

// prepare opens video id and leaves it paused on its first picture; pl is
// nil if it would not open.
func prepare(ctx context.Context, p vod.Provider, id, pref string) (d *vod.Detail, s vod.Stream, pl *streamPlayer, cand int) {
	d, err := p.Detail(ctx, id)
	if err != nil || len(d.Parts) == 0 {
		return nil, s, nil, 0
	}
	if s, err = openStreamAt(ctx, p, id, d.Parts[0].ID, 0, pref); err != nil {
		return nil, s, nil, 0
	}
	for i, c := range s.Candidates {
		cctx, ccancel := context.WithTimeout(ctx, candidateTimeout)
		pl, err = openMedia(cctx, c.URL, c.Options, true, true)
		ccancel()
		if ctx.Err() != nil {
			if pl != nil {
				pl.Close()
			}
			return nil, s, nil, 0
		}
		if err != nil {
			continue
		}
		pl.preroll(ctx)
		pl.Pause()
		return d, s, pl, i
	}
	return nil, s, nil, 0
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
			l.items = append(l.items, v)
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
	for i, x := range l.items {
		if x.ID == v.ID {
			q.idx = i
		}
	}
	key := a.swipeKey(st.p.ID())
	if vw := a.videos[key]; vw != nil && !vw.win.IsDestroyed() {
		vw.swipe.closeWarm()
		vw.swipe = q
		vw.paged.goTo(q.idx) // another list: no sliding there from where the last one was
		vw.show(q.idx)
		vw.win.Focus()
		return
	}
	a.newVideoWindow(st, key, v, q)
	a.readAhead(q)
}

// swipeKey is the key of the swiping window v opens in: the platform's one
// window, or, for a ⌘-click or with multiWindow, a window of its own.
func (a *App) swipeKey(id string) string {
	key := id + "/swipe"
	if !a.forceNew && !a.multiWindow {
		return key
	}
	for n := 2; a.videos[key] != nil; n++ {
		key = id + "/swipe#" + strconv.Itoa(n)
	}
	return key
}

// readAhead reads the list's next page when the window nears its end.
func (a *App) readAhead(q *swipeQueue) {
	ahead := swipeAhead
	if a.smooth {
		ahead = smoothListAhead
	}
	if q.idx >= len(q.list.items)-ahead && q.list.fetch != nil {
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
	if i < 0 || i >= len(q.list.items) {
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
	if i < 0 || i >= len(q.list.items) {
		return
	}
	vw.report(true)
	vw.keep(i)
	if i != q.idx {
		q.dir = cmp.Compare(i, q.idx)
	}
	q.idx = i
	q.list.dropStaleRooms(i, time.Now())
	v := q.list.items[i]
	vw.video, vw.detail, vw.part, vw.stream = v, nil, 0, vod.Stream{}
	vw.related, vw.relLoaded, vw.relDone, vw.relErr, vw.relShown, vw.ix = nil, false, false, nil, time.Time{}, interactState{}
	vw.setTitle(v.Title)
	vw.load(0, 0, -1)
	vw.app.readAhead(q)
	if sw := vw.pane(); sw != nil {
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
	gen   int           // list's gen when vw was made: another means the list was read anew
	vw    *videoWindow  // what plays; nil until the list has a video
	full  bool          // it fills the browser, in full screen
	fullT time.Time     // when full was asked, as the window takes a while to get there
	own   *mygo.Window  // the window of its own it fills (刷视频窗口); nil: the browser's page
	seq   int           // the order own opened in, for 播放窗口
	start int           // the list's video it starts at, once it has none playing
	at    time.Duration // where in that video it starts (0: where the account left it)
	side  bool          // the side panel open as it starts
	first *swipeQueue   // the list's first video opened before the page shows (openFirsts), till it does
	post  func(func())  // a test's stand-in for the window's Update

	// A swipe goes one video on: what more of the same gesture comes is
	// dropped (wheel).
	inputAt  time.Time // when the last scroll came
	passedAt time.Time // when the last notch of a wheel was let through
	momentum bool      // the last scroll was a touchpad's momentum
	stepped  bool      // this gesture went on to another video already

	scroll   ui.ScrollState
	h        float32 // a page's height: the view's, as the last frame laid it out
	lastY    float32
	dragging bool // the mouse drags the page (stageInput): it rests where it is put

	shown    uint64 // the browser frame that last built it
	resume   bool   // paused as it went out of sight, to play on its return
	released bool   // its player let go while out of sight
	release  *time.Timer

	surface nativeSurface // where the picture's layer shows in own
}

// surf is where the picture's layer shows: own's, or the browser's.
func (sw *swipePane) surf() *nativeSurface {
	if sw.own != nil {
		return &sw.surface
	}
	return &sw.a.surface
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
		sw.vw.closeRoom()
		sw.vw = nil
	}
	sw.first.closeWarm()
	sw.first = nil
	sw.scroll.Y = 0
	sw.lastY = 0
	sw.start, sw.at = 0, 0
}

// window is the window it shows in.
func (sw *swipePane) window() *mygo.Window {
	if sw.own != nil {
		return sw.own
	}
	return sw.a.win
}

func (sw *swipePane) scrollTo(i int) {
	if sw.h > 0 {
		sw.scroll.ScrollTo(0, float32(i)*sw.h, ui.Smooth)
	}
}

// goTo has page i in view at once.
func (sw *swipePane) goTo(i int) {
	y := float32(i) * sw.h
	sw.scroll.Y, sw.lastY = y, y // stops a ScrollTo on its way too
}

func (sw *swipePane) toggleFull() {
	a := sw.a
	if sw.own != nil {
		sw.own.ToggleFullScreen()
		return
	}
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
	if vw != nil && vw.album != nil {
		if !vw.album.paused {
			vw.album.pause(vw.album.now())
			sw.resume = sw.resume || resume
		}
		return
	}
	if vw == nil || vw.player == nil {
		return
	}
	if !vw.player.Paused() {
		vw.pausePlayer()
		vw.report(true)
		sw.resume = sw.resume || resume
	}
}

// pauseSwipes pauses the swipe pages, as another video or room plays, and
// lets go of the videos they opened ahead, so that their decoders do not
// stand in the way of the one opening.
func (a *App) pauseSwipes() {
	for _, st := range a.vods {
		for _, sw := range []*swipePane{st.swipe, st.swipeWin} {
			if sw == nil {
				continue
			}
			sw.hide(false)
			sw.resume = false
			if sw.own != nil {
				a.handled([]managed{sw}, false)
			}
			sw.first.closeWarm()
			if sw.vw != nil {
				sw.vw.closeAhead()
			}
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
		// The page is no longer visible: keep its current player paused so
		// returning is quick, but release adjacent decoders before another
		// site's video opens.
		sw.vw.closeAhead()
		sw.releaseLater()
	}
}

// releaseLater lets the page's player go after swipeRelease, unless it
// shows again before.
func (sw *swipePane) releaseLater() {
	if sw.release != nil || sw.released {
		return
	}
	var t *time.Timer
	t = time.AfterFunc(swipeRelease, func() {
		sw.a.update(func() {
			if sw.release == t {
				sw.letGo()
			}
		})
	})
	sw.release = t
}

// letGo lets the page's player go, noting where it was for its return,
// and the pictures over what the picture cache keeps.
func (sw *swipePane) letGo() {
	sw.release = nil
	if sw.vw == nil {
		return
	}
	sw.vw.park()
	sw.released = true
	netimage.Shrink()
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
	if w := st.swipeWin; w != nil {
		emptyState(c, "swipe-elsewhere-"+st.p.ID(), iconWindows, "正在独立窗口中刷视频", func() {
			if iconPill(c.Key("swipe-focus"), iconWindows, "切到刷视频窗口", true).Clicked() {
				w.own.Focus()
			}
		})
		return
	}
	sw := a.swipePane(st, l)
	sw.shown = a.frame
	if sw.release != nil && !a.vis.mainHid { // built out of sight, it still goes
		sw.release.Stop()
		sw.release = nil
	}
	sw.body(c)
}

// playsOn is whether what the page paused out of sight plays on as it
// builds: not in the browser while 后台自动暂停 holds it out of sight
// (mainSight), which still builds when covered (Windows, Linux).
func (sw *swipePane) playsOn() bool {
	return sw.resume && (sw.own != nil || !sw.a.vis.mainHid)
}

// body is the swipe page: its pages, the one at rest playing.
func (sw *swipePane) body(c *ui.Context) {
	a, st, l := sw.a, sw.st, sw.list
	if sw.gen != l.gen { // read anew, as after a sign-in
		sw.drop()
		sw.gen = l.gen
	}
	if len(l.items) == 0 {
		a.swipeEmpty(c, st, l)
		return
	}
	vw := sw.vw
	if vw == nil {
		q := &swipeQueue{list: l, idx: min(max(sw.start, 0), len(l.items)-1)}
		key := st.p.ID() + "/swipe-page"
		if sw.own != nil {
			key = st.p.ID() + "/swipe-window"
		}
		vw = &videoWindow{app: a, st: st, key: key, video: l.items[q.idx], win: sw.window(), embed: sw, sidebar: sw.side,
			volume: a.volume(), muted: a.sound.Muted, speed: a.speed(), boostSpeed: boostDefault, status: "正在读取视频…", swipe: q}
		sw.vw = vw
		sw.takeFirst(q)
		if sw.h > 0 {
			y := float32(q.idx) * sw.h
			sw.scroll.Y, sw.lastY = y, y
		}
		at := time.Duration(-1)
		if sw.at > 0 && q.idx == sw.start {
			at = sw.at
		}
		sw.at = 0
		vw.load(0, 0, at)
		a.readAhead(q)
	}
	switch {
	case sw.released && a.vis.mainHid && sw.own == nil: // built out of sight: it stays let go of
	case sw.released:
		sw.released, sw.resume = false, false
		if !vw.unpark() {
			vw.load(vw.part, 0, -1)
		}
	case sw.playsOn():
		sw.resume = false
		vw.playOn()
		if vw.album != nil {
			vw.album.play(vw.album.now())
		}
	}
	if a.autoPause && sw.own == nil && vw.playing() {
		a.sightSoon() // no window event comes as another app covers it
	}
	q := vw.swipe
	a.readAhead(q) // and again once a page that came short is in
	vw.keys(c)
	// In the browser the pages are a card with rounded corners, inset from
	// the window's edges as MyDouyin's stage; in a window of their own or
	// full screen they fill it.
	inset := sw.own == nil && !sw.full
	surf := sw.surf()
	// Its background leaves the hole the playing page's layer shows through.
	around := colSidebar
	if inset {
		around = inksOf(c).gutter
	}
	row := ui.Themed(c.Key("swipe-"+st.p.ID()), mediaTheme(st.p.ID())).Background(ui.Transparent).Row().Grow(1).Shrink(1).AlignItems(ui.Stretch).
		Draw(func(painter *ui.Painter, r ui.Rect) { surf.fillAround(painter, r, around) })
	if inset {
		stageInset(row)
	}
	row.Children(func() {
		sw.pages(c, inset)
		if vw.sidebar {
			vw.side_(c)
		}
	})
	vw.dialogs(c)
	sw.settle(c)
}

// pages are the list's videos one under the other, a page each, the one at
// rest playing: the wheel, a touchpad and a drag go from one to the next
// (wheel, dragPage, settle). inset is that they are a card with rounded
// corners.
func (sw *swipePane) pages(c *ui.Context, inset bool) {
	a, st, vw := sw.a, sw.st, sw.vw
	q, surf := vw.swipe, vw.surf()
	l := q.list
	if q.idx >= len(l.items) { // read anew under a window that plays on
		vw.stage(c)
		return
	}
	sc := ui.Scroll(c.Key("swipe-scroll")).Grow(1).Shrink(1).MinWidth(0).ScrollSnap(ui.SnapMandatory).TrackScroll(&sw.scroll).Scrollbars(false).HandleInput(sw.wheel)
	if vw.stageSlides(c) {
		sc.Transition(stageMotion)
	}
	surf.viewport, surf.radius = sc.Bounds(), 0
	if inset {
		sc.Radius(12).Clip()
		surf.radius = 12
	}
	if b := sc.Bounds(); b.H > 0 {
		sw.resize(b.H, q.idx)
	}
	sc.Children(func() {
		if sw.h <= 0 {
			c.After(time.Millisecond) // the view's height comes with the next frame
			return
		}
		// Every page in sight shows something, not only those next to
		// the one playing: a quick swipe goes by others on its way.
		top := int(sw.scroll.Y / sw.h)
		// The page playing as this build began: going to the next as the
		// stage builds, by its button, must not build the stage there too.
		idx := q.idx
		for i, v := range l.items {
			page := ui.Column(c.Key("sp-" + v.ID)).Height(sw.h).Shrink(0).SnapAlign(ui.Start).Clip()
			switch {
			case i == idx:
				page.Children(func() { vw.stage(c) })
			case i >= idx-1 && i <= idx+1 || i >= top && i <= top+1 || q.ready[v.ID].drawnAhead():
				page.Children(func() { swipeCover(c, v, q.ready[v.ID]) })
				if i == idx+1 {
					q.decodeAhead(c, v.ID)
				}
			}
		}
		if q.idx != idx {
			c.AnimationFrame() // to build it where it is now
		}
		if l.more() || l.err != nil {
			ui.Column(c.Key("sp-tail")).Background(colSidebar).Height(sw.h).Shrink(0).SnapAlign(ui.Start).Center().Gap(10).Children(func() {
				if l.err != nil {
					ui.Text(c, humanErr(l.err)).TextColor(colOnMediaMuted).MaxLines(2)
					a.retryButton(c, st, "swipe-more", l.err, func() { l.err = nil }, "加载失败，重试")
					return
				}
				ui.Spinner(c) // readAhead reads it: built off sight, the page must not
				ui.Text(c, "正在加载更多…").TextColor(colOnMediaMuted)
			})
		}
	})
}

// stageInset insets row, the browser's swipe page, from the edges of the
// window's content alike: the card and the side panel beside it stand off
// the top bar as off the other edges, not hard against it.
func stageInset(row ui.Element) ui.Element { return row.Padding(16) }

// resize takes h as a page's height, keeping page idx, the one playing, in
// view. The scrolling is in DIPs, not pages: left as it was when the pages
// grow (full screen) or shrink, it would rest on another page, and settle
// would play the one before or after.
func (sw *swipePane) resize(h float32, idx int) {
	if h == sw.h {
		return
	}
	sw.h = h
	sw.goTo(idx)
}

// A gesture is the scrolls that come less than gestureGap apart: a
// touchpad's swipe and its momentum, or the notches of a wheel turned in
// one go. A wheel turned on and on goes a video on every wheelRepeat.
const (
	gestureGap  = 180 * time.Millisecond
	wheelRepeat = 600 * time.Millisecond
)

// wheel takes the scrolls of the page, and drops those that would take it
// a second video on in the same gesture: a wheel turned in one go sends
// several notches, each of which the snapping takes to the next page, and
// a touchpad's momentum goes on past the page it came to.
func (sw *swipePane) wheel(ev ui.InputEvent) bool {
	if ev.Kind != ui.InputScroll || ev.DY == 0 {
		return false
	}
	now := ev.Time
	if now.IsZero() {
		now = time.Now()
	}
	quiet := now.Sub(sw.inputAt) > gestureGap
	fresh := quiet || sw.momentum && !ev.Momentum // fingers down again
	sw.inputAt, sw.momentum = now, ev.Momentum
	if ev.Precise {
		if fresh && !ev.Momentum {
			sw.stepped = false
		}
		return sw.stepped
	}
	if fresh || now.Sub(sw.passedAt) > wheelRepeat {
		sw.passedAt, sw.stepped = now, false
		return false // the snapping takes it to the next page
	}
	return true
}

// settle plays the page the scrolling comes to rest at.
//
// As on Douyin's own page, a swipe goes one page on at most: the wheel or
// the touchpad's momentum beyond it is dropped, so that the page it comes
// to is one opened ahead (readyVideo). And it plays as the page snaps in,
// not once the snapping's easing ends, which creeps the last pixels for
// half a second more.
func (sw *swipePane) settle(c *ui.Context) {
	q := sw.vw.swipe
	y := sw.scroll.Y
	if sw.dragging {
		sw.lastY = y
		return // releasePage says where it goes
	}
	if sw.h > 0 && !sw.scroll.Scrolling() { // not ↑ ↓ or a ScrollTo on their way
		lo, hi := float32(max(q.idx-1, 0))*sw.h, float32(q.idx+1)*sw.h
		if y < lo || y > hi {
			y = min(max(y, lo), hi)
			sw.scroll.Y = y
		}
	}
	step := y - sw.lastY
	moved := step != 0
	sw.lastY = y
	if moved {
		c.After(50 * time.Millisecond) // whether it rests is for the next frame to tell
	}
	if sw.h <= 0 || sw.scroll.Scrolling() {
		return
	}
	i := int(y/sw.h + 0.5)
	d := y - float32(i)*sw.h
	// At rest on a page; or nearly there, and slowing as a snap does.
	near := moved && abs32(d) < snapNear*sw.h && abs32(step) < snapSlow*sw.h
	if !near && (moved || abs32(d) > 1) {
		return // between pages, as a page taller than the view lets it rest
	}
	if i != q.idx && i < len(q.list.items) {
		if c.Now().Sub(sw.inputAt) < gestureGap {
			sw.stepped = true // what more the gesture brings stays here
		}
		sw.vw.show(i)
	}
}

// A page snapping in plays once it is within snapNear of a page's height
// of its place and moves less than snapSlow of it a frame.
const (
	snapNear = 0.06
	snapSlow = 0.02
)

func abs32(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}

// swipeCover is a page's cover while another plays: the picture of r, the
// video opened ahead, when it has one, which is what shows once it plays.
func swipeCover(c *ui.Context, v vod.Video, r *readyVideo) {
	ui.Box(c).Grow(1).Clip().Children(func() {
		stagePoster(c, v)
		if r != nil && r.pl != nil && r.pl.bitmap != nil {
			ui.Image(c, r.pl.bitmap).Fill().Fit(ui.Contain).Absolute().Top(0).Left(0).Right(0).Bottom(0)
		}
		if r.drawnAhead() {
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Children(func() { r.pl.view(c) })
			if !r.pl.pictureShown() {
				stagePoster(c, v)
			}
		}
		if v.LiveRoom != "" {
			liveBadge(c, v.Reason).Absolute().Top(16).Left(captionLeft)
		}
		captionBody(c, v.Author.Name, published(v), v.Title, false, nil, nil, nil, nil)
	})
}

// posterSide is the longest side a stage's cover is read at: the same for
// a swipe page's and the stage's, so that both are the one image.
const posterSide = 960

// stagePoster is v's cover as its picture will show, whole on black
// (Contain), as MyDouyin's stage shows Douyin's origin cover: its Poster,
// at the video's proportions, else its Cover. A cover cropped as the list
// shows it, or blurred, changed size or look as the video came in.
func stagePoster(c *ui.Context, v vod.Video) {
	u := cmp.Or(v.Poster, v.Cover)
	ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(ui.RGB(0, 0, 0)).IgnoreInput(true).Children(func() {
		if u != "" {
			// Fit on the element: ui.Contain is Fit's zero, which netimage's
			// Options take for unset, and crop it as Cover. Black while it
			// loads, not the theme's grey.
			netPic(c, u, netimage.Options{MaxSide: posterSide, Placeholder: ui.RGB(0, 0, 0)}).Fit(ui.Contain).
				Absolute().Top(0).Left(0).Right(0).Bottom(0)
		}
	})
}

// swipeEmpty is the swipe page before its first video.
func (a *App) swipeEmpty(c *ui.Context, st *vodState, l *videoList) {
	ui.Themed(c.Key("swipe-empty-"+st.p.ID()), mediaTheme(st.p.ID())).Grow(1).Center().Gap(10).Background(colSidebar).Children(func() {
		switch {
		case l.err != nil:
			msg := humanErr(l.err)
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

// popOut moves the browser's swipe page to a window of its own (刷视频窗口),
// at the video it plays, from where it was, the side panel as it was; the
// page shows it again, from where the window was, as the window closes.
func (a *App) popOut(sw *swipePane) {
	st := sw.st
	if w := st.swipeWin; w != nil {
		w.own.Focus()
		return
	}
	idx, side := 0, false
	var at time.Duration
	if vw := sw.vw; vw != nil {
		idx, side = vw.swipe.idx, vw.sidebar
		if pl := vw.player; pl != nil {
			at = pl.Position()
		}
	}
	if sw.full {
		sw.toggleFull()
	}
	sw.drop()
	w := &swipePane{a: a, st: st, list: sw.list, gen: sw.list.gen, start: idx, at: at, side: side}
	st.swipeWin = w
	w.own = mygo.NewWindow(framed(mygo.WindowOptions{
		Title:           st.p.Name() + " · 刷视频",
		Width:           560, // the first time; then as it was left (StateKey)
		Height:          860,
		MinWidth:        int(swipeLeast.w),
		MinHeight:       int(swipeLeast.h),
		BackgroundColor: "#000000",
		StateKey:        "swipe-window",
		Content:         ui.View(w.view),
	}, hudBarH))
	watchFrame(w.own)
	w.seq = a.track(w)
	w.own.OnClosed(func() {
		a.untrack(w)
		idx, pos := w.start, time.Duration(0)
		if vw := w.vw; vw != nil {
			idx = vw.swipe.idx
			if pl := vw.player; pl != nil {
				pos = pl.Position()
			}
		}
		w.drop()
		if st.swipeWin == w {
			st.swipeWin = nil
		}
		if b := st.swipe; b != nil && b.list == w.list && b.vw == nil {
			b.start, b.at = idx, pos // the page goes on where the window was
		}
		a.win.Update(func() {})
		a.playerClosed()
	})
	a.win.Update(func() {}) // the page says where it went
}

// dockBack closes 刷视频窗口 w, its page going on in the browser from where
// the window was (popOut's OnClosed), and brings the browser to the front.
func (a *App) dockBack(w *swipePane) {
	w.own.Update(w.own.Close) // after this frame, which still builds what plays
	a.showMain()
}

// view is 刷视频窗口.
func (sw *swipePane) view(c *ui.Context) {
	devFrame("刷视频窗口")
	sw.a.fitContent(c, swipeLeast)
	centerLights(c, sw.own, hudBarH)
	sw.a.watch(sw)
	// The root is clear for the picture's layer, as a video window's.
	c.SetTheme(playerTheme)
	sw.surface.begin(sw.own)
	defer sw.surface.end()
	sw.surface.background(c, colSidebar)
	ui.Themed(c, mediaTheme(sw.st.p.ID())).Fill().Background(ui.Transparent).Children(func() {
		ui.Column(c).Fill().Children(func() { sw.body(c) })
	})
}
