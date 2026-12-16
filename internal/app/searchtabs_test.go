package app

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// filterVOD is a platform's videos whose filtered search notes what it was
// asked.
type filterVOD struct {
	vod.Provider
	asked *[]vod.SearchFilter
}

func (p filterVOD) SearchFiltered(_ context.Context, _ string, f vod.SearchFilter, _ string) (vod.Page, error) {
	*p.asked = append(*p.asked, f)
	return vod.Page{Videos: []vod.Video{{ID: "f"}}}, nil
}
func (p filterVOD) SearchSorts() []vod.SearchOption {
	return []vod.SearchOption{{ID: "", Name: "综合排序"}, {ID: "new", Name: "最新发布"}}
}
func (p filterVOD) SearchDurations() []vod.SearchOption {
	return []vod.SearchOption{{ID: "", Name: "全部时长"}, {ID: "s", Name: "很短"}}
}

func searchApp(t *testing.T) *App {
	a := linkApp()
	a.sites = map[string]*siteState{}
	a.searchLog = loadSearchLog("")
	for _, p := range a.platforms {
		if p.vod != nil {
			p.vod.aids.hot, p.vod.aids.hotAt = []vod.HotWord{{Word: "热"}}, time.Now()
		}
	}
	return a
}

func TestSearchTabs(t *testing.T) {
	a := searchApp(t)
	var got []string
	for _, p := range a.platforms {
		var names []string
		for _, tab := range searchTabs(p) {
			names = append(names, searchTabNames[tab])
		}
		got = append(got, fmt.Sprint(p.id, names))
	}
	want := "[huya[] bilibili[综合 视频 番剧影视 直播 用户] douyin[综合 视频 直播 用户]]"
	if fmt.Sprint(got) != want {
		t.Fatalf("tabs = %v, want %v", got, want)
	}
}

// A tab carries the query over between the rooms' search and the videos'.
func TestChooseTab(t *testing.T) {
	a := searchApp(t)
	bili := a.platforms[1]
	a.searchNow(bili, false, "lol")
	if searchTabOf(bili) != tabAll {
		t.Fatalf("a search opens on %v, not 综合", searchTabOf(bili))
	}
	a.chooseTab(bili, tabLive)
	if !bili.liveSearch || a.state(bili.live).searched != "lol" || searchTabOf(bili) != tabLive {
		t.Fatalf("直播: live %v, searched %q", bili.liveSearch, a.state(bili.live).searched)
	}
	a.searchNow(bili, true, "lpl")
	a.chooseTab(bili, tabUsers)
	if bili.liveSearch || bili.vod.searched != "lpl" || searchTabOf(bili) != tabUsers {
		t.Fatalf("用户: live %v, searched %q, tab %v", bili.liveSearch, bili.vod.searched, searchTabOf(bili))
	}
	if bili.page != bili.pageCount() {
		t.Fatal("choosing a tab left 搜索")
	}
}

// 视频 under the default filter is the search's own list; under another,
// a list of its own, kept, asking the platform with the filter.
func TestVideoTabFilter(t *testing.T) {
	a := searchApp(t)
	bili := a.platforms[1]
	var asked []vod.SearchFilter
	bili.vod.p = filterVOD{bili.vod.p, &asked}
	a.searchNow(bili, false, "lol")
	st := bili.vod
	if st.videoTabList() != st.search {
		t.Fatal("the default filter's list is not the search's")
	}
	st.filter = vod.SearchFilter{Sort: "new"}
	l := st.videoTabList()
	if l == st.search || st.videoTabList() != l {
		t.Fatal("a filter's list is the search's, or not kept")
	}
	if pg, _ := l.fetch(context.Background(), ""); len(pg.Videos) != 1 || fmt.Sprint(asked) != "[{new }]" {
		t.Fatalf("filtered search asked %v", asked)
	}
	a.searchNow(bili, false, "lol")
	if st.found["lol"] != nil {
		t.Fatal("searching again kept what the tabs found")
	}
}

