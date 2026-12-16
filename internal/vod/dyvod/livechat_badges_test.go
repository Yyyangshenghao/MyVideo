package dyvod

import (
	"slices"
	"testing"

	"myvideo/internal/dy"
	live "myvideo/internal/site"
)

// A Douyin sender's honor level and fan club reach the chat as badges;
// others (房管) and those without a level do not.
func TestChatBadges(t *testing.T) {
	got := chatBadges([]dy.LiveBadge{{Kind: 7, Label: "小星星 5", Name: "小星星", Level: 5}, {Kind: 1, Label: "荣誉 18", Level: 18}, {Kind: 27, Label: "房管"}})
	want := []live.Badge{{Kind: live.BadgeFans, Name: "小星星", Level: 5}, {Kind: live.BadgeLevel, Level: 18}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v", got)
	}
}
