package dyvod

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"myvideo/internal/dy"
	"myvideo/internal/vod"
)

type liveFake struct {
	*fake
	rooms [][]dy.Video
	asked int
}

func (f *liveFake) SearchLive(string) dy.Pager[dy.Video] { f.asked++; return pagerOf(f.rooms) }

func onAir(rid string, ended bool) dy.Video {
	v := clip(rid)
	v.Live = &dy.Live{WebRID: rid, Viewers: "1.2万", Ended: ended}
	return v
}

// Rooms are searched signed in, a page after another of the same search;
// signed out it asks for a login rather than going out as a visitor.
func TestSearchRooms(t *testing.T) {
	f := &liveFake{fake: &fake{}, rooms: [][]dy.Video{{onAir("11", false), onAir("12", true), clip("v")}, {onAir("13", false)}}}
	p := newProvider(f)
	ctx := context.Background()
	if _, err := p.SearchRooms(ctx, "猫", 1); !errors.Is(err, vod.ErrLoginRequired) {
		t.Fatalf("signed out: %v", err)
	}
	p.signed = true
	pg, err := p.SearchRooms(ctx, "猫", 1)
	if err != nil || len(pg.Rooms) != 1 || pg.Rooms[0].ID != "11" || pg.Rooms[0].Online != 12000 || !pg.HasMore {
		t.Fatalf("page 1 = %+v, %v", pg, err)
	}
	pg, err = p.SearchRooms(ctx, "猫", 2)
	if err != nil || len(pg.Rooms) != 1 || pg.Rooms[0].ID != "13" || f.asked != 1 {
		t.Fatalf("page 2 = %+v, %v, searches %d", pg, err, f.asked)
	}
	if pg, _ = p.SearchRooms(ctx, "猫", 3); pg.HasMore || len(pg.Rooms) != 0 {
		t.Fatalf("past the end = %+v", pg)
	}
	if _, err := p.SearchRooms(ctx, "狗", 2); err == nil {
		t.Fatal("a page 2 of a search not begun")
	}
}

type userFake struct {
	*fake
	users          []dy.User
	sort, duration string
}

func (f *userFake) SearchUsers(string) ([]dy.User, error) { return f.users, nil }
func (f *userFake) SearchBy(_, sort, duration string) dy.Pager[dy.Video] {
	f.sort, f.duration = sort, duration
	return pagerOf([][]dy.Video{{clip("f")}})
}

// Accounts found carry the room they are on air in; one off air or ended
// has none, and one without a sec_uid is left out. Douyin lists one page.
func TestSearchUsers(t *testing.T) {
	live, ended := onAir("11", false), onAir("12", true)
	p := newProvider(&userFake{fake: &fake{}, users: []dy.User{
		{ID: "a", Name: "猫", Followers: 9, Live: &live},
		{ID: "b", Name: "狗", Live: &ended},
		{Name: "无ID"},
	}})
	pg, err := p.SearchUsers(context.Background(), "猫", "")
	us := pg.Users
	if err != nil || len(us) != 2 || us[0].LiveRoom != "11" || us[0].Followers != 9 || us[1].LiveRoom != "" || us[1].ID != "b" || pg.Next != "" {
		t.Fatalf("SearchUsers = %+v, %v", pg, err)
	}
}

// A filtered search asks the client with the filter; the default one is
// the plain search.
func TestSearchFiltered(t *testing.T) {
	f := &userFake{fake: &fake{pages: [][]dy.Video{{clip("plain")}}}}
	p := newProvider(f)
	ctx := context.Background()
	pg, err := p.SearchFiltered(ctx, "猫", vod.SearchFilter{Sort: "2", Duration: "0-1"}, "")
	if err != nil || len(pg.Videos) != 1 || pg.Videos[0].ID != "f" || f.sort != "2" || f.duration != "0-1" {
		t.Fatalf("filtered = %+v, %v; asked %q %q", pg, err, f.sort, f.duration)
	}
	pg, err = p.SearchFiltered(ctx, "猫", vod.SearchFilter{}, "")
	if err != nil || len(pg.Videos) != 1 || pg.Videos[0].ID != "plain" {
		t.Fatalf("default = %+v, %v", pg, err)
	}
}

type generalFake struct {
	*fake
	mu    sync.Mutex
	asked int
	gate  chan struct{} // the read waits on it, if set
}

func (f *generalFake) SearchGeneral(_ string, top func([]dy.TopUser)) dy.Pager[dy.Video] {
	f.mu.Lock()
	f.asked++
	f.mu.Unlock()
	pages := [][]dy.Video{{clip("v1"), clip("v2")}, {clip("v3")}}
	return func() ([]dy.Video, error) {
		if f.gate != nil {
			<-f.gate
		}
		if len(pages) == 0 {
			return nil, nil
		}
		if len(pages) == 2 {
			top([]dy.TopUser{{User: dy.User{ID: "sec", Name: "徐大虾咯", Followers: 170012, Works: 26}, Note: "美食博主", Videos: []dy.Video{clip("u1")}}})
		}
		pg := pages[0]
		pages = pages[1:]
		return pg, nil
	}
}

// A search for a creator shows the creator: 综合's cards are the accounts
// Douyin puts atop, read with the first page of the videos — the app asks
// the two at once, and Douyin is asked once for both. Asked again, the
// search is read anew.
func TestSearchTopCreator(t *testing.T) {
	f := &generalFake{fake: &fake{}, gate: make(chan struct{})}
	p := newProvider(f)
	ctx := context.Background()
	var (
		wg   sync.WaitGroup
		tops []vod.Top
		pg   vod.Page
		e1   error
		e2   error
	)
	wg.Add(2)
	go func() { defer wg.Done(); tops, e1 = p.SearchTop(ctx, "徐大虾咯") }()
	go func() { defer wg.Done(); pg, e2 = p.Search(ctx, "徐大虾咯", "") }()
	time.Sleep(20 * time.Millisecond) // both asked before Douyin answers
	close(f.gate)
	wg.Wait()
	if e1 != nil || e2 != nil || f.asked != 1 {
		t.Fatalf("errors %v %v, Douyin asked %d times", e1, e2, f.asked)
	}
	if len(tops) != 1 || tops[0].User == nil || tops[0].User.Name != "徐大虾咯" || tops[0].User.Followers != 170012 || tops[0].User.User.Videos != 26 ||
		tops[0].User.Note != "美食博主" || len(tops[0].User.Videos) != 1 || tops[0].User.Videos[0].ID != "u1" {
		t.Fatalf("tops = %+v", tops)
	}
	if len(pg.Videos) != 2 || pg.Next == "" {
		t.Fatalf("first page = %+v", pg)
	}
	if next, err := p.Search(ctx, "徐大虾咯", pg.Next); err != nil || len(next.Videos) != 1 || next.Videos[0].ID != "v3" {
		t.Fatalf("page 2 = %+v, %v", next, err)
	}
	p.SearchTop(ctx, "徐大虾咯")
	p.Search(ctx, "徐大虾咯", "")
	if f.asked != 2 {
		t.Fatalf("searched again: Douyin asked %d times in all", f.asked)
	}
}
