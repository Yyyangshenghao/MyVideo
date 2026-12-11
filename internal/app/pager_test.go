package app

import (
	"context"
	"errors"
	"testing"

	"myvideo/internal/site"
	"myvideo/internal/vod"
)

// syncUpdate runs what the main thread would, at once, and waits for it.
func syncUpdate(done chan struct{}) func(func()) {
	return func(f func()) { f(); done <- struct{}{} }
}

func TestRoomListPages(t *testing.T) {
	pages := [][]site.Room{{{ID: "1"}, {ID: "2"}}, {{ID: "2"}, {ID: "3"}, {ID: ""}}, {{ID: "3"}}}
	l := newRoomList(func(_ context.Context, page int) (site.RoomPage, error) {
		return site.RoomPage{Rooms: pages[page-1], HasMore: page < len(pages)}, nil
	})
	done := make(chan struct{}, 1)
	read := func() {
		page := l.page + 1
		l.pager.fetch(syncUpdate(done), func(r site.Room) string { return r.ID }, func(ctx context.Context) ([]site.Room, error) {
			p, err := l.fetch(ctx, page)
			return p.Rooms, err
		}, func(added int, err error) { l.page, l.more = page, added > 0 && page < len(pages) })
		<-done
	}
	read()
	read()
	if len(l.items) != 3 || l.items[2].ID != "3" || !l.more {
		t.Fatalf("items %v more %v", l.items, l.more)
	}
	read() // only a room held already: the list ends
	if len(l.items) != 3 || l.more {
		t.Fatalf("items %v more %v", l.items, l.more)
	}
}

func TestPagerDropsStalePage(t *testing.T) {
	l := newVideoList(nil)
	release := make(chan struct{})
	var queued func()
	update := func(f func()) { queued = f; close(release) }
	l.pager.fetch(update, func(v vod.Video) string { return v.ID }, func(context.Context) ([]vod.Video, error) {
		return []vod.Video{{ID: "old"}}, nil
	}, func(int, error) { t.Error("a stale page was handed on") })
	<-release
	l.reset() // a refresh while the page was on its way
	queued()
	if len(l.items) != 0 || l.loading {
		t.Fatalf("items %v loading %v", l.items, l.loading)
	}
	done := make(chan struct{}, 1)
	var got error
	if !l.pager.fetch(syncUpdate(done), func(v vod.Video) string { return v.ID }, func(context.Context) ([]vod.Video, error) {
		return nil, errors.New("down")
	}, func(_ int, err error) { got = err }) {
		t.Fatal("a reset list does not read again")
	}
	<-done
	if got == nil || l.err == nil {
		t.Error("the error was not kept nor handed on")
	}
}
