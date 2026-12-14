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
