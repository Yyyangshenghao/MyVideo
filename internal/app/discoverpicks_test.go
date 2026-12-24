package app

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

func pickList(n int) *videoList {
	l := &videoList{}
	for i := range n {
		l.items = append(l.items, vod.Video{ID: fmt.Sprint("v", i), Title: fmt.Sprintf("视频%d", i)})
	}
	return l
}

func pickIDs(d *discoverPicks) map[string]bool {
	ids := map[string]bool{}
	for _, v := range d.picks {
		ids[v.ID] = true
	}
	return ids
}

// Five different videos are picked; 换一批 picks others while the list has
// enough, tops up with those shown where it has not, and shows the first.
func TestDiscoverDraw(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2)).IntN
	var d discoverPicks
	d.draw(pickList(20), rnd, time.Time{})
	first := pickIDs(&d)
	if len(d.picks) != discoverCount || len(first) != discoverCount {
		t.Fatalf("picked %d, %d different, want %d", len(d.picks), len(first), discoverCount)
	}
	d.front = 3
	d.draw(d.from, rnd, time.Time{})
	for id := range pickIDs(&d) {
		if first[id] {
			t.Errorf("换一批 picked %s again from 20", id)
		}
	}
	if d.front != 0 {
		t.Errorf("换一批 left pick %d in front", d.front)
	}
	d.draw(pickList(7), rnd, time.Time{})
	if len(pickIDs(&d)) != discoverCount {
		t.Fatalf("from 7: %d different", len(pickIDs(&d)))
	}
	d.draw(pickList(3), rnd, time.Time{})
	if len(d.picks) != 3 {
		t.Fatalf("from 3: picked %d", len(d.picks))
	}
}

// 搜索's discover page shows five of 大家都在看's eight on its stage: one
// in front, its title over it, the others beside it, the other three
// under it in 更多; a click on one beside
// puts it in front; 换一批 and a way back into 搜索 pick again.
func TestDiscoverStage(t *testing.T) {
	a := linkApp()
	a.sites = map[string]*siteState{}
	a.searchLog = loadSearchLog("")
	dy := a.platforms[2]
	dy.vod.p = quietSearch{dy.vod.p}
	dy.showSearch(false)
	dy.vod.aids.hot, dy.vod.aids.hotAt = []vod.HotWord{{Word: "热"}}, time.Now()
	i, _ := discoverFeed(dy.vod)
	l := discoverList(dy.vod, dy.vod.p.Feeds()[i])
	for j := range 8 {
		l.items = append(l.items, vod.Video{ID: fmt.Sprint("d", j), Title: fmt.Sprintf("发现%d", j), Author: vod.Author{Name: "作者"}})
	}
	l.started = true
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Column(c).Fill().Background(c.Theme().Background).Children(func() { a.searchPage(c, dy) })
	}, 1100, 640)
	settle := func() {
		for range 3 {
			tt.Frame()
			tt.Advance(time.Second)
		}
		tt.Frame()
	}
	settle()
	d := &dy.vod.discover
	shown := func() (n int) {
		names := map[string]bool{}
		for _, info := range tt.AccessAll() {
			names[info.Name] = true
		}
		for _, v := range l.items {
			if names[v.Title] {
				n++
			}
		}
		return n
	}
	if len(d.picks) != discoverCount || shown() != len(l.items) {
		t.Fatalf("%d picked, %d of 8 shown, want %d picked and the rest under them", len(d.picks), shown(), discoverCount)
	}
	if !tt.HasText(d.picks[0].Title) {
		t.Fatalf("the front's title %q not over it: %q", d.picks[0].Title, tt.Texts())
	}

	beside := d.picks[2]
	if err := tt.Click(beside.Title); err != nil {
		t.Fatal(err)
	}
	settle()
	if d.picks[d.front].ID != beside.ID || !tt.HasText(beside.Title) {
		t.Fatalf("a click on %q beside: front is %q", beside.Title, d.picks[d.front].Title)
	}

	before := pickIDs(d)
	if err := tt.Click("换一批"); err != nil {
		t.Fatal(err)
	}
	settle()
	fresh := 0
	for id := range pickIDs(d) {
		if !before[id] {
			fresh++
		}
	}
	if fresh != len(l.items)-discoverCount || d.front != 0 {
		t.Fatalf("换一批: %d new of 8, front %d", fresh, d.front)
	}

	dy.page = 0
	dy.showSearch(false)
	if d.picks != nil {
		t.Fatal("back into 搜索, the picks were kept")
	}
	settle()
	if len(d.picks) != discoverCount {
		t.Fatalf("back into 搜索: %d picked", len(d.picks))
	}
}

