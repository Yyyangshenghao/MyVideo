package bilivod

import (
	"context"
	"strconv"

	"myvideo/internal/bili"
	"myvideo/internal/site"
	"myvideo/internal/vod"
)

// liveFollower is the client's list of followed live rooms.
type liveFollower interface {
	LiveFollowing(ctx context.Context, page int) ([]bili.LiveRoom, bool, error)
}

var _ site.FollowLister = (*Provider)(nil)

// Followed lists the live rooms the account follows, those on air first:
// it makes 哔哩哔哩直播's 关注, whose rooms the live site plays.
func (p *Provider) Followed(ctx context.Context, page int) (site.RoomPage, error) {
	f, ok := p.c.(liveFollower)
	if !ok || !p.c.LoggedIn() {
		return site.RoomPage{}, vod.ErrLoginRequired
	}
	rooms, more, err := f.LiveFollowing(ctx, page)
	if err != nil {
		return site.RoomPage{}, err
	}
	out := site.RoomPage{HasMore: more}
	for _, r := range rooms {
		out.Rooms = append(out.Rooms, site.Room{
			ID: strconv.FormatInt(r.RoomID, 10), Title: r.Title, Cover: r.Cover, User: r.UName,
			Avatar: r.Face, Online: r.Online, Offline: r.LiveStatus != 1,
		})
	}
	return out, nil
}
