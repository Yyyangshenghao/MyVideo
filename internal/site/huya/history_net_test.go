package huya

import (
	"context"
	"os"
	"testing"
)

// TestNetworkHistory reads the watch history of the session in $HUYA_PROFILE.
func TestNetworkHistory(t *testing.T) {
	dir := os.Getenv("HUYA_PROFILE")
	if dir == "" {
		t.Skip("no profile")
	}
	s := New()
	s.UseProfile(dir)
	for p := 1; p <= 3; p++ {
		pg, err := s.History(context.Background(), p)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("page %d: %d rooms more=%v", p, len(pg.Rooms), pg.HasMore)
		for i, r := range pg.Rooms {
			if i < 3 {
				t.Logf("  %s %q %q offline=%v avatar=%v", r.ID, r.Title, r.User, r.Offline, r.Avatar != "")
			}
		}
		if !pg.HasMore {
			break
		}
	}
}
