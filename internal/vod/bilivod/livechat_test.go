package bilivod

import (
	"context"
	"errors"
	"testing"

	"myvideo/internal/site"
	"myvideo/internal/vod"
)

type liveChatter struct {
	fake
	room int64
	msg  string
}

func (l *liveChatter) SendLiveDanmaku(_ context.Context, roomID int64, msg string) error {
	l.room, l.msg = roomID, msg
	return nil
}

func TestLiveChatSender(t *testing.T) {
	l := &liveChatter{fake: fake{loggedIn: true}}
	s := newProvider(l).LiveChatSender()
	if err := s.SendDanmaku(context.Background(), &site.Detail{ID: "21452505"}, "好"); err != nil {
		t.Fatal(err)
	}
	if l.room != 21452505 || l.msg != "好" {
		t.Fatalf("sent %q to %d", l.msg, l.room)
	}
	l.loggedIn = false
	if err := s.SendDanmaku(context.Background(), &site.Detail{ID: "1"}, "x"); !errors.Is(err, vod.ErrLoginRequired) {
		t.Fatalf("signed out: %v", err)
	}
}
