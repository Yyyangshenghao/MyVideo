// Package douyin is 抖音直播, ported from Simple Live's douyin_site, signed
// with the a_bogus of package sign.
package douyin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"myvideo/internal/sign"
	"myvideo/internal/site"
)

const (
	userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/125.0.0.0 Safari/537.36 Edg/125.0.0.0"
	referer   = "https://live.douyin.com"
)

// Site is 抖音直播 as a signed-out visitor.
type Site struct {
	signer  *sign.Signer
	mu      sync.Mutex
	cookie  string
	at      time.Time
	failAt  time.Time  // when the visit last gave no cookie: not tried again within visitorRetry
	visitMu sync.Mutex // one visit at a time: the others wait for its cookie
}

const visitorRetry = 30 * time.Second

func New() *Site { return &Site{signer: sign.New(userAgent)} }

func (*Site) ID() string   { return "douyin" }
func (*Site) Name() string { return "抖音" }

// visitor is the ttwid cookie live.douyin.com gives a first visit.
func (s *Site) visitor(ctx context.Context) string {
	s.mu.Lock()
	c, at := s.cookie, s.at
	s.mu.Unlock()
	if c != "" && time.Since(at) < 12*time.Hour {
		return c
	}
	s.visitMu.Lock()
	defer s.visitMu.Unlock()
	s.mu.Lock()
	c, at, failAt := s.cookie, s.at, s.failAt
	s.mu.Unlock()
	if c != "" && time.Since(at) < 12*time.Hour || time.Since(failAt) < visitorRetry {
		return c // read while this one waited, or failed just now
	}
	fail := func() string {
		s.mu.Lock()
		s.failAt = time.Now()
		s.mu.Unlock()
		return c
	}
	_, resp, _ := site.Get(ctx, "https://live.douyin.com/", nil, map[string]string{"User-Agent": userAgent})
	if resp == nil {
		return fail()
	}
	var parts []string
	for _, ck := range resp.Cookies() {
		switch ck.Name {
		case "ttwid", "__ac_nonce", "msToken":
			parts = append(parts, ck.Name+"="+ck.Value)
		}
	}
	if len(parts) == 0 {
		return fail()
	}
	c = strings.Join(parts, "; ")
	s.mu.Lock()
	s.cookie, s.at = c, time.Now()
	s.mu.Unlock()
	return c
}

func (s *Site) headers(ctx context.Context, ref string) map[string]string {
	return map[string]string{"User-Agent": userAgent, "Referer": ref, "Cookie": s.visitor(ctx)}
}

// signed is rawURL?q with a_bogus.
func (s *Site) signed(rawURL string, q url.Values) string {
	enc := q.Encode()
	return rawURL + "?" + enc + "&a_bogus=" + url.QueryEscape(s.signer.Sign(enc, ""))
}

func webParams() url.Values {
	return url.Values{
		"aid": {"6383"}, "app_name": {"douyin_web"}, "live_id": {"1"}, "device_platform": {"web"},
		"language": {"zh-CN"}, "cookie_enabled": {"true"}, "screen_width": {"1920"}, "screen_height": {"1080"},
		"browser_language": {"zh-CN"}, "browser_platform": {"Win32"}, "browser_name": {"Edge"},
		"browser_version": {"125.0.0.0"}, "browser_online": {"true"},
	}
}

var categoryRe = regexp.MustCompile(`\{\\"pathname\\":\\"/\\",\\"categoryData.*?\]\\n`)

