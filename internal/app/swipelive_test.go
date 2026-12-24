package app

import (
	"context"
	"errors"
	"image"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/media"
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

// A room on air in a swipe list is not a video: nothing reads it as one,
// neither as it shows nor ahead of it (a platform without live rooms
// opens none ahead).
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
	// Playing the video before it, the room is not read as a video ahead.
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

// Going on as the pages build drops the stale rooms after: the list being
// walked must stay as it was, else a video moved up in it is built twice.
func TestStaleRoomsDroppedUnderWalk(t *testing.T) {
	now := time.Now()
	l := fixedList([]vod.Video{{ID: "a"}, {ID: "b"}, {ID: "live:1"}, {ID: "c"}, {ID: "d"}})
	l.roomsAt = map[string]time.Time{"live:1": now.Add(-2 * roomStale)}
	seen := map[string]int{}
	for i, v := range l.items {
		if seen[v.ID]++; seen[v.ID] > 1 {
			t.Errorf("%s walked over twice", v.ID)
		}
		if i == 1 {
			l.dropStaleRooms(1, now)
		}
	}
	if len(l.items) != 4 || l.items[2].ID != "c" {
		t.Errorf("list after: %v", l.items)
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

// openedLive opens every line as a stream whose picture moves at once.
func openedLive(t *testing.T) *int {
	n := 0
	old := liveOpener
	liveOpener = func(context.Context, string, media.StreamOptions) (*streamPlayer, error) {
		n++
		return &streamPlayer{live: &fakeLive{pos: time.Second}}, nil
	}
	t.Cleanup(func() { liveOpener = old })
	return &n
}

// aheadWindow is a swipe page playing a video, a room on air next.
func aheadWindow(s site.Site) (*videoWindow, postQueue) {
	q := make(postQueue, 64)
	a := &App{platforms: []*platform{{id: "douyin", live: s}}}
	room := vod.Video{ID: "live:7", Title: "唱歌", LiveRoom: "123"}
	l := fixedList([]vod.Video{{ID: "v1"}, room})
	pl := fakePlayer(true)
	pl.paused = false
	n, f := 0, vod.FeedFilter{}
	vw := &videoWindow{app: a, st: &vodState{p: detailCounter{fakeVOD{id: "douyin"}, &n, &f}}, key: "k", video: l.items[0],
		volume: 1, speed: 1, ctx: context.Background(), player: pl, embed: &swipePane{}, post: q.post,
		swipe: &swipeQueue{list: l, ready: map[string]*readyVideo{}}}
	return vw, q
}

// The room after the video playing is opened ahead, paused on its first
// picture in the one slot kept ahead, so that swiping to it plays its
// stream at once rather than its card loading; its chat waits till then.
func TestRoomOpenedAhead(t *testing.T) {
	opened := openedLive(t)
	s := &lineSite{}
	vw, q := aheadWindow(s)
	vw.preloadNext()
	var r *readyVideo
	q.until(t, "opened the room ahead", func() bool { r = vw.swipe.ready["live:7"]; return r != nil && r.pl != nil })
	if len(vw.swipe.ready) != 1 || !r.pl.Paused() || r.room.chatCancel != nil || *opened != 1 {
		t.Fatalf("ready %v paused %v chat %v opened %d", vw.swipe.ready, r.pl.Paused(), r.room.chatCancel != nil, *opened)
	}
	ahead := r.pl
	vw.show(1)
	if vw.player != ahead || ahead.Paused() || vw.status != "" || vw.room == nil || vw.room.detail == nil || vw.room.playedAt.IsZero() {
		t.Fatalf("not handed over: player %v status %q room %+v", vw.player == ahead, vw.status, vw.room)
	}
	if s.count(&s.details) != 1 || s.count(&s.streams) != 1 || *opened != 1 || len(vw.swipe.ready) != 0 {
		t.Fatalf("read anew: %d details %d streams %d opened", s.count(&s.details), s.count(&s.streams), *opened)
	}
}

// Swiped to while it still opens, the room is waited for, not opened twice.
func TestRoomAheadWaitedFor(t *testing.T) {
	opened := openedLive(t)
	s := &lineSite{}
	vw, q := aheadWindow(s)
	vw.preloadNext()
	vw.show(1)
	if vw.player != nil {
		t.Fatal("played before it opened")
	}
	q.until(t, "played the room opened ahead", func() bool { return vw.player != nil })
	if *opened != 1 || s.count(&s.details) != 1 || vw.room.playedAt.IsZero() {
		t.Fatalf("opened %d, %d details", *opened, s.count(&s.details))
	}
}

// A room opened ahead a while, paused behind its live edge, is let go of
// and not opened again, its stream coming in paused all the same as the
// video plays on; gone to, it opens from what it read, its detail not
// read again.
func TestStaleRoomAheadLetGo(t *testing.T) {
	opened := openedLive(t)
	s := &lineSite{}
	vw, q := aheadWindow(s)
	vw.preloadNext()
	q.until(t, "opened the room ahead", func() bool { r := vw.swipe.ready["live:7"]; return r != nil && r.pl != nil })
	old := vw.swipe.ready["live:7"]
	old.at = time.Now().Add(-liveStale - time.Second)
	oldPl := old.pl
	vw.preloadNext()
	if !oldPl.closed {
		t.Fatal("the stale stream is kept")
	}
	vw.preloadNext()
	if len(vw.swipe.ready) != 0 || *opened != 1 {
		t.Fatalf("opened again: ready %v, opened %d", vw.swipe.ready, *opened)
	}
	vw.show(1)
	q.until(t, "played the room", func() bool { return vw.player != nil })
	if *opened != 2 || s.count(&s.details) != 1 || s.count(&s.streams) != 2 || vw.room.detail == nil {
		t.Fatalf("opened %d, %d details %d streams", *opened, s.count(&s.details), s.count(&s.streams))
	}
	if len(vw.swipe.cold) != 0 {
		t.Fatalf("still cold: %v", vw.swipe.cold)
	}
}

// A stale room the feed brought, never read, is played from the feed's
// lines again as it is gone to, and read as it plays.
func TestStaleFeedRoomPlaysFromItsStreams(t *testing.T) {
	lines := useOpenedLines(t)
	s := &lineSite{}
	vw, q := aheadWindow(s)
	vw.swipe.list.items[1] = feedRoom
	vw.preloadNext()
	q.until(t, "opened the room ahead", func() bool { r := vw.swipe.ready["live:7"]; return r != nil && r.pl != nil })
	vw.swipe.ready["live:7"].at = time.Now().Add(-liveStale - time.Second)
	vw.preloadNext()
	vw.show(1)
	q.until(t, "played and read the room", func() bool { return vw.player != nil && vw.room.detail != nil })
	if lines.triedSoFar() != "f1 f1" || s.count(&s.streams) != 0 {
		t.Fatalf("tried %s, %d streams", lines.triedSoFar(), s.count(&s.streams))
	}
}

// flakySite is lineSite whose detail fails, not off air, the first fails times.
type flakySite struct {
	*lineSite
	fails int
}

func (s *flakySite) Detail(ctx context.Context, id string) (*site.Detail, error) {
	s.mu.Lock()
	fail := s.fails > 0
	s.fails--
	s.mu.Unlock()
	if fail {
		s.mu.Lock()
		s.details++
		s.mu.Unlock()
		return nil, errors.New("超时")
	}
	return s.lineSite.Detail(ctx, id)
}

// A room playing from the feed's lines whose read fails is read again,
// or it would play on with no chat.
func TestFeedRoomDetailReadAgain(t *testing.T) {
	useOpenedLines(t)
	old := roomDetailRetry
	roomDetailRetry = func(int) time.Duration { return time.Millisecond }
	t.Cleanup(func() { roomDetailRetry = old })
	s := &flakySite{lineSite: &lineSite{}, fails: 2}
	vw, q := aheadWindow(s.lineSite)
	vw.app.platforms[0].live = s
	vw.swipe.list.items[1] = feedRoom
	vw.player.Close()
	vw.player = nil
	vw.show(1)
	q.until(t, "read the room after it failed", func() bool { return vw.room != nil && vw.room.detail != nil })
	if n := s.count(&s.details); n != 3 {
		t.Fatalf("%d details", n)
	}
}

// A room opening shows its cover, as a video opening does and as the swipe
// showed it coming in, not a card saying it is being entered: the wait is
// said only once it lasts. Off air, it keeps its card.
func TestRoomOpeningShowsCover(t *testing.T) {
	vw, _ := roomWindow()
	vw.player.Close()
	vw.player, vw.status = nil, "正在进入直播间…"
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Box(c).Fill().Children(func() { vw.picture(c) })
	}, hudTestW, 720)
	tt.Frame()
	if tt.HasText("正在进入直播间…") || tt.HasText("主播") {
		t.Fatal("a room opening shows its card at once")
	}
	vw.room.offline = true
	tt.Frame()
	if !tt.HasText("直播已结束") {
		t.Fatal("a room off air lost its card")
	}
}

// openedLines opens the lines but those failing, as a stream whose picture
// moves at once, noting each tried and how long it was given; hang lines
// wait till given up on.
type openedLines struct {
	mu      sync.Mutex
	failing map[string]bool
	hang    bool
	tried   []string
	given   []time.Duration
}

func useOpenedLines(t *testing.T, failing ...string) *openedLines {
	f := &openedLines{failing: map[string]bool{}}
	for _, u := range failing {
		f.failing[u] = true
	}
	old := liveOpener
	liveOpener = func(ctx context.Context, u string, _ media.StreamOptions) (*streamPlayer, error) {
		f.mu.Lock()
		f.tried = append(f.tried, u)
		if d, ok := ctx.Deadline(); ok {
			f.given = append(f.given, time.Until(d))
		}
		fail, hang := f.failing[u], f.hang
		f.mu.Unlock()
		if hang {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		if fail {
			return nil, errors.New("连不上")
		}
		return &streamPlayer{live: &fakeLive{pos: time.Second}}, nil
	}
	t.Cleanup(func() { liveOpener = old })
	return f
}

func (f *openedLines) triedSoFar() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.tried, " ")
}

