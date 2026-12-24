package app

import (
	"context"
	"fmt"
	"image"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/media"
	"myvideo/internal/vod"
)

// smoothVOD is a platform swiped through, its feed read already.
type smoothVOD struct {
	waitingVOD
	album *vod.Album
}

func (smoothVOD) Swipe()            {}
func (smoothVOD) Feeds() []vod.Feed { return []vod.Feed{{ID: "rec", Name: "推荐", Swipe: true}} }
func (p smoothVOD) Detail(_ context.Context, id string) (*vod.Detail, error) {
	return &vod.Detail{Video: vod.Video{ID: id}, Parts: []vod.Part{{ID: id}}, Album: p.album}, nil
}

// opener stands in for prepare: each video opens once let through.
type opener struct {
	mu    sync.Mutex
	asked []string
	let   chan struct{}
}

func (o *opener) list() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	l := slices.Clone(o.asked)
	slices.Sort(l)
	return l
}

func useOpener(t *testing.T) *opener {
	o := &opener{let: make(chan struct{})}
	old := prepareVideo
	prepareVideo = func(ctx context.Context, _ vod.Provider, id, _ string) (*vod.Detail, vod.Stream, *streamPlayer, int) {
		o.mu.Lock()
		o.asked = append(o.asked, id)
		o.mu.Unlock()
		select {
		case <-o.let:
		case <-ctx.Done():
			return nil, vod.Stream{}, nil, 0
		}
		return &vod.Detail{Video: vod.Video{ID: id}, Parts: []vod.Part{{ID: id}}}, vod.Stream{}, fakePlayer(true), 0
	}
	t.Cleanup(func() { prepareVideo = old })
	return o
}

func (o *opener) asks(t *testing.T, want ...string) {
	t.Helper()
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end) && len(o.list()) < len(want); {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(10 * time.Millisecond) // for one too many
	if got := o.list(); !slices.Equal(got, want) {
		t.Fatalf("opened %v, want %v", got, want)
	}
}

// smoothWindow is a swipe page playing the first of n videos, v0 on.
func smoothWindow(t *testing.T, n int) (*videoWindow, postQueue) {
	var vs []vod.Video
	for i := range n {
		vs = append(vs, vod.Video{ID: fmt.Sprintf("v%d", i)})
	}
	pl := fakePlayer(true)
	pl.paused = false
	q := make(postQueue, 64)
	vw := &videoWindow{app: &App{smooth: true}, st: &vodState{p: smoothVOD{waitingVOD: waitingVOD{hudVOD{id: "douyin"}}}}, key: "k", video: vs[0],
		detail: &vod.Detail{Video: vs[0], Parts: []vod.Part{{ID: "v0"}}}, volume: 1, speed: 1, ctx: context.Background(), player: pl, post: q.post,
		swipe: &swipeQueue{list: fixedList(vs)}}
	t.Cleanup(func() { vw.swipe.closeWarm(); vw.stop() })
	return vw, q
}

func readyNow(vw *videoWindow, ids ...string) func() bool {
	return func() bool {
		for _, id := range ids {
			if r := vw.swipe.ready[id]; r == nil || r.pl == nil {
				return false
			}
		}
		return true
	}
}

// 视频预加载 opens the next three at once; swiped to, each plays at once,
// and the one before is kept, going on where it was left. Off, the next
// alone is opened and none kept behind, as once decoders ran out.
func TestSmoothOpensSeveral(t *testing.T) {
	o := useOpener(t)
	close(o.let)
	vw, q := smoothWindow(t, 8)
	first := vw.player
	vw.preloadNext()
	o.asks(t, "v1", "v2", "v3")
	q.until(t, "opened three", readyNow(vw, "v1", "v2", "v3"))
	for i := 1; i <= 3; i++ { // quicker than any opens
		next := vw.swipe.ready[fmt.Sprintf("v%d", i)].pl
		vw.show(i)
		if vw.player != next || next.Paused() {
			t.Fatalf("v%d does not play at once", i)
		}
		if i == 1 {
			vw.show(0)
			if vw.player != first || first.Paused() || first.Position() != time.Minute {
				t.Fatal("back to the one before, it does not go on where it was")
			}
			vw.show(1)
		}
	}
	vw.preloadNext()
	if !first.closed || vw.swipe.ready["v0"] != nil || vw.swipe.ready["v2"] == nil {
		t.Fatalf("kept behind: v0 closed %v, ready %v", first.closed, vw.swipe.ready)
	}
}

func TestSmoothOffOpensOne(t *testing.T) {
	for _, few := range []bool{false, true} { // off; on, but too few decoders
		o := useOpener(t)
		vw, _ := smoothWindow(t, 8)
		vw.app.smooth, vw.app.fewer = few, few
		vw.preloadNext()
		vw.preloadNext()
		o.asks(t, "v1")
		pl := vw.player
		vw.show(1)
		if !pl.closed {
			t.Fatal("the one before is kept")
		}
		vw.swipe.closeWarm()
	}
}

