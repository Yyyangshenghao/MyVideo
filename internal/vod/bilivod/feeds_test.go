package bilivod

import (
	"slices"
	"testing"

	"myvideo/internal/vod"
)

// The browser asks for the feeds every frame: they are not made anew each
// time, and appending to them leaves the next caller's alone.
func TestFeedsMadeOnce(t *testing.T) {
	p := &Provider{}
	want := slices.Clone(p.Feeds())
	if len(want) == 0 {
		t.Fatal("no feeds")
	}
	if n := testing.AllocsPerRun(100, func() { _ = p.Feeds() }); n != 0 {
		t.Errorf("Feeds allocates %v times a call, want 0", n)
	}
	_ = append(p.Feeds(), vod.Feed{ID: "x"})
	if got := p.Feeds(); !slices.Equal(got, want) {
		t.Errorf("Feeds changed after a caller appended: %v", got)
	}
}
