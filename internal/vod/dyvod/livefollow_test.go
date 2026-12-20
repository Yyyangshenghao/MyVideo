package dyvod

import (
	"context"
	"errors"
	"testing"

	"myvideo/internal/dy"
	"myvideo/internal/vod"
)

type followFake struct {
	*fake
	live []dy.Video
	err  error
}

func (f *followFake) FollowLive() ([]dy.Video, error) { return f.live, f.err }

// 关注 lists the followed on air, on one page: rooms ended or without a
// web_rid, and clips, are left out.
func TestFollowedLive(t *testing.T) {
	noRID := onAir("", false)
	f := &followFake{fake: &fake{}, live: []dy.Video{onAir("11", false), onAir("12", true), clip("v"), noRID}}
	p := newProvider(f)
	ctx := context.Background()
	if _, err := p.Followed(ctx, 1); !errors.Is(err, vod.ErrLoginRequired) {
		t.Fatalf("signed out: %v", err)
	}
	p.signed = true
	pg, err := p.Followed(ctx, 1)
	if err != nil || len(pg.Rooms) != 1 || pg.HasMore {
		t.Fatalf("page 1 = %+v, %v", pg, err)
	}
	if r := pg.Rooms[0]; r.ID != "11" || r.Online != 12000 || r.Offline {
		t.Errorf("room = %+v", r)
	}
	if pg, err := p.Followed(ctx, 2); err != nil || len(pg.Rooms) != 0 {
		t.Errorf("page 2 = %+v, %v", pg, err)
	}
	f.err = errors.New("boom")
	if _, err := p.Followed(ctx, 1); err == nil {
		t.Error("client error lost")
	}
}

func TestViewers(t *testing.T) {
	for in, want := range map[string]int64{"41": 41, "1.2万": 12000, " 3 ": 3, "": 0, "很多": 0, "10万": 100000} {
		if got := viewers(in); got != want {
			t.Errorf("viewers(%q) = %d, want %d", in, got, want)
		}
	}
}
