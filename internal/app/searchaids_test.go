package app

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

func TestSuggestions(t *testing.T) {
	got := suggestions([]string{" 猫 ", "猫咪", "", "猫咪", "猫粮"}, "猫")
	if fmt.Sprint(got) != "[猫咪 猫粮]" {
		t.Fatalf("suggestions = %v", got)
	}
}

// With nothing searched, even with queries kept from before, a platform
// with 热搜 shows what is watched there and its 热搜; its chip goes back
// to it from a query, the queries kept, and a word of it searches.
func TestHotBoard(t *testing.T) {
	a := linkApp()
	a.sites = map[string]*siteState{}
	a.searchLog = loadSearchLog("")
	a.searchLog.note("douyin/video", "上次的词") // as searches.json keeps it over a restart
	dy := a.platforms[2]
	if dy.vod.p.ID() != "douyin" {
		t.Fatalf("platform 2 is %s", dy.vod.p.ID())
	}
	dy.vod.p = quietSearch{dy.vod.p}
	dy.showSearch(false)
	ax := &dy.vod.aids
	ax.hot, ax.hotAt = []vod.HotWord{{Word: "置顶的词"}, {Word: "第一", Heat: 12_340_000}, {Word: "第二", Heat: 9_870_000},
		{Word: "第三", Heat: 5_000_000}, {Word: "第四个热搜词稍微长一点", Heat: 800_000}, {Word: "第五", Heat: 12000}}, time.Now()

	if i, ok := discoverFeed(dy.vod); ok { // as if it had come in
		l := discoverList(dy.vod, dy.vod.p.Feeds()[i])
		pg, _ := dy.vod.p.Feed(context.Background(), "x", "")
		l.items, l.started = pg.Videos, true
	}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Column(c).Fill().Background(c.Theme().Background).Children(func() { a.searchPage(c, dy) })
	}, 1100, 560)
	for range 4 {
		tt.Frame()
		tt.Advance(100 * time.Millisecond)
	}
	shotTo(t, tt, "hot-board.png")
	if dy.vod.searched != "" {
		t.Fatalf("搜索 opened %q after a restart, not 热搜", dy.vod.searched)
	}
	if err := tt.Click("第一"); err != nil {
		t.Fatal("热搜 not shown: ", err)
	}
	tt.Frame()
	if dy.vod.searched != "第一" || fmt.Sprint(a.searchLog.list("douyin/video")) != "[第一 上次的词]" {
		t.Fatalf("clicking 第一 searched %q", dy.vod.searched)
	}
	a.leaveSearch(dy, false)
	if dy.vod.searched != "" || len(a.searchLog.list("douyin/video")) != 2 {
		t.Fatal("热搜 chip lost the queries or kept the search")
	}
	tt.Frame()
	tt.Frame()
	if dy.vod.searched != "" {
		t.Fatal("搜索 went back to the last query after 热搜 was chosen")
	}

	// 热词提示: Enter in the empty search searches the word it shows.
	dy.vod.query = ""
	tt.Frame()
	want := hintAt(ax.hot, time.Now().UnixNano()/int64(hintEvery))
	if err := tt.Click("搜索抖音"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if dy.vod.searched != want {
		t.Fatalf("Enter in the empty search searched %q, want the hint %q", dy.vod.searched, want)
	}
}

// quietSearch is a provider whose search finds nothing, off the network.
type quietSearch struct{ vod.Provider }

func (quietSearch) Search(context.Context, string, string) (vod.Page, error) { return vod.Page{}, nil }

func (quietSearch) HotSearch(context.Context) ([]vod.HotWord, error) { return nil, nil }

func (quietSearch) Feed(_ context.Context, id, cursor string) (vod.Page, error) {
	var vs []vod.Video
	for i := range 8 {
		vs = append(vs, vod.Video{ID: fmt.Sprint(id, i), Title: fmt.Sprintf("大家都在看的第 %d 个视频", i+1),
			Author: vod.Author{Name: "作者"}, Views: 123456, Duration: 3 * time.Minute})
	}
	return vod.Page{Videos: vs}, nil
}

func TestHintAt(t *testing.T) {
	var hs []vod.HotWord
	for i := range 12 {
		hs = append(hs, vod.HotWord{Word: fmt.Sprint(i)})
	}
	if hintAt(hs, 3) != "3" || hintAt(hs, 11) != "1" || hintAt(hs[:2], 3) != "1" {
		t.Fatal("hintAt goes round the wrong words")
	}
}

func TestSuggestItems(t *testing.T) {
	items, kept := suggestItems("猫", []string{"猫咪", "狗", "黑猫", "猫"}, []string{"猫咪", "猫粮"})
	if fmt.Sprint(items, kept) != "[猫咪 黑猫 猫粮] 2" {
		t.Fatalf("suggestItems = %v %d", items, kept)
	}
}

