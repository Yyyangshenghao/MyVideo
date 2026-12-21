package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// coverServer serves Douyin's two covers of a video as squares of a color
// each: the list's crop green, the origin (Poster) red.
func coverServer(t *testing.T) (crop, origin string) {
	square := func(c color.Color) []byte {
		img := image.NewRGBA(image.Rect(0, 0, 64, 64))
		for y := range 64 {
			for x := range 64 {
				img.Set(x, y, c)
			}
		}
		var b bytes.Buffer
		png.Encode(&b, img)
		return b.Bytes()
	}
	green, red := square(color.RGBA{0, 200, 0, 255}), square(color.RGBA{250, 0, 0, 255})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		if r.URL.Path == "/origin" {
			w.Write(red)
		} else {
			w.Write(green)
		}
	}))
	t.Cleanup(s.Close)
	return s.URL + "/crop", s.URL + "/origin"
}

// centerRed waits for the covers to come in and says whether the middle
// of the view shows the Poster whole: red at full strength, not the crop's
// green, nor blurred or shaded over.
func centerRed(tt *ui.Tester, w, h int) (color.RGBA, bool) {
	var px color.RGBA
	for range 40 {
		tt.Frame()
		img := tt.Image()
		scale := float64(img.Bounds().Dx()) / float64(w)
		px = img.RGBAAt(int(float64(w)/2*scale), int(float64(h)/2*scale))
		if px.R >= 240 && px.G < 20 && px.B < 20 {
			return px, true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return px, false
}

// A swiped video coming to rest shows the same sharp cover its page
// showed scrolling in — Douyin's origin cover, at the video's proportions —
// with no spinner over it at first: it was the list's crop, blurred and
// shaded under a spinner and 正在读取视频…, then the video at another size.
func TestSwipeOpeningShowsPoster(t *testing.T) {
	crop, origin := coverServer(t)
	v := vod.Video{ID: "v1", Title: "测试", Cover: crop, Poster: origin}
	l := &videoList{}
	l.items = []vod.Video{v, {ID: "v2"}}
	vw := &videoWindow{app: &App{}, st: &vodState{p: hudVOD{id: "douyin"}}, key: "k", video: v, volume: 1, speed: 1,
		status: "正在读取视频…", swipe: &swipeQueue{list: l, ready: map[string]*readyVideo{}}}
	const w, h = 480, 800
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() { vw.stage(c) })
	}, w, h)
	if px, ok := centerRed(tt, w, h); !ok {
		t.Fatalf("the stage shows %v, not the Poster whole", px)
	}
	if tt.HasText("正在读取视频…") {
		t.Fatal("a spinner flashes over the cover at once")
	}
	tt.Advance(spinnerAfter + 100*time.Millisecond)
	tt.Frame()
	if !tt.HasText("正在读取视频…") {
		t.Fatalf("still loading after %v and nothing says so: %q", spinnerAfter, tt.Texts())
	}
	shotTo(t, tt, "swipe-opening.png")
}

// A player whose picture is not ready yet (its layer, or its first frame)
// keeps the cover over it rather than showing black.
func TestCoverStaysUntilPicture(t *testing.T) {
	crop, origin := coverServer(t)
	v := vod.Video{ID: "v1", Title: "测试", Cover: crop, Poster: origin}
	l := &videoList{}
	l.items = []vod.Video{v, {ID: "v2"}}
	pl := &streamPlayer{live: &fakeLive{dur: time.Minute}, vod: true, native: true, paused: true} // no layer in tests, nor a frame yet
	vw := &videoWindow{app: &App{}, st: &vodState{p: hudVOD{id: "douyin"}}, key: "k", video: v, volume: 1, speed: 1,
		player: pl, detail: &vod.Detail{Video: v}, swipe: &swipeQueue{list: l, ready: map[string]*readyVideo{}}}
	const w, h = 480, 800
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() { vw.stage(c) })
	}, w, h)
	if px, ok := centerRed(tt, w, h); !ok {
		t.Fatalf("before its first picture the stage shows %v, not the cover", px)
	}
	pl.bitmap = ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 16, 9))) // its first frame, black
	tt.Frame()
	if _, ok := centerRed(tt, w, h); ok {
		t.Fatal("the cover stays over the picture once it shows")
	}
}

// A swipe page scrolling in shows the Poster too, the very picture the
// stage shows once it is at rest.
func TestSwipeCoverIsPoster(t *testing.T) {
	crop, origin := coverServer(t)
	v := vod.Video{ID: "v2", Title: "下一条", Cover: crop, Poster: origin}
	const w, h = 480, 800
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Column(c).Fill().Children(func() { swipeCover(c, v, nil) })
	}, w, h)
	if px, ok := centerRed(tt, w, h); !ok {
		t.Fatalf("the page shows %v, not the Poster whole", px)
	}
	// Whole (Contain): the square cover leaves black above it in the tall
	// page, where Cover would crop it to fill.
	img := tt.Image()
	scale := float64(img.Bounds().Dx()) / float64(w)
	if px := img.RGBAAt(int(float64(w)/2*scale), int(float64(h)*0.1*scale)); px.R > 20 {
		t.Fatalf("above the cover %v: it is cropped to fill the page", px)
	}
}
