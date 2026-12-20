package dyvod

import (
	"context"
	"errors"

	"myvideo/internal/dy"
	live "myvideo/internal/site"
	"myvideo/internal/vod"
)

// emojiLister is a client that lists Douyin's emoji in its panel's order.
type emojiLister interface {
	EmojiList() ([]dy.Emoji, error)
}

// emojiPanel is Douyin's emoji, as its comment box and its rooms' chat
// both offer them, written by name, as [捂脸].
func (p *Provider) emojiPanel() ([]dy.Emoji, error) {
	l, ok := p.c.(emojiLister)
	if !ok {
		return nil, errors.New("dyvod: no emoji")
	}
	es, err := l.EmojiList()
	if err != nil {
		return nil, p.wrap(err)
	}
	return es, nil
}

var _ vod.CommentEmoter = (*Provider)(nil)

func (p *Provider) CommentEmotes(context.Context) ([]vod.Emote, error) {
	es, err := p.emojiPanel()
	out := make([]vod.Emote, len(es))
	for i, e := range es {
		out[i] = vod.Emote{Code: e.Name, URL: e.URL}
	}
	return out, err
}

var _ live.EmoteLister = chatSender{}

func (s chatSender) LiveEmotes(context.Context, *live.Detail) ([]live.Emote, error) {
	es, err := s.p.emojiPanel()
	out := make([]live.Emote, len(es))
	for i, e := range es {
		out[i] = live.Emote{Code: e.Name, URL: e.URL}
	}
	return out, err
}
