package app

import (
	"context"
	"path/filepath"
	"testing"

	"myvideo/internal/site"
	"myvideo/internal/vod"
)

type fakeSite struct {
	site.Site
	id, name string
}

func (s fakeSite) ID() string   { return s.id }
func (s fakeSite) Name() string { return s.name }

type fakeVOD struct {
	vod.Provider
	id string
}

func (p fakeVOD) ID() string   { return p.id }
func (p fakeVOD) Name() string { return p.id }
func (p fakeVOD) Feeds() []vod.Feed {
	return []vod.Feed{{ID: "rec", Name: "推荐"}, {ID: "hot", Name: "热门"}}
}

func testApp(t *testing.T) *App {
	live := []site.Site{fakeSite{id: "huya", name: "虎牙"}, fakeSite{id: "bilibili", name: "哔哩哔哩"}}
	vods := []*vodState{{p: fakeVOD{id: "bilibili"}}, {p: fakeVOD{id: "solo"}}}
	a := &App{vods: vods, prefsFile: filepath.Join(t.TempDir(), "settings.json")}
	a.platforms = newPlatforms(live, vods)
	return a
}

func TestPlatformsGroupLiveAndVideos(t *testing.T) {
	a := testApp(t)
	if len(a.platforms) != 3 {
		t.Fatalf("platforms = %d, want 3", len(a.platforms))
	}
	bili := a.platforms[1]
	if bili.live == nil || bili.vod == nil || bili.abilities() != "直播 · 视频" {
		t.Fatalf("bilibili = %+v", bili)
	}
	if got := bili.pageNames(); len(got) != 5 || got[2] != "直播" || got[4] != "搜索" {
		t.Fatalf("pages = %v", got)
	}
	if bili.onLive() {
		t.Fatal("bilibili's first page is a feed of videos")
	}
	bili.page = 2
	if !bili.onLive() {
		t.Fatal("page 直播 shows live rooms")
	}
	if huya := a.platforms[0]; !huya.onLive() || huya.pageNames()[0] != "推荐" {
		t.Fatalf("huya = %+v", huya)
	}
	if solo := a.platforms[2]; solo.live != nil || solo.abilities() != "视频" {
		t.Fatalf("solo = %+v", solo)
	}
}

func TestPlatformsKeepOneAndPersist(t *testing.T) {
	a := testApp(t)
	a.applyPrefs(prefs{Platform: "bilibili"})
	if a.cur.id != "bilibili" {
		t.Fatalf("cur = %s", a.cur.id)
	}
	a.setEnabled(a.platforms[1], false)
	if a.cur.id != "huya" {
		t.Fatalf("turning off the one showing shows the first left, got %s", a.cur.id)
	}
	a.setEnabled(a.platforms[2], false)
	a.setEnabled(a.platforms[0], false) // the last one on stays
	if a.platforms[0].off {
		t.Fatal("the last platform on was turned off")
	}

	b := testApp(t)
	b.prefsFile = a.prefsFile
	b.applyPrefs(loadPrefs(a.prefsFile))
	if !b.platforms[1].off || !b.platforms[2].off || b.cur.id != "huya" {
		t.Fatalf("reloaded = %+v %+v cur %s", b.platforms[1], b.platforms[2], b.cur.id)
	}

	c := testApp(t)
	c.applyPrefs(prefs{Disabled: []string{"huya", "bilibili", "solo"}})
	if len(c.shownPlatforms()) != 1 || c.cur != c.platforms[0] {
		t.Fatal("with every platform off, the first comes back")
	}
}

func TestPlatformsStartOnlyWhenWanted(t *testing.T) {
	a := testApp(t)
	a.applyPrefs(prefs{Disabled: []string{"solo"}})
	solo := a.platforms[2]
	starts := 0
	solo.start = func() { starts++ }

	for _, p := range a.platforms { // as Run does once the window shows
		if !p.off {
			a.wake(p)
		}
	}
	if starts != 0 {
		t.Fatal("a platform turned off started")
	}
	a.setEnabled(solo, true)
	a.switchTo(solo)
	a.loginTo(solo)
	if starts != 1 {
		t.Fatalf("starts = %d, want 1", starts)
	}
}

