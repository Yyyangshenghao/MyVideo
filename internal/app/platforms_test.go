package app

import (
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
	if got := bili.pageNames(); len(got) != 4 || got[2] != "直播" {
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
