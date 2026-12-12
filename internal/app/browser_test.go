package app

import (
	"reflect"
	"testing"

	"myvideo/internal/site"
)

func TestRoomSectionRows(t *testing.T) {
	rs := []site.Room{
		{ID: "a"},                // live
		{ID: "b", Offline: true}, // off air
		{ID: "s", Offline: true}, // 特别关注, off air
		{ID: "c"},                // live
		{ID: "d"},                // live
	}
	special := func(r site.Room) bool { return r.ID == "s" }
	got := roomSectionRows(rs, 2, special)
	want := []roomRow{
		{head: "特别关注", n: 1}, {rooms: []int{2}},
		{head: "直播中", n: 3}, {rooms: []int{0, 3}}, {rooms: []int{4}},
		{head: "未开播", n: 1}, {rooms: []int{1}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("rows = %+v, want %+v", got, want)
	}
	if got := roomSectionRows(rs[:1], 4, special); len(got) != 2 || got[0].head != "直播中" {
		t.Fatalf("one live room: %+v", got)
	}
}
