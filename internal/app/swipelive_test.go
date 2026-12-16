package app

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// detailCounter is a platform that counts the videos read, and keeps
// what its swipe feed skips as told.
type detailCounter struct {
	fakeVOD
	details *int
	filter  *vod.FeedFilter
}

func (p detailCounter) Detail(context.Context, string) (*vod.Detail, error) {
	*p.details++
	return nil, context.Canceled
}
func (p detailCounter) SetFeedFilter(f vod.FeedFilter) { *p.filter = f }

// A room on air in a swipe list shows its card: nothing reads it as a
// video, neither as it shows nor ahead of it.
func TestLiveRoomInSwipeIsNotAVideo(t *testing.T) {
	n, f := 0, vod.FeedFilter{}
	st := &vodState{p: detailCounter{fakeVOD{id: "douyin"}, &n, &f}}
	room := vod.Video{ID: "live:7", Title: "唱歌", LiveRoom: "123"}
	l := fixedList([]vod.Video{{ID: "v1"}, room})
	vw := &videoWindow{app: &App{}, st: st, key: "k", video: room, swipe: &swipeQueue{list: l, idx: 1}, ctx: context.Background()}
	vw.load(0, 0, -1)
	if n != 0 || vw.status != "" || vw.player != nil {
		t.Fatalf("the room was read as a video: %d reads, status %q", n, vw.status)
	}
	// Playing the video before it, the room is not opened ahead.
	pl := fakePlayer(true)
	pl.paused = false
	vw.video, vw.player, vw.swipe.idx = vod.Video{ID: "v1"}, pl, 0
	vw.preloadNext()
	if len(vw.swipe.ready) != 0 {
		t.Fatalf("opened ahead: %v", vw.swipe.ready)
	}
}

// 推荐过滤 reaches the platforms as settings.json is read, skips ads and
// rooms by default, and is saved as it was read.
func TestFeedFilterSetting(t *testing.T) {
	a := testApp(t)
	n, f := 0, vod.FeedFilter{}
	a.vods[0].p = detailCounter{fakeVOD{id: "douyin"}, &n, &f}
	if !a.hasFeedFilter() {
		t.Fatal("no platform with a feed to filter")
	}
	a.applyPrefs(prefs{})
	if f != vod.DefaultFeedFilter {
		t.Fatalf("default %+v", f)
	}
	pr := prefs{LiveFeed: true, AdsFeed: true, NoAlbums: true}
	a.applyPrefs(pr)
	if want := (vod.FeedFilter{Albums: true}); f != want || a.feedFilter != want {
		t.Fatalf("the setting did not reach the platform: %+v", f)
	}
	if got := a.currentPrefs(); got.LiveFeed != pr.LiveFeed || got.AdsFeed != pr.AdsFeed || got.NoAlbums != pr.NoAlbums {
		t.Fatalf("saved %+v", got)
	}
}

// Clicking a kind in 推荐过滤 toggles whether it is skipped.
func TestFeedFilterChips(t *testing.T) {
	f := vod.DefaultFeedFilter
	changed := false
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		if feedFilterChips(c, "ff", &f) {
			changed = true
		}
	}, 400, 80)
	tt.Frame()
	if err := tt.Click("图文"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !changed || !f.Albums || !f.Ads || !f.Live {
		t.Fatalf("after 图文: %+v changed %v", f, changed)
	}
	if err := tt.Click("广告"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if f.Ads {
		t.Fatalf("after 广告: %+v", f)
	}
}

// The side panel left open as a room's card shows reads neither comments
// nor related videos by the room's ID: a video's, they are not the room's.
func TestLiveRoomSidePanelReadsNothing(t *testing.T) {
	room := vod.Video{ID: "live:7", Title: "唱歌", LiveRoom: "123"}
	for _, side := range []int{2, 3} {
		vw := &videoWindow{app: &App{}, st: &vodState{p: hudVOD{id: "douyin"}}, key: "k", video: room, volume: 1, speed: 1,
			ctx: context.Background(), sidebar: true, side: side,
			swipe: &swipeQueue{list: fixedList([]vod.Video{room}), ready: map[string]*readyVideo{}}}
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(appTheme)
			ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() { vw.side_(c) })
		}, hudTestW, 720)
		tt.Frame()
		if vw.comments.started || vw.comments.searchAsked || vw.relLoaded {
			t.Fatalf("tab %d read the room as a video", side)
		}
	}
}
