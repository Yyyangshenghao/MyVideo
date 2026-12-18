package bili

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// A connection that goes silent (half open: heartbeats still go out with no
// error) must be given up, so the chat connects again rather than stand
// still for ever.
func TestReadLiveGivesUpWhenSilent(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		<-release // says nothing, and never closes
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	done := make(chan struct{})
	go func() {
		readLive(context.Background(), conn, 200*time.Millisecond, nil)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("readLive still waiting on a silent connection")
	}
}

// The idle limit outlasts the heartbeat replies, so a live room that is
// merely quiet is not dropped.
func TestLiveReadIdleOutlastsHeartbeat(t *testing.T) {
	if liveReadIdle <= 2*liveHeartbeatInterval {
		t.Fatalf("liveReadIdle %v, heartbeat every %v", liveReadIdle, liveHeartbeatInterval)
	}
}
