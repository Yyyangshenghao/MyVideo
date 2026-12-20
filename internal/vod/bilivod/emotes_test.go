package bilivod

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"myvideo/internal/bili"
	"myvideo/internal/site"
	"myvideo/internal/vod"
)

type emoter struct {
	fake
	room int64
}

func (e *emoter) ReplyEmotes(context.Context) ([]bili.Emote, error) {
	return []bili.Emote{{Text: "[doge]", URL: "u/doge"}}, nil
}

func (e *emoter) LiveEmotes(_ context.Context, room int64) ([]bili.Emote, error) {
	e.room = room
	return []bili.Emote{{Text: "[dog]", URL: "u/dog"}}, nil
}

// The comment box's and the room's emoji panels are the account's; signed
// out, there are none.
func TestEmotePanels(t *testing.T) {
	e := &emoter{fake: fake{loggedIn: true}}
	p := newProvider(e)
	ctx := context.Background()
	if got, err := p.CommentEmotes(ctx); err != nil || !reflect.DeepEqual(got, []vod.Emote{{Code: "[doge]", URL: "u/doge"}}) {
		t.Errorf("comments: %v %v", got, err)
	}
	lister := p.LiveChatSender().(site.EmoteLister)
	got, err := lister.LiveEmotes(ctx, &site.Detail{ID: "21452505"})
	if err != nil || e.room != 21452505 || !reflect.DeepEqual(got, []site.Emote{{Code: "[dog]", URL: "u/dog"}}) {
		t.Errorf("live: %v %v, room %d", got, err, e.room)
	}
	e.loggedIn = false
	if _, err := p.CommentEmotes(ctx); !errors.Is(err, vod.ErrLoginRequired) {
		t.Errorf("signed out: %v", err)
	}
}
