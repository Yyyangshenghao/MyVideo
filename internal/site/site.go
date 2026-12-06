// Package site is what MyVideo knows of a live-streaming platform: its
// categories, the rooms in them, search, and a room's streams. Each platform
// implements Site; the interface follows Simple Live's LiveSite.
package site

import (
	"context"
	"errors"
)

// Category is a top-level area, as 网游 or 娱乐, and the areas under it.
type Category struct {
	ID       string
	Name     string
	Children []SubCategory
}

// SubCategory is an area rooms are listed under, as 英雄联盟.
type SubCategory struct {
	ID       string
	Name     string
	ParentID string
	Pic      string
}

// Room is a room as a list shows it.
type Room struct {
	ID     string
	Title  string
	Cover  string
	User   string
	Online int64
}

// RoomPage is one page of a list of rooms.
type RoomPage struct {
	Rooms   []Room
	HasMore bool
}

// Detail is a room as its player needs it. Data holds what the site needs
// again to list its streams.
type Detail struct {
	ID     string
	Title  string
	Cover  string
	User   string
	Avatar string
	Online int64
	Live   bool
	URL    string
	Intro  string
	Data   any
}

// Quality is one of a room's qualities, as 原画 or 蓝光. Data is the site's
// own key for it.
type Quality struct {
	Name string
	Data any
}

// Stream is where a quality plays: its lines, best first, and the headers
// each request needs.
type Stream struct {
	URLs    []string
	Headers map[string]string
}

// ErrOffline is returned for the streams of a room that is not live.
var ErrOffline = errors.New("site: the room is not live")

// Site is one platform.
type Site interface {
	ID() string   // stable key, as "bilibili"
	Name() string // shown name, as "哔哩哔哩"
	Categories(ctx context.Context) ([]Category, error)
	CategoryRooms(ctx context.Context, sub SubCategory, page int) (RoomPage, error)
	Recommend(ctx context.Context, page int) (RoomPage, error)
	Search(ctx context.Context, keyword string, page int) (RoomPage, error)
	Detail(ctx context.Context, roomID string) (*Detail, error)
	Qualities(ctx context.Context, d *Detail) ([]Quality, error)
	Stream(ctx context.Context, d *Detail, q Quality) (Stream, error)
	LiveStatus(ctx context.Context, roomID string) (bool, error)
}