// redCovers serves one cover, all red, so where a cover's color goes
// shows in the window's pixels.
func redCovers(t *testing.T) string {
	img := image.NewRGBA(image.Rect(0, 0, 160, 90))
	for i := range img.Pix {
		if i%4 == 0 || i%4 == 3 {
			img.Pix[i] = 255
		}
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(b.Bytes())
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/red.png"
}

// The discover page whole, in the window, as Bilibili's (whose pages come
// in groups): what its parts line up with and where the covers' color
// goes.
//   - 搜索, of no group, has no empty row of chips over its search.
//   - Its tabs are chips, as a group's pages are.
//   - 大家都在看 and 热搜 head their columns level, and what they head
//     starts level; 热搜's card is as tall as its words.
//   - No cover's color spills past it onto the page.
//   - A pick beside the front is dimmed a little, its title over its foot.
func TestDiscoverPageLayout(t *testing.T) {
	cover := redCovers(t)
	a := linkApp()
	a.sites = map[string]*siteState{}
	a.searchLog = loadSearchLog("")
	bl := a.platforms[1]
	a.cur = bl
	bl.vod.p = quietSearch{bl.vod.p}
	bl.showSearch(false)
	bl.vod.aids.hot, bl.vod.aids.hotAt = []vod.HotWord{{Word: "甲", Heat: 3}, {Word: "乙", Heat: 2}, {Word: "丙", Heat: 1}}, time.Now()
	i, _ := discoverFeed(bl.vod)
	l := discoverList(bl.vod, bl.vod.p.Feeds()[i])
	for j := range 8 {
		l.items = append(l.items, vod.Video{ID: fmt.Sprint("d", j), Title: fmt.Sprintf("发现%d", j), Cover: cover})
	}
	l.started = true
	var bg, accent ui.Color
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		bg, accent = c.Theme().Background, accentFill(themeFor(bl.id)).rest // the browser takes the platform's accent
		a.view(c)
	}, 1280, 800)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	for range 30 { // the covers come over the network
		tt.Frame()
		time.Sleep(20 * time.Millisecond)
		tt.Advance(200 * time.Millisecond)
	}
	tt.Frame()
	img := tt.Image()
	at := func(x, y float32) color.RGBA { return img.RGBAAt(int(x), int(y)) }
	is := func(got color.RGBA, want ui.Color) bool {
		r, g, b := want.R, want.G, want.B
		near := func(a, b uint8) bool { return a+2 >= b && b+2 >= a }
		return near(got.R, r) && near(got.G, g) && near(got.B, b)
	}
	find := func(s string) ui.Rect {
		r, ok := tt.Find(s)
		if !ok {
			t.Fatalf("no %q: %q", s, tt.Texts())
		}
		return r
	}

	if f := find("搜索" + bl.name); f.Y > titleBarH+24 {
		t.Errorf("the search starts %v down, under an empty row of chips", f.Y)
	}
	if tab := find("综合"); !is(at(tab.X+4, tab.Y+tab.H/2), accent) {
		t.Errorf("搜索's tabs are not chips as the pages' are: %v at the edge of 综合, chosen", at(tab.X+4, tab.Y+tab.H/2))
	}

	head, hot := find("大家都在看"), find("热搜")
	if d := head.Y + head.H/2 - (hot.Y + hot.H/2); d < -1 || d > 1 {
		t.Errorf("大家都在看 at %v, 热搜 at %v: not level", head, hot)
	}
	d := &bl.vod.discover
	front := find(d.picks[d.front].Title)
	first, last := find("搜索 甲"), find("搜索 丙")
	cardTop := first.Y - 8
	if d := front.Y - cardTop; d < -1 || d > 1 {
		t.Errorf("the front starts at %v, 热搜's card at %v", front.Y, cardTop)
	}
	if below := at(last.X+last.W/2, last.Y+last.H+40); !is(below, bg) {
		t.Errorf("热搜's card runs on past its words: %v under them", below)
	}

	for _, p := range [][2]float32{{front.X - 12, front.Y + front.H/2}, {front.X + front.W/2, front.Y + front.H + 12}} {
		if got := at(p[0], p[1]); !is(got, bg) {
			t.Errorf("by the front at %v the page is %v: the cover's color spills onto it", p, got)
		}
	}

	if mid := at(front.X+front.W/2, front.Y+20); mid.R < 200 {
		t.Fatalf("the front's cover did not come: %v", mid)
	}
	beside := find(d.picks[(d.front+1)%len(d.picks)].Title)
	if beside.H < discoverThumbTitleH {
		t.Fatalf("a pick beside is %v tall, too short for its title at 1280 wide", beside.H)
	}
	if mid := at(beside.X+beside.W/2, beside.Y+beside.H/4); mid.R < 200 {
		t.Errorf("a pick beside is dimmed to %v: mud, not a cover", mid)
	}
	top, foot := at(beside.X+beside.W/2, beside.Y+beside.H/4), at(beside.X+4, beside.Y+beside.H-4)
	if int(foot.R)+60 > int(top.R) {
		t.Errorf("no shade at a pick's foot for its title: %v over %v", foot, top)
	}

	// The page goes on past the stage: the rest of the list, those not
	// picked, under it as the list's own cards, and the window's foot
	// reached, not left empty.
	picked := pickIDs(d)
	for _, v := range l.items {
		if picked[v.ID] {
			continue
		}
		r, ok := tt.Find(v.Title)
		if !ok || r.Y < front.Y+front.H {
			t.Fatalf("%q, not picked, is not under the stage (%v, %v): %q", v.Title, r, ok, tt.Texts())
		}
		break
	}
	if _, ok := tt.Find("更多热门"); !ok {
		t.Fatalf("no 更多热门 under the stage: %q", tt.Texts())
	}
	// Wide and short, the stage's width would make it taller than the
	// window: it stops short, that 更多 shows under it.
	tt.SetSize(1800, 700)
	for range 3 {
		tt.Frame()
		tt.Advance(200 * time.Millisecond)
	}
	front = find(d.picks[d.front].Title)
	if front.Y+front.H > 700-60 {
		t.Errorf("the stage reaches %v of 700: nothing of 更多 shows under it", front.Y+front.H)
	}
}

