package app

import (
	"slices"
	"testing"
	"time"
)

func TestCoverFeedPacesNearestFirst(t *testing.T) {
	f := &coverFeed{wake: make(chan struct{}, 1)}
	var fed [][]string
	var slept []time.Duration
	f.push([]string{"a", "b", "c", "d", "e"})
	close(f.wake) // one round, then run returns
	f.run(func(u ...string) { fed = append(fed, slices.Clone(u)) }, func(d time.Duration) { slept = append(slept, d) })
	want := [][]string{{"c", "b", "a"}, {"e", "d"}}
	if len(fed) != 2 || !slices.Equal(fed[0], want[0]) || !slices.Equal(fed[1], want[1]) {
		t.Fatalf("fed %v, want %v", fed, want)
	}
	if len(slept) != 3 || slept[0] != coverHeadStart {
		t.Fatalf("slept %v, want the head start then the pace", slept)
	}
}

func TestCoverFeedNewPageReplacesAndWaits(t *testing.T) {
	f := &coverFeed{wake: make(chan struct{}, 1)}
	var fed [][]string
	var slept []time.Duration
	f.push([]string{"a", "b", "c", "d", "e", "f", "g"})
	close(f.wake)
	f.run(func(u ...string) {
		fed = append(fed, slices.Clone(u))
		if len(fed) == 1 {
			f.mu.Lock()
			f.urls, f.gen = []string{"x", "y"}, f.gen+1 // a new page, as push
			f.mu.Unlock()
		}
	}, func(d time.Duration) { slept = append(slept, d) })
	if len(fed) != 2 || !slices.Equal(fed[1], []string{"y", "x"}) {
		t.Fatalf("fed %v, want the new page after the first batch", fed)
	}
	if !slices.Equal(slept, []time.Duration{coverHeadStart, coverPace, coverHeadStart, coverPace}) {
		t.Fatalf("slept %v", slept)
	}
}
