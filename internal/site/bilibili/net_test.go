package bilibili

import (
	"context"
	"testing"

	"myvideo/internal/site"
)

// TestNetwork calls the real API; go test -short skips it.
func TestNetwork(t *testing.T) {
	if testing.Short() {
		t.Skip("network")
	}
	ctx := context.Background()
	s := New()
	for _, sub := range []site.SubCategory{{ID: "86", ParentID: "2"}, {ID: "0", ParentID: "2"}} {
		p, err := s.CategoryRooms(ctx, sub, 1)
		t.Logf("area %s/%s: %d rooms err=%v", sub.ParentID, sub.ID, len(p.Rooms), err)
	}
	p, err := s.Recommend(ctx, 1)
	t.Logf("recommend: %d err=%v", len(p.Rooms), err)
	p, err = s.Search(ctx, "英雄联盟", 1)
	t.Logf("search: %d err=%v", len(p.Rooms), err)
}