// feedRoom is a room as Douyin's feed brings it, with its streams.
var feedRoom = vod.Video{ID: "live:7", Title: "唱歌", LiveRoom: "123", LiveStreams: []vod.LiveStream{
	{Name: "原画", URLs: []string{"f1", "f2"}}, {Name: "标清", URLs: []string{"s1"}}}}

// A room the feed brought with its streams plays from them, as MyDouyin
// does, the room read only once it plays: for its chat and the qualities.
func TestFeedRoomPlaysFromItsStreams(t *testing.T) {
	lines := useOpenedLines(t)
	s := &lineSite{}
	vw, q := aheadWindow(s)
	vw.swipe.list.items[1] = feedRoom
	vw.preloadNext()
	q.until(t, "opened the room ahead", func() bool { r := vw.swipe.ready["live:7"]; return r != nil && r.pl != nil })
	if s.count(&s.details) != 0 || lines.triedSoFar() != "f1" {
		t.Fatalf("read the room first: %d details, tried %s", s.count(&s.details), lines.triedSoFar())
	}
	vw.show(1)
	if vw.player == nil || vw.room.quality != "原画" {
		t.Fatalf("not played: %+v", vw.room)
	}
	q.until(t, "read the room as it played", func() bool { return vw.room.detail != nil })
	if s.count(&s.details) != 1 || s.count(&s.streams) != 0 || len(vw.room.qualities) != 1 || vw.room.qualities[0].Data != nil {
		t.Fatalf("%d details %d streams, qualities %+v", s.count(&s.details), s.count(&s.streams), vw.room.qualities)
	}
}

