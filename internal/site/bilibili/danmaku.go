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
			on(site.Danmaku{User: ev.User, Text: ev.Text, Color: ev.Color})
		}
	})
}