// unescapeRSC turns the JSON a Next.js page embeds in a JS string back
// into JSON.
func unescapeRSC(b []byte) []byte {
	s := strings.TrimSpace(string(b))
	s = strings.ReplaceAll(s, `\"`, `"`)
	s = strings.ReplaceAll(s, `\\`, `\`)
	s = strings.ReplaceAll(s, `]\n`, "")
	return []byte(s)
}

func (s *Site) Categories(ctx context.Context) ([]site.Category, error) {
	body, _, err := site.Get(ctx, "https://live.douyin.com/", nil, s.headers(ctx, referer))
	if err != nil {
		return nil, err
	}
	m := categoryRe.Find(body)
	if m == nil {
		return nil, fmt.Errorf("douyin: no categoryData in the home page")
	}
	type partition struct {
		IDStr string   `json:"id_str"`
		Type  site.Int `json:"type"`
		Title string   `json:"title"`
	}
	var r struct {
		CategoryData []struct {
			Partition    partition `json:"partition"`
			SubPartition []struct {
				Partition partition `json:"partition"`
			} `json:"sub_partition"`
		} `json:"categoryData"`
	}
	if err := json.NewDecoder(bytes.NewReader(unescapeRSC(m))).Decode(&r); err != nil {
		return nil, fmt.Errorf("douyin: categories: %w", err)
	}
	id := func(p partition) string { return p.IDStr + "," + strconv.FormatInt(int64(p.Type), 10) }
	var out []site.Category
	for _, c := range r.CategoryData {
		cid := id(c.Partition)
		cat := site.Category{ID: cid, Name: c.Partition.Title}
		cat.Children = append(cat.Children, site.SubCategory{ID: cid, Name: c.Partition.Title, ParentID: cid})
		for _, sub := range c.SubPartition {
			cat.Children = append(cat.Children, site.SubCategory{ID: id(sub.Partition), Name: sub.Partition.Title, ParentID: cid})
		}
		out = append(out, cat)
	}
	return out, nil
}

type image struct {
	URLList []string `json:"url_list"`
}

func (i image) first() string {
	if len(i.URLList) == 0 {
		return ""
	}
	return i.URLList[0]
}

func (s *Site) partition(ctx context.Context, id, typ string, page int) (site.RoomPage, error) {
	q := webParams()
	q.Set("enter_from", "link_share")
	q.Set("count", "15")
	q.Set("offset", strconv.Itoa((page-1)*15))
	q.Set("partition", id)
	q.Set("partition_type", typ)
	q.Set("req_from", "2")
	var r struct {
		StatusCode int `json:"status_code"`
		Data       struct {
			Data []struct {
				WebRID string `json:"web_rid"`
				Room   struct {
					Title     string                    `json:"title"`
					Cover     image                     `json:"cover"`
					Owner     struct{ Nickname string } `json:"owner"`
					ViewStats struct {
						DisplayValue site.Int `json:"display_value"`
					} `json:"room_view_stats"`
				} `json:"room"`
			} `json:"data"`
		} `json:"data"`
	}
	if err := site.GetJSON(ctx, s.signed("https://live.douyin.com/webcast/web/partition/detail/room/v2/", q), nil, s.headers(ctx, referer), &r); err != nil {
		return site.RoomPage{}, err
	}
	out := site.RoomPage{HasMore: len(r.Data.Data) >= 15}
	for _, d := range r.Data.Data {
		out.Rooms = append(out.Rooms, site.Room{ID: d.WebRID, Title: d.Room.Title, Cover: d.Room.Cover.first(), User: d.Room.Owner.Nickname, Online: int64(d.Room.ViewStats.DisplayValue)})
	}
	return out, nil
}

func (s *Site) CategoryRooms(ctx context.Context, sub site.SubCategory, page int) (site.RoomPage, error) {
	id, typ, ok := strings.Cut(sub.ID, ",")
	if !ok {
		return site.RoomPage{}, fmt.Errorf("douyin: bad area id %q", sub.ID)
	}
	return s.partition(ctx, id, typ, page)
}

func (s *Site) Recommend(ctx context.Context, page int) (site.RoomPage, error) {
	return s.partition(ctx, "720", "1", page)
}

func (s *Site) Search(ctx context.Context, keyword string, page int) (site.RoomPage, error) {
	q := url.Values{
		"device_platform": {"webapp"}, "aid": {"6383"}, "channel": {"channel_pc_web"}, "search_channel": {"aweme_live"},
		"keyword": {keyword}, "search_source": {"switch_tab"}, "query_correct_type": {"1"}, "is_filter_search": {"0"},
		"from_group_id": {""}, "offset": {strconv.Itoa((page - 1) * 10)}, "count": {"10"}, "pc_client_type": {"1"},
		"version_code": {"170400"}, "version_name": {"17.4.0"}, "cookie_enabled": {"true"},
		"screen_width": {"1920"}, "screen_height": {"1080"}, "browser_language": {"zh-CN"}, "browser_platform": {"Win32"},
		"browser_name": {"Edge"}, "browser_version": {"125.0.0.0"}, "browser_online": {"true"},
		"engine_name": {"Blink"}, "engine_version": {"125.0.0.0"}, "os_name": {"Windows"}, "os_version": {"10"},
		"platform": {"PC"},
	}
	h := s.headers(ctx, "https://www.douyin.com/search/"+url.PathEscape(keyword)+"?type=live")
	h["Accept"] = "application/json, text/plain, */*"
	body, _, err := site.Get(ctx, s.signed("https://www.douyin.com/aweme/v1/web/live/search/", q), nil, h)
	if err != nil {
		return site.RoomPage{}, err
	}
	if len(body) == 0 || string(body) == "blocked" {
		return site.RoomPage{}, fmt.Errorf("douyin: search is limited, try again later")
	}
	var r struct {
		StatusCode int    `json:"status_code"`
		StatusMsg  string `json:"status_msg"`
		Data       []struct {
			Lives struct {
				RawData string `json:"rawdata"`
			} `json:"lives"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return site.RoomPage{}, fmt.Errorf("douyin: search: %w", err)
	}
	// Signed out, search answers 2483 请先登录，再继续搜索吧.
	if r.StatusCode != 0 {
		return site.RoomPage{}, fmt.Errorf("抖音搜索：%s", firstNonEmpty(r.StatusMsg, strconv.Itoa(r.StatusCode)))
	}
	var out site.RoomPage
	for _, d := range r.Data {
		var raw struct {
			Title string `json:"title"`
			Cover image  `json:"cover"`
			Owner struct {
				WebRID   site.Str `json:"web_rid"`
				Nickname string   `json:"nickname"`
			} `json:"owner"`
			Stats struct {
				TotalUser site.Int `json:"total_user"`
			} `json:"stats"`
		}
		if json.Unmarshal([]byte(d.Lives.RawData), &raw) != nil || raw.Owner.WebRID == "" {
			continue
		}
		out.Rooms = append(out.Rooms, site.Room{ID: string(raw.Owner.WebRID), Title: raw.Title, Cover: raw.Cover.first(), User: raw.Owner.Nickname, Online: int64(raw.Stats.TotalUser)})
	}
	out.HasMore = len(out.Rooms) >= 10
	return out, nil
}

