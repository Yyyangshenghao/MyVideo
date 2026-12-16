package app

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/media"
	"myvideo/internal/vod"
)

// fakeMusic is a post's music, noting what is done to it.
type fakeMusic struct {
	playing, muted, closed bool
	volume                 float64
}

func (m *fakeMusic) Play()               { m.playing = true }
func (m *fakeMusic) Pause()              { m.playing = false }
func (m *fakeMusic) SetMuted(on bool)    { m.muted = on }
func (m *fakeMusic) SetVolume(v float64) { m.volume = v }
func (m *fakeMusic) Close()              { m.closed = true }

func testAlbum(n int) *vod.Album {
	al := &vod.Album{}
	for range n {
		al.Pictures = append(al.Pictures, vod.Picture{})
	}
	return al
}

// albumWindow is a window showing a post of n pictures, swiping through
// it and another video when swipe, on tt's clock.
func albumWindow(t *testing.T, n int, swipe bool) (*videoWindow, *ui.Tester) {
	v := vod.Video{ID: "a1", Title: "图文", Author: vod.Author{Name: "作者"}, Pictures: n}
	vw := &videoWindow{app: &App{}, st: &vodState{p: hudVOD{id: "douyin"}}, key: "k", video: v, volume: 1, speed: 1,
		detail: &vod.Detail{Video: v, Album: testAlbum(n)}, ctx: context.Background()}
	if swipe {
		l := &videoList{}
		l.items = []vod.Video{v, {ID: "v2", LiveRoom: "9"}} // the next one opens nothing
		vw.swipe = &swipeQueue{list: l, ready: map[string]*readyVideo{}}
		vw.embed = &swipePane{} // the browser's swipe page, showing
	}
	var tt *ui.Tester
	tt = ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() { vw.stage(c) })
		vw.picViewerView(c)
	}, hudTestW, 720)
	defer func(f func() time.Time) { albumClock = f }(albumClock)
	albumClock = tt.Now
	vw.startAlbum(vw.detail.Album)
	tt.Frame()
	return vw, tt
}