// The feed's streams not opening, the room is read and its own played.
func TestFeedStreamsFailRoomRead(t *testing.T) {
	lines := useOpenedLines(t, "f1", "f2")
	s := &lineSite{}
	rm, pl, line := prepareRoom(context.Background(), s, feedRoom, "最高")
	if pl == nil || rm.detail == nil || line != 0 || lines.triedSoFar() != "f1 f2 l1" {
		t.Fatalf("pl %v detail %v line %d tried %s", pl != nil, rm != nil && rm.detail != nil, line, lines.triedSoFar())
	}
}

// Each line but the last gives way after swipeLineTimeout, as MyDouyin's do.
func TestRoomLinesGiveWaySooner(t *testing.T) {
	lines := useOpenedLines(t, "a", "b", "c")
	_, _, err := openRoomLines(context.Background(), site.Stream{URLs: []string{"a", "b", "c"}}, 0, nil)
	if err == nil || len(lines.given) != 3 {
		t.Fatalf("err %v given %v", err, lines.given)
	}
	for i, g := range lines.given {
		want := swipeLineTimeout
		if i == 2 {
			want = lineTimeout
		}
		if g > want || g < want-time.Second {
			t.Errorf("line %d given %v, want %v", i+1, g, want)
		}
	}
}

// A room the feed brought gone off air is passed by as soon as it is read,
// which it is as its streams open, not once they time out.
func TestFeedRoomOffAirPassedBy(t *testing.T) {
	lines := useOpenedLines(t)
	lines.hang = true
	s := &lineSite{offline: true}
	vw, q := aheadWindow(s)
	gone := vod.Video{ID: "live:9", LiveRoom: "9"}
	vw.swipe.list = fixedList([]vod.Video{{ID: "v1"}, feedRoom, gone})
	vw.player.Close()
	vw.player = nil
	vw.show(1)
	q.until(t, "passed the room by", func() bool { return vw.swipe.idx == 2 })
}

