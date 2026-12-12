package dyvod

import (
	"context"
	"fmt"

	"myvideo/internal/dy"
	live "myvideo/internal/site"
	"myvideo/internal/vod"
)

// liveSearcher is the client's search of rooms on air.
type liveSearcher interface {
	SearchLive(keyword string) dy.Pager[dy.Video]
}

// roomSearch is a search of rooms read so far: its pager and the page it
// read last.
type roomSearch struct {
	pg   dy.Pager[dy.Video]
	page int
}

// keepRoomSearches is how many searches of rooms are read on at once.
const keepRoomSearches = 16

// SearchRooms is 抖音直播's search signed in, as the search page's 直播 tab:
// the live site searches as a visitor, whom Douyin answers 请先登录. Pages
// come in order from 1, each keyword read on where it was left.
func (p *Provider) SearchRooms(_ context.Context, keyword string, page int) (live.RoomPage, error) {
	c, ok := p.c.(liveSearcher)
	if _, signed := p.Account(); !ok || !signed {
		return live.RoomPage{}, vod.ErrLoginRequired
	}
	p.mu.Lock()
	if p.roomSearches == nil || len(p.roomSearches) >= keepRoomSearches && p.roomSearches[keyword] == nil {
		p.roomSearches = map[string]*roomSearch{}
	}
	s := p.roomSearches[keyword]
	if page <= 1 || s == nil {
		s = &roomSearch{pg: c.SearchLive(keyword)}
		p.roomSearches[keyword] = s
	}
	if page > 1 && page != s.page+1 {
		p.mu.Unlock()
		return live.RoomPage{}, fmt.Errorf("列表已过期，请刷新")
	}
	p.mu.Unlock()
	vs, err := s.pg()
	if err != nil {
		return live.RoomPage{}, verify(wrap(err), dy.SearchLiveVerifyPath(keyword))
	}
	p.mu.Lock()
	s.page = max(page, 1)
	p.mu.Unlock()
	var out live.RoomPage
	for _, v := range vs {
		if v.Live == nil || v.Live.WebRID == "" || v.Live.Ended {
			continue
		}
		out.Rooms = append(out.Rooms, live.Room{
			ID: v.Live.WebRID, Title: v.Desc, Cover: v.Cover, User: v.Author,
			Avatar: v.Avatar, Online: viewers(v.Live.Viewers),
		})
	}
	out.HasMore = len(vs) > 0
	return out, nil
}