// streamURL is a room's stream_url.
type streamURL struct {
	FlvPullURL      map[string]string `json:"flv_pull_url"`
	HlsPullURLMap   map[string]string `json:"hls_pull_url_map"`
	LiveCoreSDKData struct {
		PullData struct {
			StreamData string `json:"stream_data"`
			Options    struct {
				Qualities []struct {
					Name   string `json:"name"`
					SDKKey string `json:"sdk_key"`
					Level  int    `json:"level"`
				} `json:"qualities"`
			} `json:"options"`
		} `json:"pull_data"`
	} `json:"live_core_sdk_data"`
}

func (s *Site) Detail(ctx context.Context, roomID string) (*site.Detail, error) {
	q := webParams()
	q.Set("web_rid", roomID)
	q.Set("enter_from", "web_live")
	var r struct {
		StatusCode int `json:"status_code"`
		Data       struct {
			Data []struct {
				IDStr     string    `json:"id_str"`
				Status    int       `json:"status"`
				Title     string    `json:"title"`
				Cover     image     `json:"cover"`
				StreamURL streamURL `json:"stream_url"`
				ViewStats struct {
					DisplayValue site.Int `json:"display_value"`
				} `json:"room_view_stats"`
				Owner struct {
					Nickname    string `json:"nickname"`
					AvatarThumb image  `json:"avatar_thumb"`
					Signature   string `json:"signature"`
				} `json:"owner"`
			} `json:"data"`
			User struct {
				Nickname    string `json:"nickname"`
				AvatarThumb image  `json:"avatar_thumb"`
			} `json:"user"`
		} `json:"data"`
	}
	if err := site.GetJSON(ctx, s.signed("https://live.douyin.com/webcast/room/web/enter/", q), nil, s.headers(ctx, "https://live.douyin.com/"+roomID), &r); err != nil {
		return nil, err
	}
	if len(r.Data.Data) == 0 {
		return nil, fmt.Errorf("douyin: room %s not found (status %d)", roomID, r.StatusCode)
	}
	room := r.Data.Data[0]
	live := room.Status == 2
	d := &site.Detail{
		ID:     roomID,
		Title:  room.Title,
		User:   firstNonEmpty(room.Owner.Nickname, r.Data.User.Nickname),
		Avatar: firstNonEmpty(room.Owner.AvatarThumb.first(), r.Data.User.AvatarThumb.first()),
		Live:   live,
		URL:    "https://live.douyin.com/" + roomID,
		Intro:  room.Owner.Signature,
	}
	if live {
		d.Cover = room.Cover.first()
		d.Online = int64(room.ViewStats.DisplayValue)
		su := room.StreamURL
		d.Data = &su
	}
	return d, nil
}

