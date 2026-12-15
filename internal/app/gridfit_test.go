package app

import "testing"

// cols is how many cards at least least wide GridView fits in inner.
func fitCols(inner, least float32) int {
	return max(1, int((inner+cardGap)/(fitMin(inner, least)+cardGap)))
}

func TestFitMinBigWindowGrowsCards(t *testing.T) {
	for _, tc := range []struct {
		w    float32
		cols int
	}{
		{1280, 5}, // an ordinary window keeps its grid
		{1920, 6}, // was 7 of cardMin
		{2560, 7}, // was 10
		{3840, 7}, // was 15: capped at gridMaxCols
	} {
		inner := tc.w - 2*cardPadX
		if got := fitCols(inner, cardMin); got != tc.cols {
			t.Errorf("width %v: %d columns, want %d", tc.w, got, tc.cols)
		}
	}
	prev := 0
	for w := float32(400); w <= 5000; w += 10 {
		inner := w - 2*cardPadX
		n := fitCols(inner, cardMin)
		if n < prev {
			t.Fatalf("width %v: %d columns, fewer than %d a little narrower", w, n, prev)
		}
		prev = n
		for _, least := range []float32{cardMin, posterMin, portraitMin, 200} {
			if m := fitMin(inner, least); m < least {
				t.Fatalf("width %v: cards of %v get %v", w, least, m)
			}
		}
	}
	if n := fitCols(3840-2*cardPadX, posterMin); n != 10 {
		t.Errorf("posters at 3840: %d columns, want 10", n)
	}
}
