package dyvod

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"myvideo/internal/dy"
	"myvideo/internal/vod"
)

func feedIDs(t *testing.T, p *Provider) []string {
	t.Helper()
	pg, err := p.Feed(context.Background(), feedRecommend, "")
	if err != nil {
		t.Fatal(err)
	}
	if pg.Next == "" {
		t.Fatal("the feed ended")
	}
	var ids []string
	for _, v := range pg.Videos {
		ids = append(ids, v.ID)
	}
	return ids
}

// 推荐 leaves out the videos shown, read again and after a restart, but not
// those only read, nor rooms on air; other lists keep them.
func TestRecommendLeavesOutShown(t *testing.T) {
	room := clip("room")
	room.Live = &dy.Live{WebRID: "9"}
	f := &fake{feed: []dy.Video{clip("1"), clip("2"), room}, pages: [][]dy.Video{{clip("1")}}}
	p := newProvider(f)
	p.SetFeedFilter(vod.FeedFilter{})
	if got := feedIDs(t, p); !slices.Equal(got, []string{"1", "2", "room"}) {
		t.Fatalf("at first: %v", got)
	}
	p.Shown("1")
	p.Shown("room")
	if got := feedIDs(t, p); !slices.Equal(got, []string{"2", "room"}) {
		t.Fatalf("read again: %v", got)
	}
	if pg, err := p.Feed(context.Background(), feedPicks+"0", ""); err != nil || len(pg.Videos) != 1 {
		t.Fatalf("精选: %+v %v", pg, err)
	}

	path := filepath.Join(t.TempDir(), "shown.json")
	s := loadShown(path)
	s.add("2")
	s.save()
	p = newProvider(f) // the next run
	p.SetFeedFilter(vod.FeedFilter{})
	p.shown = loadShown(path)
	if got := feedIDs(t, p); !slices.Equal(got, []string{"1", "room"}) {
		t.Fatalf("after a restart: %v", got)
	}
}

// Only the last shownKeep are held.
func TestShownForgetsTheOldest(t *testing.T) {
	s := loadShown("")
	for i := range shownKeep + 1 {
		s.add(fmt.Sprint(i))
	}
	if s.holds("0") || !s.holds("1") || len(s.ids) != shownKeep || len(s.has) != shownKeep {
		t.Fatalf("%d ids, %d held", len(s.ids), len(s.has))
	}
}
