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
		return live.RoomPage{}, verify(p.wrap(err), dy.SearchLiveVerifyPath(keyword))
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

// userSearcher is the client's search of accounts.
type userSearcher interface {
	SearchUsers(keyword string) ([]dy.User, error)
}

// SearchUsers is the search's 用户 tab: the accounts found first, and the
// room each is on air in, if any. Douyin's page lists one page of them.
func (p *Provider) SearchUsers(_ context.Context, keyword, cursor string) (vod.UserPage, error) {
	c, ok := p.c.(userSearcher)
	if !ok || cursor != "" {
		return vod.UserPage{}, nil
	}
	us, err := c.SearchUsers(keyword)
	if err != nil {
		return vod.UserPage{}, p.wrap(err)
	}
	var out vod.UserPage
	for _, u := range us {
		if u.ID != "" {
			out.Users = append(out.Users, searchUser(u))
		}
	}
	return out, nil
}

// searchUser is an account a search found, as the app lists it.
func searchUser(u dy.User) vod.User {
	x := vod.User{Author: vod.Author{ID: u.ID, Name: u.Name, Avatar: u.Avatar}, Followers: int64(u.Followers), Videos: int64(u.Works), Sign: u.Signature}
	if u.Live != nil && u.Live.Live != nil && !u.Live.Live.Ended {
		x.LiveRoom = u.Live.Live.WebRID
	}
	return x
}

// generalSearcher is the client's 综合: the videos, and the accounts it
// puts atop them, of one read.
type generalSearcher interface {
	SearchGeneral(keyword string, top func([]dy.TopUser)) dy.Pager[dy.Video]
}

// generalSearch is a read of 综合's first page under way, which SearchTop
// and Search (the cards atop, the videos) each take once: the app asks the
// two at once, and Douyin is asked once for both.
type generalSearch struct {
	done                   chan struct{}
	tops                   []vod.Top
	first                  vod.Page
	err                    error
	topsTaken, videosTaken bool
}

func (g *generalSearch) wait(ctx context.Context, take func() (vod.Page, error)) (vod.Page, error) {
	select {
	case <-g.done:
		return take()
	case <-ctx.Done():
		return vod.Page{}, ctx.Err()
	}
}

// general is the read of 综合's first page for keyword that fresh says is
// still to be taken by its caller, or a new one; take marks it taken.
// Taken by both, it is let go: asked again, the search is read anew.
func (p *Provider) general(keyword string, fresh func(*generalSearch) bool, take func(*generalSearch)) *generalSearch {
	p.mu.Lock()
	defer p.mu.Unlock()
	g := p.generals[keyword]
	if g == nil || !fresh(g) {
		if p.generals == nil || len(p.generals) >= keepRoomSearches {
			p.generals = map[string]*generalSearch{}
		}
		g = &generalSearch{done: make(chan struct{})}
		p.generals[keyword] = g
		c := p.c.(generalSearcher)
		go func() {
			defer close(g.done)
			var users []dy.TopUser
			pg, err := p.videoPage("", func() dy.Pager[dy.Video] {
				return c.SearchGeneral(keyword, func(us []dy.TopUser) { users = us })
			})
			g.first, g.err = pg, verify(err, dy.GeneralVerifyPath(keyword))
			for _, u := range users {
				g.tops = append(g.tops, vod.Top{User: &vod.TopUser{User: searchUser(u.User), Note: u.Note, Videos: p.keep(u.Videos)}})
			}
		}()
	}
	take(g)
	if g.topsTaken && g.videosTaken {
		delete(p.generals, keyword)
	}
	return g
}

// SearchTop is the accounts Douyin's 综合 puts atop the videos for
// keyword, as its own ranking picks them: a search for a creator shows
// the creator. It is read with Search's first page, once for both.
func (p *Provider) SearchTop(ctx context.Context, keyword string) ([]vod.Top, error) {
	if _, ok := p.c.(generalSearcher); !ok {
		return nil, nil
	}
	g := p.general(keyword, func(g *generalSearch) bool { return !g.topsTaken }, func(g *generalSearch) { g.topsTaken = true })
	select {
	case <-g.done:
		return g.tops, g.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// filterSearcher is the client's search of videos with the page's filters.
type filterSearcher interface {
	SearchBy(keyword, sort, duration string) dy.Pager[dy.Video]
}

// The search page's sorts and lengths, as the web's.
var (
	searchSorts     = []vod.SearchOption{{ID: "", Name: "综合排序"}, {ID: "1", Name: "最多点赞"}, {ID: "2", Name: "最新发布"}}
	searchDurations = []vod.SearchOption{{ID: "", Name: "全部时长"}, {ID: "0-1", Name: "1分钟以下"}, {ID: "1-5", Name: "1-5分钟"}, {ID: "5-10000", Name: "5分钟以上"}}
)

func (p *Provider) SearchSorts() []vod.SearchOption     { return searchSorts }
func (p *Provider) SearchDurations() []vod.SearchOption { return searchDurations }

func (p *Provider) SearchFiltered(ctx context.Context, keyword string, f vod.SearchFilter, cursor string) (vod.Page, error) {
	c, ok := p.c.(filterSearcher)
	if !ok || f == (vod.SearchFilter{}) {
		return p.Search(ctx, keyword, cursor)
	}
	pg, err := p.videoPage(cursor, func() dy.Pager[dy.Video] { return c.SearchBy(keyword, f.Sort, f.Duration) })
	return pg, verify(err, dy.SearchByVerifyPath(keyword, f.Sort, f.Duration))
}
