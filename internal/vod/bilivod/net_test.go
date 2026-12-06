package bilivod

import (
	"context"
	"strings"
	"testing"
	"time"

	"myvideo/internal/vod"
)

// TestNetwork goes through the real API signed out; go test -short skips it.
func TestNetwork(t *testing.T) {
	if testing.Short() {
		t.Skip("network")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	p := New("")
	pg, err := p.Feed(ctx, feedPopular, "")
	if err != nil || len(pg.Videos) == 0 {
		t.Fatalf("popular: %d videos, %v", len(pg.Videos), err)
	}
	v := pg.Videos[0]
	t.Logf("popular: %d videos, next %q, first %s %q by %s", len(pg.Videos), pg.Next, v.ID, v.Title, v.Author.Name)
	d, err := p.Detail(ctx, v.ID)
	if err != nil || len(d.Parts) == 0 {
		t.Fatalf("detail: %v parts=%d", err, len(d.Parts))
	}
	s, err := p.Stream(ctx, v.ID, d.Parts[0].ID, 0)
	if err != nil || len(s.Candidates) == 0 {
		t.Fatalf("stream: %v candidates=%d", err, len(s.Candidates))
	}
	t.Logf("stream: %s of %d qualities, %d candidates, dash=%v", s.Quality.Name, len(s.Qualities), len(s.Candidates), s.Candidates[0].Options.DASH != nil)
	ds, err := p.DanmakuSegment(ctx, d.Parts[0].ID, 0)
	t.Logf("danmaku: %d, %v", len(ds), err)
	cp, err := p.Comments(ctx, vod.Target{VideoID: v.ID}, "", false)
	t.Logf("comments: %d, next %q, limited %v, %v", len(cp.Comments), cp.Next, cp.Limited, err)
	for _, f := range p.Feeds() {
		if !strings.HasPrefix(f.ID, pgcFeedPrefix) {
			continue
		}
		pg, err := p.Feed(ctx, f.ID, "")
		t.Logf("%s: %d seasons, %v", f.Name, len(pg.Videos), err)
		if f.ID != pgcFeedPrefix+"1" || len(pg.Videos) == 0 {
			continue
		}
		sd, err := p.Detail(ctx, pg.Videos[0].ID)
		if err != nil || len(sd.Parts) == 0 {
			t.Errorf("season %s: %v", pg.Videos[0].ID, err)
			continue
		}
		ss, err := p.Stream(ctx, sd.ID, sd.Parts[0].ID, 0)
		t.Logf("season %s %q: %d episodes, stream %d candidates, %v", sd.ID, sd.Title, len(sd.Parts), len(ss.Candidates), err)
	}
	if v.Author.ID != "" {
		pr, err := p.Profile(ctx, v.Author.ID)
		t.Logf("profile: %s fans %d, %v", pr.Name, pr.Fans, err)
	}
}