// A list read a few at a time (Douyin's pages are of six): 更多 reads on
// till it has its fill, and meanwhile shows full rows only, a row of
// skeletons after them, never a card alone in a row.
func TestDiscoverMoreFullRows(t *testing.T) {
	a := linkApp()
	a.sites = map[string]*siteState{}
	a.searchLog = loadSearchLog("")
	posted := make(chan func(), 16)
	a.post = func(f func()) { posted <- f }
	bl := a.platforms[1]
	a.cur = bl
	bl.vod.p = quietSearch{bl.vod.p}
	bl.showSearch(false)
	bl.vod.aids.hot, bl.vod.aids.hotAt = []vod.HotWord{{Word: "热", Heat: 1}}, time.Now()
	i, _ := discoverFeed(bl.vod)
	l := discoverList(bl.vod, bl.vod.p.Feeds()[i])
	page := func(n int) (vs []vod.Video) {
		for j := range 6 {
			vs = append(vs, vod.Video{ID: fmt.Sprint("p", n, "-", j), Title: fmt.Sprintf("第%d页%d", n, j)})
		}
		return vs
	}
	reads := 0
	l.fetch = func(_ context.Context, cursor string) (vod.Page, error) {
		reads++
		n := reads
		next := fmt.Sprint(n + 1)
		if n == 6 {
			next = ""
		}
		return vod.Page{Videos: page(n), Next: next}, nil
	}
	l.items, l.started, l.next = page(0), true, "1"
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		a.view(c)
	}, 1280, 800)
	tt.Frame()
	d := &bl.vod.discover
	var lone vod.Video
	for _, v := range l.items {
		if !pickIDs(d)[v.ID] {
			lone = v
		}
	}
	if _, ok := tt.Find(lone.Title); ok {
		t.Fatalf("%q shows alone in a row while more is read", lone.Title)
	}
	if _, ok := tt.Find("正在加载"); !ok {
		t.Fatal("no skeletons while more is read")
	}
	for range 20 {
		select {
		case f := <-posted:
			f()
		case <-time.After(2 * time.Second):
			t.Fatal("更多 read no more")
		}
		tt.Frame()
		if !l.more() || len(l.items)-discoverCount >= discoverMoreMax {
			break
		}
	}
	tt.Frame()
	if _, ok := tt.Find(lone.Title); !ok {
		t.Fatalf("%q not shown once more came", lone.Title)
	}
	if len(l.items)-discoverCount < discoverMoreMax {
		t.Fatalf("更多 stopped reading at %d", len(l.items))
	}
}

