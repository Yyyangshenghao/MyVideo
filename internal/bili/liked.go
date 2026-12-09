package bili

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// selfMID is the signed-in account's mid, read from nav when the session
// does not carry it.
func (c *Client) selfMID(ctx context.Context) (int64, error) {
	if err := c.requireLogin(); err != nil {
		return 0, err
	}
	if mid := c.CurrentAccount().MID; mid > 0 {
		return mid, nil
	}
	acc, ok, err := c.NavAccount(ctx)
	if err != nil {
		return 0, err
	}
	if !ok || acc.MID <= 0 {
		return 0, errNotLoggedIn
	}
	return acc.MID, nil
}

// LikedVideos fetches the videos the signed-in user liked lately
// (/x/space/like/video), the latest first. Bilibili keeps only the recent
// ones and gives them in one page.
func (c *Client) LikedVideos(ctx context.Context) ([]Video, error) {
	mid, err := c.selfMID(ctx)
	if err != nil {
		return nil, err
	}
	params := map[string]string{"vmid": strconv.FormatInt(mid, 10)}
	ref := "https://space.bilibili.com/" + strconv.FormatInt(mid, 10)
	data, _, err := c.getAPI(ctx, "/x/space/like/video", params, false, ref)
	if err != nil {
		return nil, err
	}
	var payload struct {
		List []struct {
			AID      flexInt64 `json:"aid"`
			BVID     string    `json:"bvid"`
			Title    string    `json:"title"`
			Pic      string    `json:"pic"`
			Desc     string    `json:"desc"`
			Duration flexInt64 `json:"duration"`
			PubDate  flexInt64 `json:"pubdate"`
			Owner    struct {
				MID  flexInt64 `json:"mid"`
				Name string    `json:"name"`
				Face string    `json:"face"`
			} `json:"owner"`
			Stat struct {
				View    flexInt64 `json:"view"`
				Danmaku flexInt64 `json:"danmaku"`
				Like    flexInt64 `json:"like"`
			} `json:"stat"`
		} `json:"list"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, err
	}
	out := make([]Video, 0, len(payload.List))
	for _, it := range payload.List {
		bvid := strings.TrimSpace(it.BVID)
		if bvid == "" {
			continue
		}
		var pub time.Time
		if it.PubDate > 0 {
			pub = time.Unix(int64(it.PubDate), 0)
		}
		out = append(out, Video{
			AID:      int64(it.AID),
			BVID:     bvid,
			Title:    cleanHTMLText(it.Title),
			Cover:    NormalizeImageURL(it.Pic),
			Desc:     strings.TrimSpace(it.Desc),
			Duration: time.Duration(int64(it.Duration)) * time.Second,
			PubDate:  pub,
			Owner: Author{
				MID:    int64(it.Owner.MID),
				Name:   strings.TrimSpace(it.Owner.Name),
				Avatar: NormalizeImageURL(it.Owner.Face),
			},
			Stat: Stat{View: int64(it.Stat.View), Danmaku: int64(it.Stat.Danmaku), Like: int64(it.Stat.Like)},
		})
	}
	return out, nil
}