// Each picture shows albumDwell, then the next; after the last a window
// of its own shows the first again.
func TestAlbumSlideshow(t *testing.T) {
	vw, tt := albumWindow(t, 3, false)
	s := vw.album
	tt.Advance(albumDwell - 100*time.Millisecond)
	tt.Frame()
	if s.idx != 0 {
		t.Fatalf("went on early, to %d", s.idx)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if s.idx != 1 {
		t.Fatalf("at %d after a dwell, want 1", s.idx)
	}
	tt.Advance(2 * albumDwell)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if s.idx != 0 {
		t.Fatalf("after the last it is at %d, want the first", s.idx)
	}
	// Paused it stays; ← → step through the pictures.
	vw.togglePlay()
	tt.Advance(3 * albumDwell)
	tt.Frame()
	if s.idx != 0 || !s.paused {
		t.Fatalf("paused, it went on to %d", s.idx)
	}
	vw.nudge(5 * time.Second)
	if s.idx != 1 {
		t.Fatalf("→ went to %d", s.idx)
	}
	vw.nudge(-5 * time.Second)
	vw.nudge(-5 * time.Second)
	if s.idx != 0 {
		t.Fatalf("← went to %d", s.idx)
	}
	if err := tt.Click("下一张（→）"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if s.idx != 1 {
		t.Fatalf("the arrow went to %d", s.idx)
	}
}

// In a swiping window, after the last picture the next video comes.
func TestAlbumSwipesOn(t *testing.T) {
	vw, tt := albumWindow(t, 2, true)
	tt.Advance(albumDwell + 100*time.Millisecond)
	tt.Frame()
	tt.Advance(albumDwell + 100*time.Millisecond)
	tt.Frame()
	if vw.swipe.idx != 1 || vw.album != nil {
		t.Fatalf("after the last picture: at %d, album %v", vw.swipe.idx, vw.album != nil)
	}
}

// The music plays with the pictures, pauses with them, takes the
// window's volume times its gain, and stops as the post goes.
func TestAlbumMusic(t *testing.T) {
	vw, _ := albumWindow(t, 2, false)
	s := vw.album
	m := &fakeMusic{}
	s.music = quieter{m, 0.5}
	vw.setSound(false, 0.8)
	if m.volume != 0.4 {
		t.Errorf("volume %v, want 0.4", m.volume)
	}
	s.music.Play()
	vw.togglePlay()
	if m.playing {
		t.Error("paused, the music plays on")
	}
	vw.togglePlay()
	if !m.playing || !vw.playing() {
		t.Error("played, the music is still")
	}
	vw.setSound(true, 0.8)
	if !m.muted {
		t.Error("muted, the music is heard")
	}
	vw.stop()
	if !m.closed || vw.album != nil {
		t.Error("the music outlived the post")
	}
}

// closingMusic is music that says when it is closed.
type closingMusic struct {
	fakeMusic
	done chan struct{}
}

func (m *closingMusic) Close() { close(m.done) }

// Music that opens as the post closes is let go of, though the window's
// update that would take it never runs (its window closed).
func TestAlbumMusicOpenedAfterClose(t *testing.T) {
	m := &closingMusic{done: make(chan struct{})}
	release := make(chan struct{})
	defer func(f func(context.Context, string, media.StreamOptions, time.Duration, time.Duration) (albumMusic, error)) {
		openMusic = f
	}(openMusic)
	openMusic = func(context.Context, string, media.StreamOptions, time.Duration, time.Duration) (albumMusic, error) {
		<-release
		return m, nil // opened all the same, as a stream past its context's check
	}
	vw := &videoWindow{app: &App{}, st: &vodState{p: hudVOD{id: "douyin"}}, key: "k", volume: 1}
	vw.startAlbum(&vod.Album{Pictures: make([]vod.Picture, 2), Music: "https://example.invalid/m.mp3"})
	vw.stop() // the window closes while the music opens
	close(release)
	select {
	case <-m.done:
	case <-time.After(2 * time.Second):
		t.Fatal("the music opened after the post closed is never let go of")
	}
}

// A press on the progress over the controls goes to the picture under it.
func TestAlbumSeekBar(t *testing.T) {
	vw, tt := albumWindow(t, 4, false)
	s := vw.album
	vw.togglePlay() // paused, the controls stay
	tt.Frame()
	r, ok := tt.Find("图片进度")
	if !ok {
		t.Fatal("no progress over the controls")
	}
	tt.ClickAt(r.X+r.W*0.8, r.Y+r.H/2)
	tt.Frame()
	if s.idx != 3 {
		t.Fatalf("a press at 80%% went to %d, want 3", s.idx)
	}
	tt.ClickAt(r.X+r.W*0.3, r.Y+r.H/2)
	tt.Frame()
	if s.idx != 1 || vw.bar.dragging {
		t.Fatalf("a press at 30%% went to %d (dragging %v), want 1", s.idx, vw.bar.dragging)
	}
}

// 查看原图 opens the pictures in the viewer, the slideshow waiting; closed,
// it goes on from the picture the viewer showed last, playing again.
func TestAlbumViewer(t *testing.T) {
	vw, tt := albumWindow(t, 3, false)
	s := vw.album
	vw.hud.poke(tt.Now())
	tt.Frame()
	if err := tt.Click("查看原图"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !vw.viewer.open || !s.paused || vw.viewer.at != 0 || len(vw.viewer.pics) != 3 {
		t.Fatalf("viewer open %v at %d of %d, slideshow paused %v", vw.viewer.open, vw.viewer.at, len(vw.viewer.pics), s.paused)
	}
	vw.viewer.step(1)
	vw.viewer.step(1)
	vw.viewer.open = false // Esc
	tt.Frame()
	if s.idx != 2 || s.paused {
		t.Fatalf("closed, the slideshow is at %d paused %v, want 2 playing", s.idx, s.paused)
	}
}

// The music's name shows in the control bar.
func TestAlbumMusicTitle(t *testing.T) {
	vw, tt := albumWindow(t, 2, false)
	vw.album.al.Music, vw.album.al.MusicTitle = "https://example.invalid/m.mp3", "海边的歌"
	vw.togglePlay()
	tt.Frame()
	if !tt.HasText("海边的歌") {
		t.Fatalf("no music name among %q", tt.Texts())
	}
}

// Stepping through the pictures flashes nothing over the picture.
func TestAlbumStepNoFlash(t *testing.T) {
	vw, _ := albumWindow(t, 3, false)
	vw.stepAlbum(1)
	if vw.album.idx != 1 || vw.bar.flash != nil {
		t.Fatalf("at %d, flash %v", vw.album.idx, vw.bar.flash != nil)
	}
}

// A drag across the picture goes to the picture it pulls in, without
// pausing as a click would; a short one, or one past the first picture,
// slides back; a press that does not move still pauses.
func TestAlbumDrag(t *testing.T) {
	vw, tt := albumWindow(t, 3, false)
	s := vw.album
	const y = 300
	drag := func(from, to float32) {
		tt.Press(from, y)
		tt.Move((from+to)/2, y)
		tt.Move(to, y)
		tt.Frame()
		tt.Release(to, y)
		tt.Frame()
		tt.Advance(albumSlideFor + 50*time.Millisecond)
		tt.Frame()
	}
	drag(700, 300) // to the left: the next
	if s.idx != 1 || s.paused {
		t.Fatalf("dragged left: at %d paused %v, want 1 playing", s.idx, s.paused)
	}
	drag(300, 600) // to the right: the one before
	if s.idx != 0 || s.paused {
		t.Fatalf("dragged right: at %d paused %v, want 0 playing", s.idx, s.paused)
	}
	drag(500, 530) // too short
	drag(300, 700) // nothing before the first
	if s.idx != 0 || s.paused || s.slide.active {
		t.Fatalf("held back: at %d paused %v sliding %v", s.idx, s.paused, s.slide.active)
	}
	tt.ClickAt(500, y)
	tt.Frame()
	if !s.paused {
		t.Fatal("a click no longer pauses")
	}
}

// A touchpad's swipe sideways steps one picture a gesture; up and down
// are left to the list.
func TestAlbumTouchpadSwipe(t *testing.T) {
	vw, tt := albumWindow(t, 4, false)
	s := vw.album
	for range 5 { // one gesture
		tt.Scroll(500, 300, 30, 2)
	}
	tt.Frame()
	if s.idx != 1 {
		t.Fatalf("one swipe went to %d, want 1", s.idx)
	}
	tt.Advance(gestureGap + 50*time.Millisecond)
	tt.Scroll(500, 300, -50, 0)
	tt.Frame()
	if s.idx != 0 {
		t.Fatalf("a swipe back went to %d, want 0", s.idx)
	}
	tt.Advance(gestureGap + 50*time.Millisecond)
	tt.Scroll(500, 300, 0, 80)
	tt.Frame()
	if s.idx != 0 {
		t.Fatalf("a scroll down stepped to %d", s.idx)
	}
}
