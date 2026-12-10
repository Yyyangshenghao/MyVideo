package dyvod

import (
	"context"
	"errors"
	"time"

	"myvideo/internal/dy"
	live "myvideo/internal/site"
)

// livePoller is the client's read of a live room's chat.
type livePoller interface {
	LivePoll(room dy.Live) func(context.Context) ([]dy.LiveMessage, time.Duration, error)
}

var _ live.LiveChatReader = (*Provider)(nil)

// LiveChatReader reads 抖音直播's chat for the live site, which cannot
// sign the reads alone.
func (p *Provider) LiveChatReader() live.DanmakuReader { return chatReader{p} }

type chatReader struct{ p *Provider }

// ReadDanmaku polls the room's chat at the pace Douyin asks, handing on
// what people say (not gifts nor entrances) until ctx ends or a read fails.
func (r chatReader) ReadDanmaku(ctx context.Context, d *live.Detail, on func(live.Danmaku)) error {
	lp, ok := r.p.c.(livePoller)
	if !ok {
		return errors.New("dyvod: no live chat")
	}
	if d.ChatID == "" {
		return errors.New("dyvod: the room has no chat id")
	}
	poll := lp.LivePoll(dy.Live{RoomID: d.ChatID, WebRID: d.ID})
	for {
		msgs, wait, err := poll(ctx)
		if err != nil {
			return err
		}
		for _, m := range msgs {
			if m.Text != "" && m.GiftCount == 0 {
				on(live.Danmaku{User: m.User, Text: m.Text, Color: 0xFFFFFF})
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}
