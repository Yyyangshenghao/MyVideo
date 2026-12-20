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
	Avatar string // the streamer's, when the list has it
	Online int64
	Area   string // the area (game) it streams in, when the list has it
	// Offline marks a room not live now, which only a list of followed
	// rooms holds; the zero value is live.
	Offline bool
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
	// ChatID is the id the room's chat goes by, when it is not ID (抖音's
	// room_id, ID being its web_rid).
	ChatID string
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

// Danmaku is one message in a room's live chat (弹幕).
type Danmaku struct {
	User   string
	Text   string
	Color  uint32  // 0xRRGGBB
	Badges []Badge // what the room shows of who said it, in the order it does
	// Emotes are the pictures of the emoji Text names inline, by the code
	// it names them with: [dog], [捂脸], 虎牙's /{dx.
	Emotes map[string]string
	// Sticker is the picture of a danmaku that is one big emoji alone (B
	// 站's 大表情), Text being its name; "" for words.
	Sticker string
}

// Badge is one mark a room's chat shows beside who said a danmaku.
type Badge struct {
	Kind  BadgeKind
	Name  string // a fan medal's or a rank's name; "" for a level
	Level int
}

// BadgeKind is what a Badge says of its wearer.
type BadgeKind uint8

const (
	BadgeLevel BadgeKind = iota + 1 // their level on the platform: 虎牙用户等级, 抖音荣誉等级, B 站荣耀等级
	BadgeFans                       // the fan medal of a streamer they wear: Name and Level
	BadgeNoble                      // a paid rank, Name: 虎牙贵族, B 站大航海
)

// DanmakuReader is a Site whose rooms' live chat can be read. The UI asks
// with a type assertion and shows danmaku only for a site that has it.
type DanmakuReader interface {
	// ReadDanmaku connects to d's chat and hands each message to on, from
	// the connection's own goroutine, until ctx ends or the connection
	// drops; it returns why it stopped.
	ReadDanmaku(ctx context.Context, d *Detail, on func(Danmaku)) error
}

// DanmakuSender is a Site that sends danmaku to a room's chat, as the
// account it is signed in to (it is a vod.Auth too).
type DanmakuSender interface {
	SendDanmaku(ctx context.Context, d *Detail, text string) error
}

// Emote is an emoji a danmaku may carry, for the picker: Code is what
// the danmaku writes it as (/{dx, [dog]) and URL its picture.
type Emote struct {
	Code, URL string
}

// EmoteLister is a DanmakuSender that lists the emoji its danmaku may
// carry, as the platform's room offers them.
type EmoteLister interface {
	LiveEmotes(ctx context.Context, d *Detail) ([]Emote, error)
}

// LiveChatReader is a platform's account (its vod.Provider) through which
// its live rooms' chat is read, where the site cannot read it alone: 抖音's
// goes through the signed client.
type LiveChatReader interface {
	LiveChatReader() DanmakuReader
}

// LiveChatSender is a platform's account (its vod.Provider) through which
// danmaku are sent to its live rooms: B 站's, signed in to see videos.
type LiveChatSender interface {
	LiveChatSender() DanmakuSender
}

// FollowLister is a Site that lists the rooms its signed-in account
// follows (it is a vod.Auth too), live ones first.
type FollowLister interface {
	Followed(ctx context.Context, page int) (RoomPage, error)
}

// HistoryLister is a Site that lists the rooms its signed-in account
// watched lately (it is a vod.Auth too), the latest first.
type HistoryLister interface {
	History(ctx context.Context, page int) (RoomPage, error)
}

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