type followSite struct{ fakeSite }

func (followSite) Followed(context.Context, int) (site.RoomPage, error) { return site.RoomPage{}, nil }

type historySite struct{ followSite }

func (historySite) History(context.Context, int) (site.RoomPage, error) { return site.RoomPage{}, nil }

func TestHistoryPage(t *testing.T) {
	p := &platform{id: "huya", live: historySite{followSite{fakeSite{id: "huya"}}}}
	if got := p.pageNames(); len(got) != 5 || got[1] != "关注" || got[2] != "历史" || p.historyPage() != 2 || p.pageCount() != 4 {
		t.Fatalf("pages = %v, history at %d", got, p.historyPage())
	}
	if (&platform{live: followSite{fakeSite{id: "b"}}}).historyPage() != -1 {
		t.Fatal("a site without history has no 历史")
	}
}

func TestFollowPage(t *testing.T) {
	solo := &platform{id: "huya", live: followSite{fakeSite{id: "huya"}}}
	if got := solo.pageNames(); len(got) != 4 || got[1] != "关注" || solo.followPage() != 1 || solo.pageCount() != 3 {
		t.Fatalf("huya pages = %v, follow at %d", got, solo.followPage())
	}
	both := &platform{id: "x", live: followSite{fakeSite{id: "x"}}, vod: &vodState{p: fakeVOD{id: "x"}}}
	if got := both.pageNames(); len(got) != 6 || got[3] != "直播关注" || both.followPage() != 3 {
		t.Fatalf("pages = %v, follow at %d", got, both.followPage())
	}
	both.page = 3
	if !both.onLive() {
		t.Fatal("关注 shows live rooms")
	}
	lent := &platform{id: "y", live: fakeSite{id: "y"}, vod: &vodState{p: followVOD{fakeVOD{id: "y"}}}}
	if lent.followPage() != 3 {
		t.Fatalf("follows of the videos' account: at %d", lent.followPage())
	}
	if plain := (&platform{live: fakeSite{id: "b"}}); plain.followPage() != -1 || plain.pageCount() != 2 {
		t.Fatal("a site without follows has no 关注")
	}
}

type followVOD struct{ fakeVOD }

func (followVOD) Followed(context.Context, int) (site.RoomPage, error) { return site.RoomPage{}, nil }

type groupedVOD struct{ fakeVOD }

func (groupedVOD) Feeds() []vod.Feed {
	return []vod.Feed{
		{ID: "rec", Name: "推荐", Group: "视频"},
		{ID: "later", Name: "稍后再看", Group: "我的", NeedsLogin: true},
		{ID: "dyn", Name: "动态", Group: "视频", NeedsLogin: true},
		{ID: "anime", Name: "番剧", Group: "影视"},
	}
}

func TestPageGroups(t *testing.T) {
	ps := newPlatforms([]site.Site{fakeSite{id: "bilibili", name: "哔哩哔哩"}}, []*vodState{{p: groupedVOD{fakeVOD{id: "bilibili"}}}})
	gs := ps[0].pageGroups()
	var got []string
	for _, g := range gs {
		got = append(got, g.name)
	}
	if len(gs) != 5 || got[0] != "视频" || got[1] != "影视" || got[2] != "直播" || got[3] != "我的" || got[4] != "搜索" {
		t.Fatalf("groups = %v", got)
	}
	if v := gs[0]; len(v.pages) != 2 || v.pages[0] != 0 || v.pages[1] != 2 {
		t.Fatalf("视频 = %+v", v)
	}
	if l := gs[2]; l.pages[0] != 4 || l.labels[0] != "推荐" || l.pages[len(l.pages)-1] != ps[0].pageCount()-1 {
		t.Fatalf("直播 = %+v", l)
	}
	if s := gs[4]; len(s.pages) != 1 || s.pages[0] != ps[0].pageCount() {
		t.Fatalf("搜索 = %+v", s)
	}
	if testApp(t).platforms[1].pageGroups() != nil {
		t.Fatal("feeds without groups show in one row")
	}
}