// 综合 lays out the platform's cards in its order — an uploader over a row
// of their videos, seasons two to a row, rooms a row — then the videos
// under a heading.
func TestAllRows(t *testing.T) {
	user := vod.Top{User: &vod.TopUser{User: vod.User{Author: vod.Author{ID: "u"}}, Videos: []vod.Video{{ID: "a"}}}}
	season := vod.Top{Season: &vod.TopSeason{Video: vod.Video{ID: "s"}}}
	room := vod.Top{Room: &vod.Video{LiveRoom: "r"}}
	show := func(rows []allRow) string {
		names := []string{"user", "uservideos", "seasons", "rooms", "head", "videos"}
		var out []string
		for _, r := range rows {
			if r.kind == rowVideos {
				out = append(out, fmt.Sprint("videos@", r.from))
				continue
			}
			out = append(out, fmt.Sprint(names[r.kind], "@", r.top, "x", r.n))
		}
		return fmt.Sprint(out)
	}
	got := show(allRows([]vod.Top{season, season, season, user, room, room}, 2, 4, 5))
	want := "[seasons@0x2 seasons@2x1 user@3x1 uservideos@3x1 rooms@4x2 head@0x0 videos@0 videos@4]"
	if got != want {
		t.Errorf("rows = %s, want %s", got, want)
	}
	if got := show(allRows(nil, 2, 4, 3)); got != "[videos@0]" {
		t.Errorf("nothing atop: rows = %s", got)
	}
}

// settledTop is 综合's cards for f as if they had come in.
func settledTop(a *App, l *topList, tops []vod.Top) {
	l.started = true
	l.items = tops
	l.videos = map[string]*videoList{}
	l.seasons = newVideoList(nil)
	for _, t := range tops {
		if t.User != nil {
			vl := topUserVideos(t.User, nil)
			vl.started = true // their page read already: nothing goes out
			l.videos[t.User.ID] = vl
		}
		if t.Season != nil {
			l.seasons.items = append(l.seasons.items, t.Season.Video)
		}
	}
}

func searchPageTester(a *App, p *platform, h int) *ui.Tester {
	return ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Column(c).Fill().Background(c.Theme().Background).Children(func() { a.searchPage(c, p) })
	}, 1180, h)
}

