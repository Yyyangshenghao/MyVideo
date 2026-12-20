package bilibili

import (
	"context"
	"strconv"
	"sync"

	"myvideo/internal/bili"
	"myvideo/internal/site"
)

// chat is the signed-out client the rooms' danmaku are read with: it signs
// getDanmuInfo and speaks the live WebSocket, which Site does not.
var chat = sync.OnceValue(func() *bili.Client { return bili.New(bili.Config{Direct: true}) })

func (s *Site) ReadDanmaku(ctx context.Context, d *site.Detail, on func(site.Danmaku)) error {
	id, err := strconv.ParseInt(d.ID, 10, 64)
	if err != nil {
		return err
	}
	return chat().LiveListen(ctx, id, func(ev bili.LiveEvent) {
		if ev.Kind == bili.LiveEventDanmaku {
			on(site.Danmaku{User: ev.User, Text: ev.Text, Color: ev.Color, Badges: badges(ev), Emotes: ev.Emotes, Sticker: ev.Sticker})
		}
	})
}

// guards are 大航海's ranks, by LiveEvent.Guard.
var guards = []string{1: "总督", 2: "提督", 3: "舰长"}

// badges are what Bilibili's chat shows beside a danmaku's sender: their
// 荣耀等级, the fan medal they wear and their 大航海 rank.
func badges(ev bili.LiveEvent) []site.Badge {
	var out []site.Badge
	if ev.WealthLevel > 0 {
		out = append(out, site.Badge{Kind: site.BadgeLevel, Level: ev.WealthLevel})
	}
	if ev.MedalName != "" && ev.MedalLevel > 0 {
		out = append(out, site.Badge{Kind: site.BadgeFans, Name: ev.MedalName, Level: ev.MedalLevel})
	}
	if ev.Guard > 0 && ev.Guard < len(guards) {
		out = append(out, site.Badge{Kind: site.BadgeNoble, Name: guards[ev.Guard], Level: ev.Guard})
	}
	return out
}
