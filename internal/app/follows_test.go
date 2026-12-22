package app

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"myvideo/internal/site"
)

type pagedFollows [][]site.Room

func (f pagedFollows) Followed(_ context.Context, page int) (site.RoomPage, error) {
	if page > len(f) {
		return site.RoomPage{}, nil
	}
	return site.RoomPage{Rooms: f[page-1], HasMore: page < len(f)}, nil
}

func TestReadLiveStopsAtOffAir(t *testing.T) {
	f := pagedFollows{
		{{ID: "1"}, {ID: "2"}},
		{{ID: "3"}, {ID: "4", Offline: true}},
		{{ID: "5"}}, // past the first off air: not read
	}
	rooms, err := readLive(context.Background(), f)
	if err != nil || len(rooms) != 3 || rooms[2].ID != "3" {
		t.Fatalf("rooms = %v, %v", rooms, err)
	}
}

func TestFollowsReadNews(t *testing.T) {
	a := &App{}
	a.follow = followWatch{byPlatform: map[string]*followState{}, special: map[string]*specialFollow{
		"huya/2": {Platform: "huya", ID: "2", Notify: true},
		"huya/3": {Platform: "huya", ID: "3", Notify: true},
		"huya/4": {Platform: "huya", ID: "4"}, // 特别关注 without 开播提醒
	}}
	p := &platform{id: "huya"}
	if news := a.followsRead(p, []site.Room{{ID: "1"}, {ID: "2"}}, nil); len(news) != 0 {
		t.Fatalf("the first read told of %v: who was live already is no news", news)
	}
	news := a.followsRead(p, []site.Room{{ID: "2"}, {ID: "3", User: "新名字"}, {ID: "4"}}, nil)
	if len(news) != 1 || news[0].ID != "3" {
		t.Fatalf("news = %v, want the 特别关注 with 开播提醒 just live", news)
	}
	if a.follow.special["huya/3"].User != "新名字" {
		t.Fatal("a 特别关注 on air is noted as they are now")
	}
	if news := a.followsRead(p, nil, errors.New("down")); news != nil || len(a.follow.byPlatform["huya"].live) != 3 {
		t.Fatal("a failed read keeps what was read")
	}
	a.follow.byPlatform["huya"].live = nil // all went off air…
	if news := a.followsRead(p, []site.Room{{ID: "3"}}, nil); len(news) != 1 {
		t.Fatal("…and one coming back is news again")
	}
}

func TestFollowItems(t *testing.T) {
	huya, bili := &platform{id: "huya", name: "虎牙"}, &platform{id: "bilibili", name: "哔哩哔哩"}
	a := &App{platforms: []*platform{huya, bili}}
	a.follow = followWatch{
		byPlatform: map[string]*followState{
			"huya": {read: true, live: []site.Room{{ID: "1", Online: 5}, {ID: "2", Online: 9}},
				offline: []site.Room{{ID: "3", Offline: true}, {ID: "1", Offline: true}}}, // 1 went live since
			"bilibili": {read: true, live: []site.Room{{ID: "b1", Online: 1}}},
		},
		special: map[string]*specialFollow{
			"huya/1":     {Platform: "huya", ID: "1", Notify: true},
			"bilibili/9": {Platform: "bilibili", ID: "9", User: "离线的特别关注"},
		},
	}
	ids := func() (out []string) {
		for _, f := range a.followItems() {
			out = append(out, f.id())
		}
		return out
	}
	want := func(name string, got []string, w ...string) {
		t.Helper()
		if len(got) != len(w) {
			t.Fatalf("%s: %v, want %v", name, got, w)
		}
		for i := range w {
			if got[i] != w[i] {
				t.Fatalf("%s: %v, want %v", name, got, w)
			}
		}
	}
	want("全部", ids(), "h/特别关注 2", "huya/1", "bilibili/9", "h/直播中 2", "huya/2", "bilibili/b1", "h/未开播 1", "huya/3")
	a.follow.filter = followLive
	want("直播中", ids(), "huya/1", "huya/2", "bilibili/b1")
	a.follow.filter = followOffline
	want("未开播", ids(), "bilibili/9", "huya/3")
	a.follow.filter, a.follow.platform = followSpecial, "bilibili"
	want("特别关注 · B站", ids(), "bilibili/9")
	a.follow.byPlatform["huya"].offMore = true
	a.follow.filter, a.follow.platform = followAll, "huya"
	want("全部 · 虎牙，还有未读的", ids(), "h/特别关注 1", "huya/1", "h/直播中 1", "huya/2", "h/未开播 1", "huya/3", "tail")
}

func TestWatchLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	l := loadWatchLog(path)
	t.Cleanup(func() { // before the folder goes: its writer is done with it
		for writing := true; writing; time.Sleep(time.Millisecond) {
			l.mu.Lock()
			writing = l.writing
			l.mu.Unlock()
		}
	})
	l.note(watchEntry{Platform: "bilibili", ID: "BV1", Title: "a", Cover: "c"})
	l.note(watchEntry{Live: true, Platform: "huya", ID: "1", Title: "room"})
	l.note(watchEntry{Platform: "bilibili", ID: "BV1", Part: "p2", Pos: time.Minute, Dur: 10 * time.Minute})
	es := l.entries()
	if len(es) != 2 || es[0].ID != "BV1" || es[0].Cover != "c" || es[0].Title != "a" {
		t.Fatalf("entries = %+v: noting again moves it up and keeps its cover", es)
	}
	if part, pos := l.resume("bilibili", "BV1"); part != "p2" || pos != time.Minute {
		t.Fatalf("resume = %s %v", part, pos)
	}
	l.note(watchEntry{Platform: "bilibili", ID: "BV1", Part: "p2", Pos: 10*time.Minute - 3*time.Second, Dur: 10 * time.Minute})
	if part, _ := l.resume("bilibili", "BV1"); part != "" {
		t.Fatal("a video watched through starts over")
	}
	for i := range watchLogMax + 5 {
		l.note(watchEntry{Platform: "x", ID: string(rune('a'+i%26)) + string(rune('0'+i/26))})
	}
	if n := len(l.entries()); n != watchLogMax {
		t.Fatalf("kept %d", n)
	}
	l.remove(l.entries()[0].key())
	want := len(l.entries())
	var back *watchLog
	for range 50 { // written off the caller's thread
		if back = loadWatchLog(path); len(back.entries()) == want {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(back.entries()) != want {
		t.Fatalf("read back %d, want %d", len(back.entries()), want)
	}
	var none *watchLog
	none.note(watchEntry{ID: "x"}) // a nil log keeps nothing, and does not fail
	if part, _ := none.resume("x", "x"); part != "" {
		t.Fatal("nil log")
	}
}

func TestFilterWatched(t *testing.T) {
	es := []watchEntry{{Live: true, Platform: "huya", ID: "1"}, {Platform: "bilibili", ID: "2"}, {Live: true, Platform: "bilibili", ID: "3"}}
	ids := func(es []watchEntry) (s string) {
		for _, e := range es {
			s += e.ID
		}
		return s
	}
	for _, tc := range []struct {
		kind     int
		platform string
		want     string
	}{{watchAll, "", "123"}, {watchLive, "", "13"}, {watchVideos, "", "2"}, {watchAll, "bilibili", "23"}, {watchLive, "bilibili", "3"}, {watchVideos, "huya", ""}} {
		if got := ids(filterWatched(es, tc.kind, tc.platform)); got != tc.want {
			t.Errorf("filterWatched(%d, %q) = %q, want %q", tc.kind, tc.platform, got, tc.want)
		}
	}
}