// Swiped on from a room while a line of it is tried, the next video does
// not say the room's line is being tried.
func TestLeftRoomSaysNoLine(t *testing.T) {
	lines := useOpenedLines(t)
	lines.hang = true
	s := &lineSite{}
	vw, q := aheadWindow(s)
	vw.player.Close()
	vw.player = nil
	vw.show(1)
	q.until(t, "tried a line", func() bool { return lines.triedSoFar() != "" })
	vw.show(0)
	for done := time.After(100 * time.Millisecond); ; {
		select {
		case f := <-q:
			f()
			continue
		case <-done:
		}
		break
	}
	if strings.Contains(vw.status, "线路") {
		t.Fatalf("the video says %q", vw.status)
	}
}

// movingLive is a stream with a new picture each frame: with none, it is
// taken to have stalled.
type movingLive struct{ fakeLive }

func (*movingLive) Frame() (ui.VideoFrame, error) {
	return ui.VideoFrame{Image: image.NewRGBA(image.Rect(0, 0, 16, 9))}, nil
}

// A room in the swipe page goes on to the next once watched for roomDwell;
// the time it is paused does not count, and at the list's end it plays on.
func TestRoomGoesOnAfterDwell(t *testing.T) {
	vw, _ := roomWindow()
	n, f := 0, vod.FeedFilter{}
	vw.st.p = detailCounter{fakeVOD{id: "douyin"}, &n, &f}
	vw.post = func(func()) {}
	vw.player.live = &movingLive{}
	room := vw.video
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Fill().Children(func() { vw.roomPicture(c) })
	}, hudTestW, 720)
	play := tt.Advance
	tt.Frame()
	vw.room.watched = roomDwell - time.Second // as if played till now
	play(3 * time.Second)
	if vw.swipe.idx != 1 || vw.player == nil || vw.ix.notice != "" {
		t.Fatalf("at the list's end: at %d, notice %q", vw.swipe.idx, vw.ix.notice)
	}

	vw.room.watched = roomDwell - 4*time.Second
	vw.swipe.list.items = append(vw.swipe.list.items, vod.Video{ID: "live:8", LiveRoom: "8"})
	play(2 * time.Second)
	vw.pausePlayer()
	tt.Frame()
	play(5 * time.Second)
	if vw.video.ID != room.ID {
		t.Fatal("went on while paused")
	}
	vw.player.Play()
	tt.Frame() // as the click that plays it redraws
	play(time.Second)
	if vw.video.ID != room.ID {
		t.Fatal("went on before roomDwell")
	}
	play(2 * time.Second)
	if vw.video.ID != "live:8" {
		t.Fatalf("watched for roomDwell, still at %s", vw.video.ID)
	}
}
