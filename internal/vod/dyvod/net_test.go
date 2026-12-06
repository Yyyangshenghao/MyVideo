package dyvod

import (
	"context"
	"testing"

	"myvideo/internal/vod"
)

// TestNetwork goes through the real API signed out; go test -short skips it.
func TestNetwork(t *testing.T) {
	if testing.Short() {
		t.Skip("network")
	}
	ctx := context.Background()
	p, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range p.Feeds() {
		pg, err := p.Feed(ctx, f.ID, "")
		t.Logf("%s: %d videos, %v", f.Name, len(pg.Videos), err)
		if f.ID != feedRecommend {
			continue
		}
		if err != nil || len(pg.Videos) == 0 {
			t.Fatalf("recommend: %v", err)
		}
		v := pg.Videos[0]
		d, err := p.Detail(ctx, v.ID)
		if err != nil {
			t.Fatal(err)
		}
		s, err := p.Stream(ctx, v.ID, d.Parts[0].ID, 0)
		t.Logf("%s %q: %d qualities, %d candidates, %v", v.ID, v.Title, len(s.Qualities), len(s.Candidates), err)
		ds, err := p.DanmakuSegment(ctx, v.ID, 0)
		t.Logf("danmaku: %d, %v", len(ds), err)
		cp, err := p.Comments(ctx, vod.Target{VideoID: v.ID}, "", false)
		t.Logf("comments: %d of %d, %v", len(cp.Comments), cp.Total, err)
		pr, err := p.Profile(ctx, v.Author.ID)
		t.Logf("profile: %s fans %d, %v", pr.Name, pr.Fans, err)
	}
}
