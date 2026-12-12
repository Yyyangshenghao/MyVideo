package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

type picVOD struct{ vod.Provider }

func (picVOD) ID() string   { return "bilibili" }
func (picVOD) Name() string { return "哔哩哔哩" }

// pngServer serves a square of c at every path.
func pngServer(t *testing.T, c color.Color) *httptest.Server {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(b.Bytes())
	}))
	t.Cleanup(s.Close)
	return s
}

// A comment's emoji show as pictures in its words, and a click on one, or
// on a picture it carries, opens it in the viewer, which Esc closes.
func TestCommentEmotesAndPictures(t *testing.T) {
	srv := pngServer(t, color.RGBA{250, 200, 40, 255})
	v := vod.Video{ID: "1", Title: "视频"}
	vw := &videoWindow{app: &App{}, st: &vodState{p: picVOD{}}, key: "k", video: v, detail: &vod.Detail{Video: v}, sidebar: true, side: 2}
	cl := &vw.comments
	cl.target, cl.started = vw.target(), true
	cl.items = []vod.Comment{{ID: "a", Author: vod.Author{Name: "甲"}, Content: "[doge][doge]哈哈哈太好笑了",
		Emotes:   map[string]string{"[doge]": srv.URL + "/doge.png"},
		Pictures: []vod.Picture{{Thumb: srv.URL + "/t1.png", Full: srv.URL + "/f1.png"}, {Thumb: srv.URL + "/t2.png"}}}}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Fill().Background(colSidebar).AlignItems(ui.Stretch).Children(func() {
			ui.Box(c).Grow(1)
			vw.side_(c)
		})
		vw.picViewerView(c)
	}, 1100, 700)
	settle := func() {
		for range 20 {
			tt.Frame()
			tt.Advance(100 * time.Millisecond)
			time.Sleep(10 * time.Millisecond)
		}
	}
	settle()
	shotTo(t, tt, "comment-emotes.png")
	// The first emoji sits at the start of the words.
	words, ok := tt.Find("[doge][doge]哈哈哈太好笑了") // its label: the words as written
	if !ok {
		t.Fatalf("no words; texts %q", tt.Texts())
	}
	tt.ClickAt(words.X+cmText*0.6, words.Y+words.H/2)
	settle()
	if !vw.viewer.open || len(vw.viewer.pics) != 1 || vw.viewer.pics[0].Thumb != srv.URL+"/doge.png" {
		t.Fatalf("clicking the emoji: viewer %+v", vw.viewer)
	}
	shotTo(t, tt, "emote-viewer.png")
	tt.Key(0, ui.KeyEscape)
	settle()
	if vw.viewer.open {
		t.Fatal("Esc left the viewer open")
	}
	if err := tt.Click("查看评论图片"); err != nil {
		t.Fatal(err)
	}
	settle()
	if !vw.viewer.open || len(vw.viewer.pics) != 2 || vw.viewer.at != 0 {
		t.Fatalf("clicking the picture: viewer %+v", vw.viewer)
	}
	if err := tt.Click("下一张（→）"); err != nil {
		t.Fatal(err)
	}
	settle()
	if vw.viewer.at != 1 {
		t.Fatalf("下一张: at %d", vw.viewer.at)
	}
	shotTo(t, tt, "picture-viewer.png")
}

// shotTo saves what tt shows to $MYVIDEO_SHOTS/name, when it is set.
func shotTo(t *testing.T, tt *ui.Tester, name string) {
	dir := os.Getenv("MYVIDEO_SHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(dir + "/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, tt.Image())
}

// A comment's search words and the word suggested atop the comments show
// with a 🔍, and a click searches them on the window's platform.
func TestCommentSearchWords(t *testing.T) {
	a := testApp(t)
	a.searchLog = loadSearchLog(t.TempDir() + "/searches.json")
	st := a.vods[0] // bilibili
	v := vod.Video{ID: "1", Title: "视频"}
	vw := &videoWindow{app: a, st: st, key: "k", video: v, detail: &vod.Detail{Video: v}, sidebar: true, side: 2}
	cl := &vw.comments
	cl.target, cl.started, cl.searchAsked = vw.target(), true, true
	cl.searchHint, cl.searchWord = "大家都在搜", "贵阳美食"
	cl.items = []vod.Comment{{ID: "a", Author: vod.Author{Name: "甲"}, Content: "我去过青岩古镇，很好玩",
		Searches: []vod.SearchWord{{Text: "青岩古镇", Query: "青岩古镇攻略"}}}}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Fill().Background(colSidebar).AlignItems(ui.Stretch).Children(func() {
			ui.Box(c).Grow(1)
			vw.side_(c)
		})
	}, 1100, 700)
	for range 5 {
		tt.Frame()
		tt.Advance(200 * time.Millisecond)
	}
	shotTo(t, tt, "comment-search.png")
	if err := tt.Click("搜索 青岩古镇攻略"); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	tt.Frame()
	if st.searched != "青岩古镇攻略" || a.cur.vod != st {
		t.Fatalf("clicking the word searched %q on %s", st.searched, a.cur.id)
	}
	if err := tt.Click("大家都在搜：贵阳美食"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if st.searched != "贵阳美食" {
		t.Fatalf("clicking 大家都在搜 searched %q", st.searched)
	}
}