// Swiped to while it still opens, a video is waited for, and those after
// it open meanwhile; what lets go of those opened ahead leaves it.
func TestSmoothOpensWhileLoading(t *testing.T) {
	o := useOpener(t)
	vw, q := smoothWindow(t, 8)
	vw.preloadNext()
	o.asks(t, "v1", "v2", "v3")
	vw.show(2)
	vw.preloadNext()
	o.asks(t, "v1", "v2", "v3", "v4")
	vw.app.videos = map[string]*videoWindow{"k": vw}
	vw.app.setSmooth(false)
	if r := vw.swipe.ready; len(r) != 1 || r["v2"] == nil {
		t.Fatalf("left opening: %v", r)
	}
	close(o.let)
	q.until(t, "played v2", func() bool { return vw.player != nil && vw.video.ID == "v2" })
}

// The picture playing standing still, nothing more is opened.
func TestSmoothStallComesFirst(t *testing.T) {
	o := useOpener(t)
	vw, _ := smoothWindow(t, 8)
	now := time.Now()
	vw.player.lastUpdate, vw.player.waitFrom = now, now.Add(-2*stallHold)
	vw.preloadNext()
	o.asks(t)
	vw.player.waitFrom = now
	vw.preloadNext()
	o.asks(t, "v1", "v2", "v3")
}

// The first video opens as its list is read, before the page shows, once,
// and the page takes it; not off, nor while a player window is open.
func TestSmoothOpensFirst(t *testing.T) {
	o := useOpener(t)
	close(o.let)
	l := fixedList([]vod.Video{{ID: "v0"}, {ID: "v1"}})
	st := &vodState{p: smoothVOD{waitingVOD: waitingVOD{hudVOD{id: "douyin"}}}, feeds: map[string]*videoList{"rec": l}}
	a := &App{vods: []*vodState{st}}
	q := make(postQueue, 64)
	st.swipe = &swipePane{a: a, st: st, list: l, gen: l.gen, post: q.post}
	a.openFirsts()
	a.smooth, a.videos = true, map[string]*videoWindow{"b": {}}
	a.openFirsts()
	o.asks(t)
	a.videos = nil
	a.openFirsts()
	a.openFirsts()
	o.asks(t, "v0")
	sw := st.swipe
	q.until(t, "opened the first", func() bool { r := sw.first.ready["v0"]; return r != nil && r.pl != nil })
	pl := sw.first.ready["v0"].pl
	page := &swipeQueue{list: l}
	sw.takeFirst(page)
	if r := page.takeWarm("v0"); r == nil || r.pl != pl || pl.closed || sw.first != nil {
		t.Fatal("the page does not take it")
	}
	sw.openFirst()
	q.until(t, "opened it again", func() bool { r := sw.first.ready["v0"]; return r != nil && r.pl != nil })
	pl = sw.first.ready["v0"].pl
	a.pauseSwipes() // another video plays
	if !pl.closed {
		t.Fatal("kept as another video plays")
	}
}

// goneMusic tells as it is closed.
type goneMusic struct {
	fakeMusic
	gone chan struct{}
}

func (m *goneMusic) Close() { close(m.gone) }

// A 图文 post's music opens ahead and plays as it is gone to, opened once;
// passed by, it is let go of.
func TestSmoothAlbumMusicAhead(t *testing.T) {
	useOpener(t)
	var mu sync.Mutex
	opened := 0
	old := openMusic
	openMusic = func(context.Context, string, media.StreamOptions, time.Duration, time.Duration) (albumMusic, error) {
		mu.Lock()
		defer mu.Unlock()
		opened++
		return &goneMusic{gone: make(chan struct{})}, nil
	}
	t.Cleanup(func() { openMusic = old })
	vw, q := smoothWindow(t, 3)
	al := &vod.Album{Pictures: []vod.Picture{{}, {}}, Music: "https://m/1.mp3"}
	vw.st.p = smoothVOD{waitingVOD{hudVOD{id: "douyin"}}, al}
	for i := 1; i < 3; i++ {
		vw.swipe.list.items[i].Pictures = 2
	}
	vw.preloadNext()
	one, two := vw.swipe.albums["v1"], vw.swipe.albums["v2"]
	if one == nil || two == nil {
		t.Fatal("the posts are not got ready")
	}
	<-one.done
	<-two.done
	vw.show(1)
	q.until(t, "played its music", func() bool { return vw.album != nil && vw.album.music != nil })
	if m := one.music.(*goneMusic); !m.playing || opened != 2 {
		t.Fatalf("playing %v, %d opened", m.playing, opened)
	}
	vw.swipe.closeWarm()
	select {
	case <-two.music.(*goneMusic).gone:
	case <-time.After(2 * time.Second):
		t.Fatal("the post passed by keeps its music")
	}
}

