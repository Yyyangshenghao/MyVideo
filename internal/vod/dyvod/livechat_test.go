package dyvod

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"myvideo/internal/dy"
	live "myvideo/internal/site"
	"myvideo/internal/vod"
)

// roomPage stands in for the room's webpage.Page: it answers the send
// script as Douyin's /webcast/room/chat/ would, through Eval's JSON.
type roomPage struct {
	loaded []string
	js     string
	reply  string // the chat endpoint's body
}

func (r *roomPage) Load(_ context.Context, url string, _ bool) error {
	r.loaded = append(r.loaded, url)
	return nil
}

func (r *roomPage) Eval(_ context.Context, js string) ([]byte, error) {
	r.js = js
	answer, _ := json.Marshal(map[string]any{"http": 200, "body": r.reply})
	return json.Marshal(string(answer)) // the script returns a JSON string, which Eval stringifies
}

func TestLiveChatSender(t *testing.T) {
	p := newProvider(&fake{})
	room := &live.Detail{ID: "646454278948", ChatID: "7580000000000000001"}
	ctx := context.Background()
	if err := p.LiveChatSender().SendDanmaku(ctx, room, "好"); !errors.Is(err, vod.ErrLoginRequired) {
		t.Fatalf("signed out: %v", err)
	}
	p.signed, p.self = true, &dy.User{ID: "me"}
	if err := p.LiveChatSender().SendDanmaku(ctx, room, "好"); err == nil {
		t.Fatal("sent with no page")
	}
	pg := &roomPage{reply: `{"status_code":0,"data":{"msg_id_str":"9","content":"好"}}`}
	p.UseLivePage(pg)
	if err := p.LiveChatSender().SendDanmaku(ctx, room, "好"); err != nil {
		t.Fatal(err)
	}
	if len(pg.loaded) != 1 || pg.loaded[0] != "https://live.douyin.com/646454278948" {
		t.Errorf("loaded %v", pg.loaded)
	}
	if !strings.Contains(pg.js, `["646454278948","7580000000000000001","好"]`) {
		t.Errorf("script sends to the wrong room:\n%.200s", pg.js)
	}
	pg.reply = `{"status_code":50001,"data":{}}`
	if err := p.LiveChatSender().SendDanmaku(ctx, room, "好"); err == nil || !strings.Contains(err.Error(), "禁言") {
		t.Errorf("muted: %v", err)
	}
	if err := p.LiveChatSender().SendDanmaku(ctx, &live.Detail{ID: "1"}, "好"); err == nil {
		t.Error("sent to a room with no chat id")
	}
}
