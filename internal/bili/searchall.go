package bili

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// SearchTop is one card the web's 综合 puts atop the videos for a query,
// as Bilibili's own ranking picks it: an uploader with their latest videos,
// a season, or a room on air. Exactly one is set.
type SearchTop struct {
	User   *TopUser
	Season *TopSeason
	Room   *LiveRoom
}

// TopUser is an uploader 综合 puts atop: who they are, what Bilibili
// verified them as (知名UP主…), and their latest videos.
type TopUser struct {
	SearchUser
	Note   string
	Videos []Video
}

// TopSeason is a season 综合 puts atop, with what its card says of it.
type TopSeason struct {
	PGCSeason
	Styles  string // 科幻/奇幻
	PubTime time.Time
	PubText string // what it says in place of PubTime, as 敬请期待
	Raters  int64  // how many rated it, for its Score
}

// SearchAll is the web's 综合 for keyword: the cards it puts atop, in its
// order. The videos under them are Search's first page.
func (c *Client) SearchAll(ctx context.Context, keyword string) ([]SearchTop, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, nil
	}
	data, _, err := c.getAPI(ctx, "/x/web-interface/wbi/search/all/v2", map[string]string{"keyword": keyword, "page": "1"}, true, searchReferer)
	if err != nil || len(data) == 0 || string(data) == "null" {
		return nil, err
	}
	var payload struct {
		Result []struct {
			Type string            `json:"result_type"`
			Data []json.RawMessage `json:"data"`
		} `json:"result"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, err
	}
	var out []SearchTop
	for _, group := range payload.Result {
		for _, raw := range group.Data {
			var top SearchTop
			switch group.Type {
			case "bili_user":
				top.User = searchTopUser(raw)
			case "media_bangumi", "media_ft":
				top.Season = searchTopSeason(raw)
			case "live_room":
				top.Room = searchTopRoom(raw)
			}
			if top.User != nil || top.Season != nil || top.Room != nil {
				out = append(out, top)
			}
		}
	}
	return out, nil
}

func searchTopUser(raw json.RawMessage) *TopUser {
	var u struct {
		MID      flexInt64 `json:"mid"`
		Uname    string    `json:"uname"`
		UPic     string    `json:"upic"`
		USign    string    `json:"usign"`
		Fans     flexInt64 `json:"fans"`
		Videos   flexInt64 `json:"videos"`
		Level    flexInt64 `json:"level"`
		IsLive   flexInt64 `json:"is_live"`
		RoomID   flexInt64 `json:"room_id"`
		Official struct {
			Desc string `json:"desc"`
		} `json:"official_verify"`
		Res []struct {
			AID      flexInt64 `json:"aid"`
			BVID     string    `json:"bvid"`
			Title    string    `json:"title"`
			Pic      string    `json:"pic"`
			Play     flexInt64 `json:"play"`
			DM       flexInt64 `json:"dm"`
			Duration string    `json:"duration"`
			PubDate  flexInt64 `json:"pubdate"`
		} `json:"res"`
	}
	if json.Unmarshal(raw, &u) != nil || u.MID <= 0 {
		return nil
	}
	top := &TopUser{SearchUser: SearchUser{
		MID: int64(u.MID), Name: cleanHTMLText(u.Uname), Avatar: NormalizeImageURL(u.UPic), Sign: strings.TrimSpace(u.USign),
		Fans: int64(u.Fans), Videos: int64(u.Videos), Level: int(u.Level),
	}, Note: strings.TrimSpace(u.Official.Desc)}
	if u.IsLive == 1 {
		top.LiveRoom = int64(u.RoomID)
	}
	for _, v := range u.Res {
		if v.BVID == "" {
			continue
		}
		var pub time.Time
		if v.PubDate > 0 {
			pub = time.Unix(int64(v.PubDate), 0)
		}
		top.Videos = append(top.Videos, Video{
			AID: int64(v.AID), BVID: v.BVID, Title: cleanHTMLText(v.Title), Cover: NormalizeImageURL(v.Pic),
			Duration: parseClockDuration(v.Duration), PubDate: pub,
			Owner: Author{MID: top.MID, Name: top.Name, Avatar: top.Avatar},
			Stat:  Stat{View: int64(v.Play), Danmaku: int64(v.DM)},
		})
	}
	return top
}

func searchTopSeason(raw json.RawMessage) *TopSeason {
	var s struct {
		SeasonID   flexInt64 `json:"season_id"`
		MediaID    flexInt64 `json:"media_id"`
		Title      string    `json:"title"`
		Cover      string    `json:"cover"`
		IndexShow  string    `json:"index_show"`
		TypeName   string    `json:"season_type_name"`
		Areas      string    `json:"areas"`
		Styles     string    `json:"styles"`
		Desc       string    `json:"desc"`
		PubTime    flexInt64 `json:"pubtime"`
		FixPubTime string    `json:"fix_pubtime_str"`
		Score      struct {
			Score float64   `json:"score"`
			Users flexInt64 `json:"user_count"`
		} `json:"media_score"`
		Badges []struct {
			Text string `json:"text"`
		} `json:"badges"`
	}
	if json.Unmarshal(raw, &s) != nil || s.SeasonID <= 0 {
		return nil
	}
	top := &TopSeason{PGCSeason: PGCSeason{
		SeasonID: int64(s.SeasonID), MediaID: int64(s.MediaID), Title: cleanHTMLText(s.Title), Cover: NormalizeImageURL(s.Cover),
		IndexShow: strings.TrimSpace(s.IndexShow), Evaluate: strings.TrimSpace(s.Desc), Areas: strings.TrimSpace(s.Areas),
		SeasonType: strings.TrimSpace(s.TypeName),
	}, Styles: strings.TrimSpace(s.Styles), PubText: strings.TrimSpace(s.FixPubTime)}
	if len(s.Badges) > 0 {
		top.Badge = strings.TrimSpace(s.Badges[0].Text)
	}
	if s.Score.Score > 0 {
		top.Score = strconv.FormatFloat(s.Score.Score, 'f', 1, 64)
		top.Raters = int64(s.Score.Users)
	}
	if s.PubTime > 0 {
		top.PubTime = time.Unix(int64(s.PubTime), 0)
	}
	return top
}

func searchTopRoom(raw json.RawMessage) *LiveRoom {
	var r struct {
		RoomID    flexInt64 `json:"roomid"`
		UID       flexInt64 `json:"uid"`
		Title     string    `json:"title"`
		UName     string    `json:"uname"`
		UFace     string    `json:"uface"`
		UserCover string    `json:"user_cover"`
		Cover     string    `json:"cover"`
		CateName  string    `json:"cate_name"`
		Online    flexInt64 `json:"online"`
		Status    flexInt64 `json:"live_status"`
	}
	if json.Unmarshal(raw, &r) != nil || r.RoomID <= 0 || r.Status != 1 {
		return nil
	}
	cover := r.UserCover
	if cover == "" {
		cover = r.Cover
	}
	return &LiveRoom{
		RoomID: int64(r.RoomID), UID: int64(r.UID), Title: cleanHTMLText(r.Title), UName: cleanHTMLText(r.UName),
		Face: NormalizeImageURL(r.UFace), Cover: NormalizeImageURL(cover), AreaName: strings.TrimSpace(r.CateName),
		Online: int64(r.Online), LiveStatus: 1,
	}
}
