package huya

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"

	"myvideo/internal/site"
)

const followPageSize = 30

// Followed lists the rooms the account follows, as the web's 我的订阅
// does: live ones first.
func (s *Site) Followed(ctx context.Context, page int) (site.RoomPage, error) {
	ss := s.session()
	uid := ss.uid()
	if uid == 0 {
		return site.RoomPage{}, ErrLoginRequired
	}
	q := url.Values{"do": {"subscribeList"}, "uid": {strconv.FormatInt(uid, 10)}, "page": {strconv.Itoa(page)}, "pageSize": {strconv.Itoa(followPageSize)}}
	body, _, err := site.Get(ctx, "https://fw.huya.com/dispatch", q, map[string]string{"Cookie": ss.cookieHeader(), "Referer": "https://i.huya.com/"})
	if err != nil {
		return site.RoomPage{}, err
	}
	return parseFollowed(body)
}

func parseFollowed(body []byte) (site.RoomPage, error) {
	var r struct {
		Status  site.Int `json:"status"`
		Message string   `json:"message"`
		Result  struct {
			Page      site.Int `json:"page"`
			TotalPage site.Int `json:"totalPage"`
			List      []struct {
				Nick        string   `json:"nick"`
				Screenshot  string   `json:"screenshot"`
				Avatar180   string   `json:"avatar180"`
				Intro       string   `json:"intro"`
				TotalCount  site.Int `json:"totalCount"`
				IsLive      bool     `json:"isLive"`
				ProfileRoom site.Str `json:"profileRoom"`
				GameName    string   `json:"gameName"`
				GameFull    string   `json:"gameFullName"`
			} `json:"list"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return site.RoomPage{}, fmt.Errorf("huya: subscribeList: %w", err)
	}
	if r.Status != 1000 {
		if r.Status == 1401 { // 未登录: the cookies ran out
			return site.RoomPage{}, ErrLoginRequired
		}
		return site.RoomPage{}, fmt.Errorf("huya: subscribeList: %d %s", r.Status, r.Message)
	}
	res := r.Result
	out := site.RoomPage{HasMore: res.Page < res.TotalPage}
	for _, d := range res.List {
		pic := d.Screenshot
		if pic == "" {
			pic = d.Avatar180
		}
		out.Rooms = append(out.Rooms, site.Room{ID: string(d.ProfileRoom), Title: firstNonEmpty(d.Intro, d.Nick), Cover: cover(pic), User: d.Nick, Avatar: site.HTTPS(d.Avatar180), Online: int64(d.TotalCount), Offline: !d.IsLive, Area: firstNonEmpty(d.GameFull, d.GameName)})
	}
	return out, nil
}
