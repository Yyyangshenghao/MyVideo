package bilibili

import (
	"context"
	"reflect"
	"testing"

	"myvideo/internal/bili"
	"myvideo/internal/site"
)

// A danmaku's badges, in the order Bilibili's chat shows them: 荣耀等级,
// the fan medal, then the 大航海 rank; what the sender has none of left out.
func TestBadges(t *testing.T) {
	for _, c := range []struct {
		name string
		ev   bili.LiveEvent
		want []site.Badge
	}{
		{"none", bili.LiveEvent{}, nil},
		{"all", bili.LiveEvent{WealthLevel: 20, MedalName: "粉丝团", MedalLevel: 12, Guard: 3}, []site.Badge{
			{Kind: site.BadgeLevel, Level: 20},
			{Kind: site.BadgeFans, Name: "粉丝团", Level: 12},
			{Kind: site.BadgeNoble, Name: "舰长", Level: 3},
		}},
		{"总督", bili.LiveEvent{Guard: 1}, []site.Badge{{Kind: site.BadgeNoble, Name: "总督", Level: 1}}},
		{"提督", bili.LiveEvent{Guard: 2}, []site.Badge{{Kind: site.BadgeNoble, Name: "提督", Level: 2}}},
		{"medal without a level", bili.LiveEvent{MedalName: "粉丝团"}, nil},
		{"unknown rank", bili.LiveEvent{Guard: 4}, nil},
	} {
		if got := badges(c.ev); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestReadDanmakuBadRoom(t *testing.T) {
	err := New().ReadDanmaku(context.Background(), &site.Detail{ID: "abc"}, func(site.Danmaku) {})
	if err == nil {
		t.Error("a room id not a number: no error")
	}
}
