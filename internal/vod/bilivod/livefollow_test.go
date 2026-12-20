package bilivod

import (
	"context"
	"errors"
	"testing"

	"myvideo/internal/bili"
	"myvideo/internal/vod"
)

type followFake struct {
	*fake
	rooms []bili.LiveRoom
	more  bool
	page  int
}

func (f *followFake) LiveFollowing(_ context.Context, page int) ([]bili.LiveRoom, bool, error) {
	f.page = page
	return f.rooms, f.more, nil
}

func TestFollowedLive(t *testing.T) {
	f := &followFake{fake: &fake{}, more: true, rooms: []bili.LiveRoom{
		{RoomID: 21, Title: "在播", UName: "A", Face: "f", Cover: "c", Online: 9, LiveStatus: 1},
		{RoomID: 22, UName: "B", LiveStatus: 2}, // 轮播: not on air
	}}
	p := newProvider(f)
	ctx := context.Background()
	if _, err := p.Followed(ctx, 1); !errors.Is(err, vod.ErrLoginRequired) {
		t.Fatalf("signed out: %v", err)
	}
	f.loggedIn = true
	pg, err := p.Followed(ctx, 3)
	if err != nil || len(pg.Rooms) != 2 || !pg.HasMore || f.page != 3 {
		t.Fatalf("page = %+v, %v (asked page %d)", pg, err, f.page)
	}
	a, b := pg.Rooms[0], pg.Rooms[1]
	if a.ID != "21" || a.Title != "在播" || a.User != "A" || a.Avatar != "f" || a.Cover != "c" || a.Online != 9 || a.Offline {
		t.Errorf("a = %+v", a)
	}
	if b.ID != "22" || !b.Offline {
		t.Errorf("b = %+v", b)
	}
	// A client without the list: as signed out.
	if _, err := newProvider(&fake{loggedIn: true}).Followed(ctx, 1); !errors.Is(err, vod.ErrLoginRequired) {
		t.Errorf("no lister: %v", err)
	}
}