// While a query is typed, 联想 drops under the search: the queries kept
// that hold it, then the platform's; ↓ and Enter search the one chosen.
func TestSuggestDrop(t *testing.T) {
	a := linkApp()
	a.sites = map[string]*siteState{}
	a.searchLog = loadSearchLog("")
	a.searchLog.note("douyin/video", "猫咪日常")
	dy := a.platforms[2]
	dy.vod.p = quietSearch{dy.vod.p}
	dy.showSearch(false)
	ax := &dy.vod.aids
	ax.hot, ax.hotAt = []vod.HotWord{{Word: "热"}}, time.Now()
	ax.sugAsked, ax.sugFor, ax.sugs = "猫", "猫", []string{"猫粮推荐", "猫咪日常"} // as if it had come in

	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Column(c).Fill().Background(c.Theme().Background).Children(func() { a.searchPage(c, dy) })
	}, 1100, 560)
	tt.Frame()
	if err := tt.Click("搜索抖音"); err != nil {
		t.Fatal(err)
	}
	tt.Type("猫")
	for range 3 {
		tt.Frame()
		tt.Advance(100 * time.Millisecond)
	}
	shotTo(t, tt, "suggest-drop.png")
	if _, ok := tt.Find("联想 猫粮推荐"); !ok {
		t.Fatalf("no 联想 while typing %q", dy.vod.query)
	}
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if dy.vod.searched != "猫粮推荐" {
		t.Fatalf("↓↓ Enter searched %q, want 猫粮推荐", dy.vod.searched)
	}

	// A click on one, which takes the focus off the search, searches it.
	if err := tt.Click("搜索抖音"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Key(0, ui.KeyBackspace)
	tt.Key(0, ui.KeyBackspace)
	tt.Key(0, ui.KeyBackspace)
	tt.Type("猫")
	tt.Frame()
	tt.Frame()
	if err := tt.Click("联想 猫咪日常"); err != nil {
		t.Fatalf("no 联想 after typing %q again: %v", dy.vod.query, err)
	}
	tt.Frame()
	if dy.vod.searched != "猫咪日常" {
		t.Fatalf("clicking 猫咪日常 searched %q", dy.vod.searched)
	}
	ax.sugAsked, ax.sugFor, ax.sugs = "猫咪日常", "猫咪日常", []string{"猫咪日常vlog"}
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("联想 猫咪日常vlog"); ok {
		t.Fatal("联想 shows again for what was just searched")
	}

	// A click elsewhere takes the focus off the search and 联想 with it,
	// for good: the list going must not hand the focus back.
	if err := tt.Click("搜索抖音"); err != nil {
		t.Fatal(err)
	}
	tt.Type("v")
	ax.sugAsked, ax.sugFor, ax.sugs = "猫咪日常v", "猫咪日常v", []string{"猫咪日常vlog"}
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("联想 猫咪日常vlog"); !ok {
		t.Fatalf("no 联想 while typing %q", dy.vod.query)
	}
	tt.ClickAt(500, 500)
	for range 3 {
		tt.Frame()
	}
	if _, ok := tt.Find("联想 猫咪日常vlog"); ok || tt.Focused("搜索抖音") {
		t.Fatalf("联想 shown %v, search focused %v after a click elsewhere", ok, tt.Focused("搜索抖音"))
	}
}

// 搜索's past queries drop from its search while it is empty and has the
// focus, not as chips over the page: none shows over what a query found.
// From the list, a click searches one, its × forgets it where it is, and
// 清空 forgets them all. Emptied, by its × or Esc, the search goes back to
// 热搜 and what is watched, the queries kept.
func TestSearchHistoryDrop(t *testing.T) {
	a := linkApp()
	a.sites = map[string]*siteState{}
	a.searchLog = loadSearchLog("")
	bl := a.platforms[1]
	a.cur = bl
	bl.vod.p = quietSearch{bl.vod.p}
	bl.showSearch(false)
	bl.vod.aids.hot, bl.vod.aids.hotAt = []vod.HotWord{{Word: "热", Heat: 1}}, time.Now()
	key := searchKey(bl, false)
	for _, q := range []string{"原神", "英雄联盟", "猫"} {
		a.searchLog.note(key, q)
	}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		a.view(c)
	}, 1100, 700)
	settle := func() {
		for range 3 {
			tt.Frame()
			tt.Advance(time.Second)
		}
		tt.Frame()
	}
	settle()
	if _, ok := tt.Find("联想 原神"); ok {
		t.Fatal("the past queries show with the search not focused")
	}

	a.searchFocus = true
	settle()
	if _, ok := tt.Find("联想 原神"); !ok {
		t.Fatalf("the empty search, focused, drops no past queries: %q", tt.Texts())
	}
	if err := tt.Click("删除搜索记录 英雄联盟"); err != nil {
		t.Fatal(err)
	}
	settle()
	if fmt.Sprint(a.searchLog.list(key)) != "[猫 原神]" || bl.vod.searched != "" {
		t.Fatalf("× on 英雄联盟: kept %v, searched %q", a.searchLog.list(key), bl.vod.searched)
	}
	if err := tt.Click("联想 原神"); err != nil {
		t.Fatal(err)
	}
	settle()
	if bl.vod.searched != "原神" {
		t.Fatalf("a click on 原神 searched %q", bl.vod.searched)
	}
	if _, ok := tt.Find("搜索 猫"); ok {
		t.Fatal("past queries show as chips over what 原神 found")
	}

	bl.vod.query = "" // its ×
	settle()
	if bl.vod.searched != "" || !tt.HasText("大家都在看") || len(a.searchLog.list(key)) != 2 {
		t.Fatalf("emptied: searched %q, kept %v", bl.vod.searched, a.searchLog.list(key))
	}

	a.searchNow(bl, false, "猫")
	settle()
	tt.ClickAt(900, 650) // off the search: Esc is the window's, not the field's
	settle()
	tt.Key(0, ui.KeyEscape)
	settle()
	if bl.vod.searched != "" || bl.vod.query != "" {
		t.Fatalf("Esc over what 猫 found: searched %q, query %q", bl.vod.searched, bl.vod.query)
	}

	a.searchFocus = true
	settle()
	if err := tt.Click("清空搜索记录"); err != nil {
		t.Fatal(err)
	}
	settle()
	if a.searchLog.list(key) != nil {
		t.Fatalf("清空 kept %v", a.searchLog.list(key))
	}
}
