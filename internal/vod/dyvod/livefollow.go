package dyvod

import (
	"context"
	"strconv"
	"strings"

	"myvideo/internal/dy"
	live "myvideo/internal/site"
	"myvideo/internal/vod"
)

// liveFollower is the client's rooms on air among those followed.
type liveFollower interface {
	FollowLive() ([]dy.Video, error)
}

var _ live.FollowLister = (*Provider)(nil)

// Followed lists the followed accounts broadcasting now, all on one page:
// Douyin lists only those on air, above its 关注 feed. It makes 抖音直播's
// 关注, whose rooms (their web_rid) the live site plays.
func (p *Provider) Followed(_ context.Context, page int) (live.RoomPage, error) {
	f, ok := p.c.(liveFollower)
	if _, signed := p.Account(); !ok || !signed {
		return live.RoomPage{}, vod.ErrLoginRequired
	}
	if page > 1 {
		return live.RoomPage{}, nil
	}
	vs, err := f.FollowLive()
	if err != nil {
		return live.RoomPage{}, p.wrap(err)
	}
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
	return out, nil
}

// LiveOnlyFollows says Followed lists only the followed on air.
func (*Provider) LiveOnlyFollows() {}

// viewers reads Douyin's count, as 41 or 1.2万.
func viewers(s string) int64 {
	mult := 1.0
	if t, ok := strings.CutSuffix(s, "万"); ok {
		s, mult = t, 1e4
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0
	}
	return int64(f * mult)
}
