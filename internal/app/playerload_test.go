package app

import (
	"context"
	"errors"
	"testing"

	"myvideo/internal/site"
)

// qualitySite is a live room whose qualities are as given, or fail.
type qualitySite struct {
	site.Site
	qs      []site.Quality
	err     error
	details *int // how often the detail was read
}

func (qualitySite) ID() string { return "bilibili" }
func (s qualitySite) Detail(_ context.Context, id string) (*site.Detail, error) {
	*s.details++
	return &site.Detail{ID: id, Title: "直播间"}, nil
}
func (s qualitySite) Qualities(context.Context, *site.Detail) ([]site.Quality, error) {
	return s.qs, s.err
}

// A room with no quality (Bilibili's AcceptQn empty) is an error, not a
// panic at qualities[0] that takes the whole app down.
func TestReadRoomNoQualities(t *testing.T) {
	n := 0
	d, _, _, _, err := readRoom(context.Background(), qualitySite{details: &n}, "1", nil, nil, "", "")
	if !errors.Is(err, errNoQualities) {
		t.Fatalf("err %v", err)
	}
	if d == nil {
		t.Fatal("the detail read is lost: the window keeps no title nor chat")
	}
}

// After a load whose qualities failed, the window has the detail and no
// qualities: the next load (重试) reads them instead of indexing none.
func TestReadRoomAfterQualitiesFailed(t *testing.T) {
	n := 0
	s := qualitySite{details: &n, err: errors.New("网络错误")}
	d, _, _, _, err := readRoom(context.Background(), s, "1", nil, nil, "", "")
	if err == nil || d == nil {
		t.Fatalf("first load: d %v err %v", d, err)
	}
	s.err, s.qs = nil, []site.Quality{{Name: "原画"}, {Name: "高清"}}
	d2, qs, quality, q, err := readRoom(context.Background(), s, "1", d, nil, "", "高清")
	if err != nil || d2 != d || len(qs) != 2 || quality != "高清" || q.Name != "高清" {
		t.Fatalf("retry: d %v qs %v quality %q q %v err %v", d2, qs, quality, q, err)
	}
	if n != 1 {
		t.Fatalf("detail read %d times, want once", n)
	}
}

// A chat started for a window already closed is never cancelled (OnClosed
// has run): it must not start. The load's last step starts it, and its
// answer can land after the window closed.
func TestStartChatAfterClose(t *testing.T) {
	a := &App{vods: []*vodState{{p: chatVOD{hudVOD{id: "huya"}}}}}
	pw := &playerWindow{app: a, key: "huya/1", site: hudSite{}, chat: newLiveDanmaku(&a.danmaku), closed: true}
	pw.startChat(&site.Detail{ID: "1"})
	if pw.chatCancel != nil {
		pw.chatCancel()
		t.Fatal("a chat started for a closed window")
	}
}