func (s *Site) Qualities(ctx context.Context, d *site.Detail) ([]site.Quality, error) {
	su, _ := d.Data.(*streamURL)
	if !d.Live || su == nil {
		return nil, site.ErrOffline
	}
	type level struct {
		q     site.Quality
		level int
	}
	var out []level
	pd := su.LiveCoreSDKData.PullData
	if strings.HasPrefix(pd.StreamData, "{") {
		var sd struct {
			Data map[string]struct {
				Main struct {
					Flv string `json:"flv"`
					Hls string `json:"hls"`
				} `json:"main"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(pd.StreamData), &sd); err != nil {
			return nil, fmt.Errorf("douyin: stream_data: %w", err)
		}
		for _, q := range pd.Options.Qualities {
			m := sd.Data[q.SDKKey].Main
			urls := nonEmpty(m.Flv, m.Hls)
			if len(urls) > 0 {
				out = append(out, level{site.Quality{Name: q.Name, Data: urls}, q.Level})
			}
		}
	} else {
		flv, hls := sortedValues(su.FlvPullURL), sortedValues(su.HlsPullURLMap)
		for _, q := range pd.Options.Qualities {
			var urls []string
			if i := len(flv) - q.Level; i >= 0 && i < len(flv) {
				urls = append(urls, flv[i])
			}
			if i := len(hls) - q.Level; i >= 0 && i < len(hls) {
				urls = append(urls, hls[i])
			}
			if len(urls) > 0 {
				out = append(out, level{site.Quality{Name: q.Name, Data: urls}, q.Level})
			}
		}
	}
	if len(out) == 0 {
		return nil, site.ErrOffline
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].level > out[j].level })
	qs := make([]site.Quality, len(out))
	for i, l := range out {
		qs[i] = l.q
	}
	return qs, nil
}

// sortedValues is m's values best first, as the API keys them FULL_HD1,
// HD1, SD1, SD2: sorted by key.
func sortedValues(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, m[k])
	}
	return out
}

func (s *Site) Stream(ctx context.Context, d *site.Detail, q site.Quality) (site.Stream, error) {
	urls, _ := q.Data.([]string)
	if len(urls) == 0 {
		return site.Stream{}, site.ErrOffline
	}
	out := make([]string, len(urls))
	for i, u := range urls {
		out[i] = site.HTTPS(u)
	}
	return site.Stream{URLs: out, Headers: map[string]string{"User-Agent": userAgent, "Referer": referer}}, nil
}

func (s *Site) LiveStatus(ctx context.Context, roomID string) (bool, error) {
	d, err := s.Detail(ctx, roomID)
	if err != nil {
		return false, err
	}
	return d.Live, nil
}

func nonEmpty(vals ...string) []string {
	var out []string
	for _, v := range vals {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