// 综合 shows what Bilibili puts atop — its seasons, an uploader with their
// videos — then the videos; an account merely named the query is not
// put atop. 用户 lists all the accounts; 视频 filters.
func TestSearchAllPage(t *testing.T) {
	a := searchApp(t)
	bili := a.platforms[1]
	a.searchNow(bili, false, "洛基")
	st := bili.vod
	st.query, st.aids.sugAsked = "洛基", "洛基" // 联想 asked already: none goes out
	st.search.items, st.search.started = []vod.Video{{ID: "v1", Title: "第一个视频"}, {ID: "uv1", Title: "UP的视频"}, {ID: "v2", Title: "第二个视频"}}, true
	f := st.foundOf("洛基")
	f.users.items, f.users.started = []vod.User{{Author: vod.Author{ID: "1", Name: "洛基"}, Followers: 44}}, true
	settledTop(a, st.topOf("洛基", f), []vod.Top{
		{Season: &vod.TopSeason{Video: vod.Video{ID: "ss2", Title: "洛基 第二季", Reason: "全6集", PubText: "大会员"}, Kind: "电视剧", Styles: "科幻/奇幻", Aired: "2023-10-05", Desc: "时间的秘密"}},
		{Season: &vod.TopSeason{Video: vod.Video{ID: "ss1", Title: "洛基 第一季", Score: "9.9"}, Kind: "电视剧", Raters: 2660}},
		{User: &vod.TopUser{User: vod.User{Author: vod.Author{ID: "up", Name: "漫威UP"}, Followers: 3_990_000, Videos: 520}, Note: "知名UP主",
			Videos: []vod.Video{{ID: "uv1", Title: "UP的视频"}}}},
	})
	tt := searchPageTester(a, bili, 1100)
	for range 3 {
		tt.Frame()
		tt.Advance(100 * time.Millisecond)
	}
	shotTo(t, tt, "search-all.png")
	y := float32(-1)
	for _, s := range []string{"洛基 第二季", "漫威UP", "UP的视频", "第一个视频"} {
		r, ok := tt.Find(s)
		if !ok {
			t.Fatalf("%q not found among %q", s, tt.Texts())
		}
		if r.Y <= y {
			t.Errorf("%q at %v, not under the one before", s, r.Y)
		}
		y = r.Y
	}
	if r1, _ := tt.Find("洛基 第一季"); r1.Y != func() float32 { r, _ := tt.Find("洛基 第二季"); return r.Y }() {
		t.Error("two seasons do not share a row")
	}
	if _, ok := tt.Find("44粉丝"); ok {
		t.Error("an account merely named the query is put atop")
	}
	if _, ok := tt.Find("399万粉丝 · 520个视频　知名UP主"); !ok {
		t.Errorf("the uploader's counts are missing: %q", tt.Texts())
	}
	n := 0
	for _, x := range tt.Texts() {
		if x == "UP的视频" {
			n++
		}
	}
	if n != 2 { // a card is named by its title, and shows it
		t.Errorf("the uploader's video shows %d times, not once", n/2)
	}
	// The uploader's head is as wide as what it says, and opens their page.
	if r, ok := tt.Find("漫威UP 的主页"); !ok || r.W > 600 {
		t.Errorf("the uploader's head spans %v", r)
	}
	if err := tt.Click("漫威UP 的主页"); err != nil {
		t.Fatal(err)
	}
	if st.author == nil || st.author.id != "up" {
		t.Fatal("the uploader's head does not open their page")
	}
	st.author = nil
	tt.Frame()

	if err := tt.Click("用户"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find("44粉丝"); searchTabOf(bili) != tabUsers || !ok {
		t.Fatalf("用户 (tab %v) does not list the accounts: %q", searchTabOf(bili), tt.Texts())
	}

	newest := newVideoList(nil) // as if 最新发布 had come in
	newest.items, newest.started = []vod.Video{{ID: "n1", Title: "最新的视频"}}, true
	f.filtered[vod.SearchFilter{Sort: "pubdate"}] = newest
	if err := tt.Click("视频"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("最新发布"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("最新的视频"); st.filter.Sort != "pubdate" || !ok {
		t.Fatalf("filter = %+v, showing %q", st.filter, tt.Texts())
	}
}

// Where Bilibili puts nothing atop, 综合 is the videos alone.
func TestSearchAllNothingAtop(t *testing.T) {
	a := searchApp(t)
	bili := a.platforms[1]
	a.searchNow(bili, false, "冷门")
	st := bili.vod
	st.query, st.aids.sugAsked = "冷门", "冷门"
	st.search.items, st.search.started = []vod.Video{{ID: "v1", Title: "唯一的视频"}}, true
	settledTop(a, st.topOf("冷门", st.foundOf("冷门")), nil)
	tt := searchPageTester(a, bili, 700)
	tt.Frame()
	if _, ok := tt.Find("唯一的视频"); !ok {
		t.Fatalf("the videos do not show: %q", tt.Texts())
	}
}

// seasonVOD searches seasons apart: Search brings them with the videos.
type seasonVOD struct{ fakeVOD }

func (seasonVOD) Search(context.Context, string, string) (vod.Page, error) {
	return vod.Page{Videos: []vod.Video{{ID: "ss"}, {ID: "v"}}}, nil
}
func (seasonVOD) SearchVideos(context.Context, string, string) (vod.Page, error) {
	return vod.Page{Videos: []vod.Video{{ID: "v"}}}, nil
}
func (seasonVOD) SearchSeasons(context.Context, string, string) (vod.Page, error) {
	return vod.Page{Videos: []vod.Video{{ID: "ss"}}}, nil
}

// Where a platform searches seasons apart, 视频 holds no seasons: they are
// 番剧影视's, as posters.
func TestSearchSeasonsApart(t *testing.T) {
	vods := []*vodState{{p: seasonVOD{fakeVOD{id: "bilibili"}}}}
	a := &App{vods: vods, sites: map[string]*siteState{}, searchLog: loadSearchLog("")}
	a.platforms = newPlatforms(nil, vods)
	p := a.platforms[0]
	a.searchNow(p, false, "k")
	vs, _ := p.vod.search.fetch(context.Background(), "")
	f := p.vod.foundOf("k")
	ss, _ := f.seasons.fetch(context.Background(), "")
	if fmt.Sprint(vs.Videos) != fmt.Sprint([]vod.Video{{ID: "v"}}) || len(ss.Videos) != 1 || ss.Videos[0].ID != "ss" || !f.seasons.poster {
		t.Fatalf("videos %+v, seasons %+v", vs.Videos, ss.Videos)
	}
}

// Searching a word again reads the rooms 直播 shows anew as well.
func TestSearchAgainLive(t *testing.T) {
	a := searchApp(t)
	bili := a.platforms[1]
	a.searchNow(bili, true, "lol")
	old := a.state(bili.live).search
	a.chooseTab(bili, tabAll)
	a.searchNow(bili, false, "lol")
	if a.state(bili.live).search == old {
		t.Fatal("直播 kept the rooms found before")
	}
}

// 综合's last row neither reads on nor hides a page that failed.
func TestSearchAllTailError(t *testing.T) {
	a := searchApp(t)
	bili := a.platforms[1]
	a.searchNow(bili, false, "Faker")
	st := bili.vod
	st.query, st.aids.sugAsked = "Faker", "Faker"
	l := st.search
	l.started, l.next, l.err = true, "2", fmt.Errorf("断网了") // the first page was all ads, the second failed
	settledTop(a, st.topOf("Faker", st.foundOf("Faker")), []vod.Top{{User: &vod.TopUser{User: vod.User{Author: vod.Author{ID: "1", Name: "某人"}}}}})
	tt := searchPageTester(a, bili, 900)
	tt.Frame() // a read would go out through a.win, nil here: a panic
	if _, ok := tt.Find("断网了"); !ok || l.loading {
		t.Fatalf("the error does not show (loading %v): %q", l.loading, tt.Texts())
	}
}

// An uploader's row atop goes on with their latest videos from their page,
// leaving out those it brought.
func TestTopUserVideos(t *testing.T) {
	u := &vod.TopUser{User: vod.User{Author: vod.Author{ID: "up"}}, Videos: []vod.Video{{ID: "a"}}}
	var asked string
	vl := topUserVideos(u, func(_ context.Context, id, _ string) (vod.Page, error) {
		asked = id
		return vod.Page{Videos: []vod.Video{{ID: "a"}, {ID: "b"}}}, nil
	})
	done := make(chan struct{})
	loadVideosOn(func(f func()) { f(); close(done) }, vl)
	<-done
	if asked != "up" || fmt.Sprint(vl.items) != fmt.Sprint([]vod.Video{{ID: "a"}, {ID: "b"}}) {
		t.Fatalf("asked %q, items %+v", asked, vl.items)
	}
}

// Leaving 搜索 and coming back, the search says the query whose results
// show, not nothing.
func TestCloseSearchKeepsQuery(t *testing.T) {
	a := searchApp(t)
	bili := a.platforms[1]
	a.cur = bili
	a.searchNow(bili, false, "徐大虾")
	bili.vod.query = "徐大" // typed, then left
	a.goBack()
	if bili.page == bili.pageCount() || bili.vod.query != "徐大虾" {
		t.Fatalf("page %d, query %q", bili.page, bili.vod.query)
	}
	a.searchNow(bili, true, "lpl")
	a.state(bili.live).query = ""
	a.goBack()
	if a.state(bili.live).query != "lpl" {
		t.Fatalf("live query %q", a.state(bili.live).query)
	}
}

// 抖音's 综合 puts atop the creator a search names, as Bilibili's does.
func TestDouyinSearchAllCreator(t *testing.T) {
	a := searchApp(t)
	dy := a.platforms[2]
	a.searchNow(dy, false, "徐大虾咯")
	st := dy.vod
	st.query, st.aids.sugAsked = "徐大虾咯", "徐大虾咯"
	st.search.items, st.search.started = []vod.Video{{ID: "v1", Title: "别人的视频"}}, true
	top := st.topOf("徐大虾咯", st.foundOf("徐大虾咯"))
	if top == nil {
		t.Fatal("抖音 has no 综合")
	}
	settledTop(a, top, []vod.Top{{User: &vod.TopUser{User: vod.User{Author: vod.Author{ID: "sec", Name: "徐大虾咯"}, Followers: 170012, Videos: 26}, Note: "美食博主",
		Videos: []vod.Video{{ID: "u1", Title: "博主的作品"}}}}})
	tt := searchPageTester(a, dy, 900)
	tt.Frame()
	y := float32(-1)
	for _, s := range []string{"徐大虾咯 的主页", "博主的作品", "别人的视频"} {
		r, ok := tt.Find(s)
		if !ok || r.Y <= y {
			t.Fatalf("%q at %v (found %v), not under the one before: %q", s, r, ok, tt.Texts())
		}
		y = r.Y
	}
}