// 视频预加载 is a switch in the page of a platform swiped through, off by
// default, kept and read back.
func TestSmoothSetting(t *testing.T) {
	a := testApp(t)
	a.vods[1].p = struct {
		fakeVOD
		vod.Swiper
	}{fakeVOD: fakeVOD{id: "solo"}}
	a.applyPrefs(prefs{})
	if a.smooth || a.platforms[0].swipes() {
		t.Fatal("on by default, or offered where nothing is swiped")
	}
	a.openSettings(settingsPlayback)
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Box(c).Fill().Children(func() { a.settingsSheet(c) })
	}, 1280, 820)
	tt.Frame()
	if err := tt.Click("solo"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleSwitch && info.Name == "视频预加载" {
			tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
		}
	}
	tt.Frame()
	if !a.smooth || !a.currentPrefs().Smooth {
		t.Fatalf("switched on: app %v, saved %v", a.smooth, a.currentPrefs().Smooth)
	}
	shotTo(t, tt, "smooth-setting.png")
	pr := a.currentPrefs()
	a.smooth = false
	if a.applyPrefs(pr); !a.smooth {
		t.Fatal("not read back")
	}
}

// engineVideo is a player as Windows' and Linux's: one of the system's
// engine, a picture in it once shown says so.
func engineVideo(t *testing.T) *streamPlayer {
	vp, err := ui.NewVideoPlayer(&oneFrame{})
	if err != nil {
		t.Fatal(err)
	}
	vp.Pause()
	return &streamPlayer{live: &fakeLive{dur: time.Minute}, engine: vp, vod: true, paused: true}
}

type oneFrame struct{}

func (*oneFrame) Next() (ui.VideoFrame, error) {
	return ui.VideoFrame{Image: image.NewRGBA(image.Rect(0, 0, 16, 9)), Duration: time.Hour}, nil
}
func (*oneFrame) Rewind() error { return nil }

func usePictures(t *testing.T) map[*ui.VideoPlayer]bool {
	has := map[*ui.VideoPlayer]bool{}
	old := engineReady
	engineReady = func(vp *ui.VideoPlayer) bool { return has[vp] }
	t.Cleanup(func() { engineReady = old })
	return has
}

// A system's engine takes its first picture only once a window builds it:
// each opened ahead is built, out of view too, not only the next.
func TestSmoothEnginesDrawnAhead(t *testing.T) {
	useOpener(t)
	usePictures(t)
	vw, _ := smoothWindow(t, 8)
	vw.swipe.ready = map[string]*readyVideo{}
	for _, id := range []string{"v1", "v2", "v3"} {
		vw.swipe.ready[id] = &readyVideo{pl: engineVideo(t)}
	}
	sw := &swipePane{a: vw.app, st: vw.st, list: vw.swipe.list, vw: vw}
	vw.paged = sw
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() { sw.pages(c, false) })
	}, hudTestW, 720)
	tt.Frame()
	tt.Advance(50 * time.Millisecond)
	for _, id := range []string{"v1", "v2", "v3"} {
		if vw.swipe.ready[id].pl.lastUpdate.IsZero() {
			t.Errorf("%s is not built (page %v high)", id, sw.h)
		}
	}
}

// With no picture for starveAfter while others are open ahead, those are
// let go of, the video is opened again, and only the next is opened ahead
// from then on; a picture there, or none held, nothing is.
func TestSmoothGivesWayWithoutDecoder(t *testing.T) {
	useOpener(t)
	has := usePictures(t)
	vw, _ := smoothWindow(t, 8)
	pl := engineVideo(t)
	pl.paused = false
	vw.player = pl
	pl.lastUpdate = time.Now()
	pl.waitFrom = pl.lastUpdate.Add(-starveAfter)
	if vw.starved(pl) {
		t.Fatal("gave way with none open ahead")
	}
	ahead := engineVideo(t)
	vw.swipe.ready = map[string]*readyVideo{"v1": {pl: ahead}}
	has[pl.engine] = true
	if vw.starved(pl) {
		t.Fatal("gave way with a picture")
	}
	delete(has, pl.engine)
	pl.waitFrom = pl.lastUpdate.Add(-starveAfter / 2)
	if vw.starved(pl) {
		t.Fatal("gave way too soon")
	}
	pl.waitFrom = pl.lastUpdate.Add(-starveAfter)
	if !vw.starved(pl) || !ahead.closed || !pl.closed || vw.cancel == nil {
		t.Fatalf("kept: ahead closed %v, its own closed %v", ahead.closed, pl.closed)
	}
	if n, behind, _ := vw.app.swipeReach(); n != readyAhead || behind != readyBehind {
		t.Fatalf("still reaches %d on, %d back", n, behind)
	}
}
