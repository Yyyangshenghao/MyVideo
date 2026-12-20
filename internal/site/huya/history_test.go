package huya

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

// historyEntry is one room of a 观看历史 page: the anchor, then the live.
func historyEntry(room int64, nick, avatar, title string, live bool) func(*tarsWriter) {
	return func(w *tarsWriter) {
		w.structure(1, func(w *tarsWriter) {
			w.string(nick, 1)
			w.string(avatar, 2)
		})
		w.structure(2, func(w *tarsWriter) {
			if live {
				w.int(1, 0)
			} else {
				w.int(0, 0)
			}
			w.int(room, 1)
			w.string(title, 2)
		})
	}
}

func TestParseHistory(t *testing.T) {
	body := tupReply(0, func(w *tarsWriter) {
		w.structList(1,
			historyEntry(10188, "A", "http://x/a.jpg", "在播", true),
			historyEntry(0, "无房间", "", "", true), // dropped
			historyEntry(798, "B", "https://x/b.jpg", "", false))
		w.int(1, 2)
		w.string("ctx2", 3)
	})
	p, next, err := parseHistory(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Rooms) != 2 || !p.HasMore || next != "ctx2" {
		t.Fatalf("page = %+v, next %q", p, next)
	}
	a, b := p.Rooms[0], p.Rooms[1]
	if a.ID != "10188" || a.Title != "在播" || a.User != "A" || a.Offline || a.Avatar != "https://x/a.jpg" {
		t.Errorf("a = %+v", a)
	}
	if b.ID != "798" || b.Title != "B" || !b.Offline { // no title: the nickname
		t.Errorf("b = %+v", b)
	}

	// More, but no context to go on from: the end.
	p, _, err = parseHistory(tupReply(0, func(w *tarsWriter) {
		w.structList(1, historyEntry(1, "A", "", "t", true))
		w.int(1, 2)
	}))
	if err != nil || p.HasMore {
		t.Errorf("no context: %+v, %v", p, err)
	}

	_, _, err = parseHistory(tupReply(-1, func(w *tarsWriter) { w.string("未登录", 0) }))
	if err == nil || !strings.Contains(err.Error(), "未登录") {
		t.Errorf("error code: %v", err)
	}
	if _, _, err := parseHistory([]byte{1, 2}); err == nil {
		t.Error("short body: no error")
	}
}

// History pages on by the context the page before it gave, and a page
// asked out of order is the end.
func TestHistoryPages(t *testing.T) {
	var asked []string
	useFake(t, func(r *http.Request, body []byte) *http.Response {
		if r.URL.Host != "wup.huya.com" {
			return nil
		}
		if r.Header.Get("Cookie") == "" {
			t.Error("no cookie sent")
		}
		if bytes.Contains(body, []byte("ctx2")) {
			asked = append(asked, "2")
			return reply(200, string(tupReply(0, func(w *tarsWriter) {
				w.structList(1, historyEntry(2, "二", "", "t2", true))
			})), nil)
		}
		asked = append(asked, "1")
		return reply(200, string(tupReply(0, func(w *tarsWriter) {
			w.structList(1, historyEntry(1, "一", "", "t1", true))
			w.int(1, 2)
			w.string("ctx2", 3)
		})), nil)
	})
	s := New()
	ctx := context.Background()
	if _, err := s.History(ctx, 1); !errors.Is(err, ErrLoginRequired) {
		t.Fatalf("signed out: %v", err)
	}
	s.sess = &session{Cookies: map[string]string{"yyuid": "42", "guid": "g"}}

	p1, err := s.History(ctx, 1)
	if err != nil || len(p1.Rooms) != 1 || p1.Rooms[0].ID != "1" || !p1.HasMore {
		t.Fatalf("page 1 = %+v, %v", p1, err)
	}
	p2, err := s.History(ctx, 2)
	if err != nil || len(p2.Rooms) != 1 || p2.Rooms[0].ID != "2" || p2.HasMore {
		t.Fatalf("page 2 = %+v, %v", p2, err)
	}
	p3, err := s.History(ctx, 3)
	if err != nil || len(p3.Rooms) != 0 {
		t.Fatalf("page 3 = %+v, %v", p3, err)
	}
	if strings.Join(asked, ",") != "1,2" {
		t.Errorf("asked %v", asked)
	}
}
