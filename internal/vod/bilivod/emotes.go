package bilivod

import (
	"context"
	"errors"
	"strconv"

	"myvideo/internal/bili"
	"myvideo/internal/site"
	"myvideo/internal/vod"
)

// emotePanels is a client that lists the emoji the account may write.
type emotePanels interface {
	ReplyEmotes(ctx context.Context) ([]bili.Emote, error)
	LiveEmotes(ctx context.Context, room int64) ([]bili.Emote, error)
}

var _ vod.CommentEmoter = (*Provider)(nil)

func (p *Provider) CommentEmotes(ctx context.Context) ([]vod.Emote, error) {
	ep, ok := p.c.(emotePanels)
	if !ok {
		return nil, errors.New("bilivod: no emoji")
	}
	if !p.c.LoggedIn() {
		return nil, vod.ErrLoginRequired
	}
	es, err := ep.ReplyEmotes(ctx)
	out := make([]vod.Emote, len(es))
	for i, e := range es {
		out[i] = vod.Emote{Code: e.Text, URL: e.URL}
	}
	return out, err
}

var _ site.EmoteLister = chatSender{}

func (s chatSender) LiveEmotes(ctx context.Context, d *site.Detail) ([]site.Emote, error) {
	ep, ok := s.p.c.(emotePanels)
	if !ok {
		return nil, errors.New("bilivod: no emoji")
	}
	if !s.p.c.LoggedIn() {
		return nil, vod.ErrLoginRequired
	}
	id, err := strconv.ParseInt(d.ID, 10, 64)
	if err != nil {
		return nil, errors.New("直播间号不对")
	}
	es, err := ep.LiveEmotes(ctx, id)
	out := make([]site.Emote, len(es))
	for i, e := range es {
		out[i] = site.Emote{Code: e.Text, URL: e.URL}
	}
	return out, err
}
