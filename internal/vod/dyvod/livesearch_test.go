package dyvod

import (
	"context"
	"errors"
	"testing"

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