// 换一批 on a list read a few at a time, as Douyin's 精选: each time five
// not on the stage before nor showing in 更多 under it, reading the list's
// next page for them where it has too few; and what has been on the stage
// does not show again in 更多.
func TestDiscoverShuffleFresh(t *testing.T) {
	a := linkApp()
	a.sites = map[string]*siteState{}
	a.searchLog = loadSearchLog("")
	posted := make(chan func(), 64)
	a.post = func(f func()) { posted <- f }
	bl := a.platforms[1]
	a.cur = bl
	bl.vod.p = quietSearch{bl.vod.p}
	bl.showSearch(false)
	bl.vod.aids.hot, bl.vod.aids.hotAt = []vod.HotWord{{Word: "热", Heat: 1}}, time.Now()
	i, _ := discoverFeed(bl.vod)
	l := discoverList(bl.vod, bl.vod.p.Feeds()[i])
	page := func(n int) (vs []vod.Video) {
		for j := range 6 {
			vs = append(vs, vod.Video{ID: fmt.Sprint("p", n, "-", j), Title: fmt.Sprintf("第%d页%d", n, j)})
		}
		return vs
	}
	reads := 0
	l.fetch = func(_ context.Context, cursor string) (vod.Page, error) {
		reads++
		return vod.Page{Videos: page(reads), Next: "more"}, nil // as a feed of recommends, never ending
	}
	l.items, l.started, l.next = page(0), true, "more"
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		a.view(c)
	}, 1280, 800)
	settle := func() {
		for range 50 {
			tt.Frame()
			select {
			case f := <-posted:
				f()
			case <-time.After(50 * time.Millisecond):
				return
			}
		}
	}
	settle()
	d := &bl.vod.discover
	staged := map[string]bool{}
	for _, v := range d.picks {
		staged[v.ID] = true
	}
	for round := range 3 {
		below := map[string]bool{}
		for id := range d.below {
			below[id] = true
		}
		before := reads
		if err := tt.Click("换一批"); err != nil {
			t.Fatal(err)
		}
		settle()
		if len(d.picks) != discoverCount {
			t.Fatalf("round %d: %d picked", round, len(d.picks))
		}
		for _, v := range d.picks {
			if staged[v.ID] {
				t.Errorf("round %d: %s on the stage again", round, v.ID)
			}
			if below[v.ID] {
				t.Errorf("round %d: %s taken up from 更多", round, v.ID)
			}
			staged[v.ID] = true
		}
		if reads == before {
			t.Errorf("round %d: 换一批 read no page for videos not seen", round)
		}
		for id := range d.below {
			if staged[id] {
				t.Errorf("round %d: %s, been on the stage, shows in 更多", round, id)
			}
		}
	}
}
