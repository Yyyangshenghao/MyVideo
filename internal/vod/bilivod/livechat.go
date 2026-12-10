package bilivod

import (
	"context"
	"errors"
	"strconv"

	"myvideo/internal/site"
	"myvideo/internal/vod"
)

// liveSender is the client's send of a danmaku to a live room.
type liveSender interface {
	SendLiveDanmaku(ctx context.Context, roomID int64, msg string) error
}

var _ site.LiveChatSender = (*Provider)(nil)

// LiveChatSender sends danmaku to 哔哩哔哩直播's rooms as the account
// signed in to see videos.
func (p *Provider) LiveChatSender() site.DanmakuSender { return chatSender{p} }

type chatSender struct{ p *Provider }

func (s chatSender) SendDanmaku(ctx context.Context, d *site.Detail, text string) error {
	ls, ok := s.p.c.(liveSender)
	if !ok {
		return errors.New("bilivod: no live chat")
	}
	if !s.p.c.LoggedIn() {
		return vod.ErrLoginRequired
	}
	id, err := strconv.ParseInt(d.ID, 10, 64)
	if err != nil {
		return errors.New("直播间号不对，发不了弹幕")
	}
	return ls.SendLiveDanmaku(ctx, id, text)
}
