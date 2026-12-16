package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/site"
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
// rooms by default — ads whatever it says — and is saved as it was read.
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
	pr := prefs{LiveFeed: true, NoAlbums: true}
	a.applyPrefs(pr)
	if want := (vod.FeedFilter{Ads: true, Albums: true}); f != want || a.feedFilter != want {
		t.Fatalf("the setting did not reach the platform: %+v", f)
	}
	if got := a.currentPrefs(); got.LiveFeed != pr.LiveFeed || got.NoAlbums != pr.NoAlbums {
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
	if tt.HasText("广告") {
		t.Fatal("推荐过滤 offers 广告, which Douyin's web feed hardly brings")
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

// roomSite is a live site with one room, whose streams are read as asked.
type roomSite struct {
	site.Site
	offline bool
	asked   *string // the room and quality last read
}

func (roomSite) ID() string { return "douyin" }
func (s roomSite) Detail(_ context.Context, id string) (*site.Detail, error) {
	*s.asked = id
	return &site.Detail{ID: id, Title: "唱歌", User: "主播"}, nil
}
func (roomSite) Qualities(context.Context, *site.Detail) ([]site.Quality, error) {
	return []site.Quality{{Name: "原画"}, {Name: "超清"}, {Name: "标清"}}, nil
}
func (s roomSite) Stream(_ context.Context, d *site.Detail, q site.Quality) (site.Stream, error) {
	if s.offline {
		return site.Stream{}, site.ErrOffline
	}
	*s.asked = d.ID + "/" + q.Name
	return site.Stream{URLs: []string{"https://a/" + q.Name, "https://b/" + q.Name}}, nil
}

// A room of the feed is read from the live site by its address on it, at
// the quality 设置 prefers; one chosen in the bar stays; off air says so.
func TestRoomStream(t *testing.T) {
	asked := ""
	s := roomSite{asked: &asked}
	d, qs, q, st, err := roomStream(context.Background(), s, "123", nil, nil, "", "超清")
	if err != nil || d.ID != "123" || len(qs) != 3 || q != "超清" || asked != "123/超清" || len(st.URLs) != 2 {
		t.Fatalf("read %v %v %q %v %v (asked %q)", d, qs, q, st, err, asked)
	}
	if _, _, q, _, _ = roomStream(context.Background(), s, "123", d, qs, "标清", "超清"); q != "标清" || asked != "123/标清" {
		t.Fatalf("chosen 标清, read %q (asked %q)", q, asked)
	}
	s.offline = true
	if _, _, _, _, err := roomStream(context.Background(), s, "123", d, qs, "标清", ""); !errors.Is(err, site.ErrOffline) {
		t.Fatalf("off air: %v", err)
	}
}

// roomWindow is a swipe page at a room on air, playing.
func roomWindow() (*videoWindow, *bool) {
	room := vod.Video{ID: "live:7", Title: "唱歌", Author: vod.Author{Name: "主播"}, Reason: "1.2万人在看", LiveRoom: "123"}
	a := &App{}
	closed := false
	rm := &swipeRoom{id: room.ID, site: roomSite{}, chat: newLiveDanmaku(&a.danmaku), chatCancel: func() { closed = true },
		qualities: []site.Quality{{Name: "原画"}, {Name: "标清"}}, quality: "原画", stream: site.Stream{URLs: []string{"x"}}}
	pl := fakePlayer(false)
	pl.paused = false
	l := fixedList([]vod.Video{{ID: "v1"}, room}) // none after it to open ahead
	vw := &videoWindow{app: a, st: &vodState{p: hudVOD{id: "douyin"}}, key: "k", video: room, volume: 1, speed: 1,
		ctx: context.Background(), player: pl, room: rm, swipe: &swipeQueue{list: l, idx: 1, ready: map[string]*readyVideo{}}}
	return vw, &closed
}

// A room plays live: D turns its chat on and off, ← → do not seek, and
// paused a while it plays on at the live edge, not where it stopped.
func TestRoomPlaysLive(t *testing.T) {
	vw, _ := roomWindow()
	on := vw.room.chat.on
	vw.toggleDanmaku()
	if vw.room.chat.on == on {
		t.Fatal("D left the room's chat as it was")
	}
	at := vw.player.Position()
	vw.nudge(5 * time.Second)
	if vw.player.Position() != at {
		t.Fatal("→ sought in a live stream")
	}
	vw.togglePlay()
	if !vw.player.Paused() || vw.room.pausedAt.IsZero() {
		t.Fatal("pausing did not note when")
	}
	vw.togglePlay() // just paused: plays on where it is
	if vw.player.Paused() || !vw.room.pausedAt.IsZero() {
		t.Fatal("did not play on")
	}
}

// Going on from the room, or letting go of the page, lets go of its chat.
func TestRoomChatLetGo(t *testing.T) {
	vw, closed := roomWindow()
	sw := &swipePane{vw: vw}
	vw.embed = sw
	sw.drop()
	if !*closed || vw.room != nil {
		t.Fatalf("the chat goes on: closed %v", *closed)
	}
}

// A room found off air as it is gone to is passed by the way the list was
// going; one that went off air as it played keeps its card.
func TestOfflineRoomSkipped(t *testing.T) {
	rooms := []vod.Video{{ID: "live:1", LiveRoom: "1"}, {ID: "live:2", LiveRoom: "2"}, {ID: "live:3", LiveRoom: "3"}}
	n, f := 0, vod.FeedFilter{}
	st := &vodState{p: detailCounter{fakeVOD{id: "douyin"}, &n, &f}}
	vw := &videoWindow{app: &App{}, st: st, key: "k", video: rooms[1], embed: &swipePane{},
		swipe: &swipeQueue{list: fixedList(rooms), idx: 1}, ctx: context.Background()}
	vw.roomOffline(&swipeRoom{id: "live:2"})
	if vw.swipe.idx != 2 {
		t.Fatalf("not passed by going down: at %d", vw.swipe.idx)
	}
	vw.show(1)
	vw.roomOffline(&swipeRoom{id: "live:2"})
	if vw.swipe.idx != 0 {
		t.Fatalf("not passed by going up: at %d", vw.swipe.idx)
	}
	vw.roomOffline(&swipeRoom{id: "live:1", playedAt: time.Now()})
	if vw.swipe.idx != 0 {
		t.Fatalf("a room that played was passed by: at %d", vw.swipe.idx)
	}
}

// Going on after a long pause, the rooms read with the list long before
// are let go of; those read lately, the videos and the one gone to stay.
func TestStaleRoomsDropped(t *testing.T) {
	now := time.Now()
	l := fixedList([]vod.Video{{ID: "v0"}, {ID: "live:1", LiveRoom: "1"}, {ID: "v2"}, {ID: "live:3", LiveRoom: "3"}, {ID: "live:4", LiveRoom: "4"}})
	l.roomsAt = map[string]time.Time{"live:1": now.Add(-time.Hour), "live:3": now.Add(-time.Hour), "live:4": now.Add(-time.Minute)}
	l.dropStaleRooms(1, now)
	var ids []string
	for _, v := range l.items {
		ids = append(ids, v.ID)
	}
	if got := strings.Join(ids, " "); got != "v0 live:1 v2 live:4" {
		t.Fatalf("left %s", got)
	}
	if !l.seen["live:3"] {
		t.Fatal("a room let go of may come again")
	}
}

// A page read notes when its rooms on air were read, not its videos.
func TestRoomsReadAtNoted(t *testing.T) {
	l := newVideoList(func(context.Context, string) (vod.Page, error) {
		return vod.Page{Videos: []vod.Video{{ID: "v1"}, {ID: "live:2", LiveRoom: "2"}}}, nil
	})
	done := make(chan struct{})
	loadVideosOn(func(f func()) { f(); close(done) }, l)
	<-done
	if _, ok := l.roomsAt["live:2"]; !ok || len(l.roomsAt) != 1 {
		t.Fatalf("noted %v", l.roomsAt)
	}
}
