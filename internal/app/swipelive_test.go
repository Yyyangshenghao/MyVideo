package app

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// detailCounter is a platform that counts the videos read, and keeps
// rooms on air in its feeds when told.
type detailCounter struct {
	fakeVOD
	details *int
	rooms   *bool
}

func (p detailCounter) Detail(context.Context, string) (*vod.Detail, error) {
	*p.details++
	return nil, context.Canceled
}
func (p detailCounter) SetLiveInFeeds(on bool) { *p.rooms = on }

// A room on air in a swipe list shows its card: nothing reads it as a
// video, neither as it shows nor ahead of it.
func TestLiveRoomInSwipeIsNotAVideo(t *testing.T) {
	n, rooms := 0, false
	st := &vodState{p: detailCounter{fakeVOD{id: "douyin"}, &n, &rooms}}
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

// 推荐里显示直播间 reaches the platforms as settings.json is read.
func TestLiveFeedsSetting(t *testing.T) {
	a := testApp(t)
	n, rooms := 0, false
	a.vods[0].p = detailCounter{fakeVOD{id: "douyin"}, &n, &rooms}
	if !a.hasLiveFeeds() {
		t.Fatal("no platform with rooms in its feeds")
	}
	a.applyPrefs(prefs{LiveFeed: true})
	if !rooms || !a.liveInFeeds {
		t.Fatal("the setting did not reach the platform")
	}
	a.applyPrefs(prefs{})
	if rooms {
		t.Fatal("turned off, the platform still keeps rooms")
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
