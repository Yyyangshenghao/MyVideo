// Package bilibili is 哔哩哔哩直播, ported from Simple Live's bilibili_site.
package bilibili

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"myvideo/internal/site"
)

const referer = "https://live.bilibili.com/"

// Site is 哔哩哔哩直播, signed out.
type Site struct {
	mu             sync.Mutex
	buvid3, buvid4 string
	imgKey, subKey string
	keysAt         time.Time
	accessID       string
	accessAt       time.Time // when accessID was last read, found or not
}

func New() *Site { return &Site{} }

func (*Site) ID() string   { return "bilibili" }
func (*Site) Name() string { return "哔哩哔哩" }

// envelope is every API's answer.
type envelope[T any] struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Msg     string `json:"msg"`
	Data    T      `json:"data"`
}

func (e *envelope[T]) err(what string) error {
	if e.Code == 0 {
		return nil
	}
	return &apiError{what: what, code: e.Code, msg: e.Message + e.Msg}
}

// apiError is an API's answer of a code other than 0.
type apiError struct {
	what string
	code int
	msg  string
}

func (e *apiError) Error() string { return fmt.Sprintf("bilibili: %s: %d %s", e.what, e.code, e.msg) }

// riskBlocked is the code of a read Bilibili's risk control held back.
const riskBlocked = -352

func isRiskBlocked(err error) bool {
	var e *apiError
	return errors.As(err, &e) && e.code == riskBlocked
}

func (s *Site) headers(ctx context.Context) map[string]string {
	s.mu.Lock()
	b3, b4 := s.buvid3, s.buvid4
	s.mu.Unlock()
	if b3 == "" {
		var r envelope[struct {
			B3 string `json:"b_3"`
			B4 string `json:"b_4"`
		}]
		if site.GetJSON(ctx, "https://api.bilibili.com/x/frontend/finger/spi", nil, map[string]string{"Referer": referer}, &r) == nil && r.Data.B3 != "" {
			b3, b4 = r.Data.B3, r.Data.B4
			s.mu.Lock()
			s.buvid3, s.buvid4 = b3, b4
			s.mu.Unlock()
		}
	}
	h := map[string]string{"Referer": referer}
	if b3 != "" {
		h["Cookie"] = "buvid3=" + b3 + ";buvid4=" + b4 + ";"
	}
	return h
}

func (s *Site) get(ctx context.Context, what, rawURL string, q url.Values, out interface{ err(string) error }) error {
	if err := site.GetJSON(ctx, rawURL, q, s.headers(ctx), out); err != nil {
		return err
	}
	return out.err(what)
}

type area struct {
	ID   site.Str `json:"id"`
	Name string   `json:"name"`
	List []struct {
		ID       site.Str `json:"id"`
		Name     string   `json:"name"`
		ParentID site.Str `json:"parent_id"`
		Pic      string   `json:"pic"`
	} `json:"list"`
}

func (s *Site) Categories(ctx context.Context) ([]site.Category, error) {
	var r envelope[[]area]
	if err := s.get(ctx, "areas", "https://api.live.bilibili.com/room/v1/Area/getList", url.Values{"need_entrance": {"1"}, "parent_id": {"0"}}, &r); err != nil {
		return nil, err
	}
	out := make([]site.Category, 0, len(r.Data))
	for _, a := range r.Data {
		c := site.Category{ID: string(a.ID), Name: a.Name}
		for _, sub := range a.List {
			pic := sub.Pic
			if pic != "" {
				pic = site.HTTPS(pic) + "@100w.png"
			}
			c.Children = append(c.Children, site.SubCategory{ID: string(sub.ID), Name: sub.Name, ParentID: string(sub.ParentID), Pic: pic})
		}
		out = append(out, c)
	}
	return out, nil
}

type listRoom struct {
	RoomID site.Str `json:"roomid"`
	Title  string   `json:"title"`
	Cover  string   `json:"cover"`
	UName  string   `json:"uname"`
	Online site.Int `json:"online"`
}

func rooms(list []listRoom) []site.Room {
	out := make([]site.Room, 0, len(list))
	for _, r := range list {
		cover := site.HTTPS(r.Cover)
		if cover != "" {
			cover += "@400w.jpg"
		}
		out = append(out, site.Room{ID: string(r.RoomID), Title: stripEm(r.Title), Cover: cover, User: stripEm(r.UName), Online: int64(r.Online)})
	}
	return out
}

func (s *Site) CategoryRooms(ctx context.Context, sub site.SubCategory, page int) (site.RoomPage, error) {
	q := url.Values{"platform": {"web"}, "parent_area_id": {sub.ParentID}, "area_id": {sub.ID}, "sort_type": {""}, "page": {strconv.Itoa(page)}, "w_webid": {s.webID(ctx)}}
	if err := s.sign(ctx, q); err != nil {
		return site.RoomPage{}, err
	}
	var r envelope[struct {
		HasMore int        `json:"has_more"`
		List    []listRoom `json:"list"`
	}]
	if err := s.get(ctx, "area rooms", "https://api.live.bilibili.com/xlive/web-interface/v1/second/getList", q, &r); err != nil {
		if isRiskBlocked(err) {
			// Signed out, the web's list is held back (-352, seen 2026-12-20):
			// the older list, unsigned, still answers.
			return s.areaRoomsV3(ctx, sub, page)
		}
		return site.RoomPage{}, err
	}
	return site.RoomPage{Rooms: rooms(r.Data.List), HasMore: r.Data.HasMore == 1}, nil
}

// areaRoomsPageSize is how many rooms a page of areaRoomsV3 asks for.
const areaRoomsPageSize = 30

// areaRoomsV3 is an area's rooms, the most watched first, as the older
// room/v3 API lists them.
func (s *Site) areaRoomsV3(ctx context.Context, sub site.SubCategory, page int) (site.RoomPage, error) {
	q := url.Values{"platform": {"web"}, "parent_area_id": {sub.ParentID}, "area_id": {sub.ID}, "sort_type": {"online"},
		"page": {strconv.Itoa(page)}, "page_size": {strconv.Itoa(areaRoomsPageSize)}}
	var r envelope[struct {
		Count int        `json:"count"`
		List  []listRoom `json:"list"`
	}]
	if err := s.get(ctx, "area rooms", areaRoomsV3URL, q, &r); err != nil {
		return site.RoomPage{}, err
	}
	return site.RoomPage{Rooms: rooms(r.Data.List), HasMore: len(r.Data.List) > 0 && page*areaRoomsPageSize < r.Data.Count}, nil
}

var areaRoomsV3URL = "https://api.live.bilibili.com/room/v3/area/getRoomList"

func (s *Site) Recommend(ctx context.Context, page int) (site.RoomPage, error) {
	q := url.Values{"platform": {"web"}, "sort": {"online"}, "page_size": {"30"}, "page": {strconv.Itoa(page)}}
	if err := s.sign(ctx, q); err != nil {
		return site.RoomPage{}, err
	}
	var r envelope[struct {
		List []listRoom `json:"list"`
	}]
	if err := s.get(ctx, "recommend", "https://api.live.bilibili.com/xlive/web-interface/v1/second/getListByArea", q, &r); err != nil {
		return site.RoomPage{}, err
	}
	return site.RoomPage{Rooms: rooms(r.Data.List), HasMore: len(r.Data.List) > 0}, nil
}

func (s *Site) Search(ctx context.Context, keyword string, page int) (site.RoomPage, error) {
	q := url.Values{"search_type": {"live"}, "cover_type": {"user_cover"}, "keyword": {keyword}, "page": {strconv.Itoa(page)}}
	var r envelope[struct {
		Result struct {
			LiveRoom []listRoom `json:"live_room"`
		} `json:"result"`
	}]
	if err := s.get(ctx, "search", "https://api.bilibili.com/x/web-interface/search/type", q, &r); err != nil {
		return site.RoomPage{}, err
	}
	return site.RoomPage{Rooms: rooms(r.Data.Result.LiveRoom), HasMore: len(r.Data.Result.LiveRoom) >= 40}, nil
}

var emRe = regexp.MustCompile(`<.*?em.*?>`)

func stripEm(s string) string { return emRe.ReplaceAllString(s, "") }

func (s *Site) Detail(ctx context.Context, roomID string) (*site.Detail, error) {
	q := url.Values{"room_id": {roomID}}
	if err := s.sign(ctx, q); err != nil {
		return nil, err
	}
	var r envelope[struct {
		RoomInfo struct {
			RoomID      site.Str `json:"room_id"`
			Title       string   `json:"title"`
			Cover       string   `json:"cover"`
			Online      site.Int `json:"online"`
			LiveStatus  int      `json:"live_status"`
			Description string   `json:"description"`
		} `json:"room_info"`
		AnchorInfo struct {
			BaseInfo struct {
				UName string `json:"uname"`
				Face  string `json:"face"`
			} `json:"base_info"`
		} `json:"anchor_info"`
	}]
	if err := s.get(ctx, "room", "https://api.live.bilibili.com/xlive/web-room/v1/index/getInfoByRoom", q, &r); err != nil {
		return nil, err
	}
	ri := r.Data.RoomInfo
	return &site.Detail{
		ID:     string(ri.RoomID),
		Title:  ri.Title,
		Cover:  site.HTTPS(ri.Cover),
		User:   r.Data.AnchorInfo.BaseInfo.UName,
		Avatar: site.HTTPS(r.Data.AnchorInfo.BaseInfo.Face),
		Online: int64(ri.Online),
		Live:   ri.LiveStatus == 1,
		URL:    "https://live.bilibili.com/" + roomID,
		Intro:  ri.Description,
	}, nil
}

type playInfo struct {
	PlayURLInfo struct {
		PlayURL struct {
			GQnDesc []struct {
				Qn   int    `json:"qn"`
				Desc string `json:"desc"`
			} `json:"g_qn_desc"`
			Stream []struct {
				ProtocolName string `json:"protocol_name"`
				Format       []struct {
					FormatName string `json:"format_name"`
					Codec      []struct {
						CodecName string `json:"codec_name"`
						CurrentQn int    `json:"current_qn"`
						AcceptQn  []int  `json:"accept_qn"`
						BaseURL   string `json:"base_url"`
						URLInfo   []struct {
							Host  string `json:"host"`
							Extra string `json:"extra"`
						} `json:"url_info"`
					} `json:"codec"`
				} `json:"format"`
			} `json:"stream"`
		} `json:"playurl"`
	} `json:"playurl_info"`
}

func (s *Site) playInfo(ctx context.Context, d *site.Detail, format, codec string, qn int) (playInfo, error) {
	q := url.Values{"room_id": {d.ID}, "protocol": {"0,1"}, "format": {format}, "codec": {codec}, "platform": {"web"}}
	if qn > 0 {
		q.Set("qn", strconv.Itoa(qn))
	}
	var r envelope[playInfo]
	err := s.get(ctx, "play info", "https://api.live.bilibili.com/xlive/web-room/v2/index/getRoomPlayInfo", q, &r)
	return r.Data, err
}

func (s *Site) Qualities(ctx context.Context, d *site.Detail) ([]site.Quality, error) {
	if !d.Live {
		return nil, site.ErrOffline
	}
	info, err := s.playInfo(ctx, d, "0,1,2", "0,1", 0)
	if err != nil {
		return nil, err
	}
	pu := info.PlayURLInfo.PlayURL
	names := map[int]string{}
	for _, g := range pu.GQnDesc {
		names[g.Qn] = g.Desc
	}
	if len(pu.Stream) == 0 || len(pu.Stream[0].Format) == 0 || len(pu.Stream[0].Format[0].Codec) == 0 {
		return nil, site.ErrOffline
	}
	var out []site.Quality
	for _, qn := range pu.Stream[0].Format[0].Codec[0].AcceptQn {
		name := names[qn]
		if name == "" {
			name = strconv.Itoa(qn)
		}
		out = append(out, site.Quality{Name: name, Data: qn})
	}
	return out, nil
}

// Stream lists the quality's H.264 lines: FLV first, which starts fastest,
// then HLS, with the PCDN (mcdn) hosts last.
func (s *Site) Stream(ctx context.Context, d *site.Detail, q site.Quality) (site.Stream, error) {
	qn, _ := q.Data.(int)
	info, err := s.playInfo(ctx, d, "0,2", "0", qn)
	if err != nil {
		return site.Stream{}, err
	}
	var urls []string
	for _, st := range info.PlayURLInfo.PlayURL.Stream {
		for _, f := range st.Format {
			for _, c := range f.Codec {
				for _, u := range c.URLInfo {
					urls = append(urls, u.Host+c.BaseURL+u.Extra)
				}
			}
		}
	}
	if len(urls) == 0 {
		return site.Stream{}, site.ErrOffline
	}
	sort.SliceStable(urls, func(i, j int) bool {
		return !strings.Contains(urls[i], "mcdn") && strings.Contains(urls[j], "mcdn")
	})
	return site.Stream{URLs: urls, Headers: map[string]string{"Referer": "https://live.bilibili.com", "User-Agent": site.UserAgent}}, nil
}

func (s *Site) LiveStatus(ctx context.Context, roomID string) (bool, error) {
	var r envelope[struct {
		LiveStatus int `json:"live_status"`
	}]
	if err := s.get(ctx, "status", "https://api.live.bilibili.com/room/v1/Room/get_info", url.Values{"room_id": {roomID}}, &r); err != nil {
		return false, err
	}
	return r.Data.LiveStatus == 1, nil
}

// webID is the w_webid the area lists ask for, read from a live page. A
// page without one is not read again for webIDRetry.
func (s *Site) webID(ctx context.Context) string {
	s.mu.Lock()
	id, at := s.accessID, s.accessAt
	s.mu.Unlock()
	if id != "" || time.Since(at) < webIDRetry {
		return id
	}
	body, _, err := site.Get(ctx, "https://live.bilibili.com/lol", nil, s.headers(ctx))
	if err != nil {
		return ""
	}
	if m := accessIDRe.FindSubmatch(body); m != nil {
		id = strings.ReplaceAll(string(m[1]), `\`, "")
	}
	s.mu.Lock()
	s.accessID, s.accessAt = id, time.Now()
	s.mu.Unlock()
	return id
}

const webIDRetry = 10 * time.Minute

var accessIDRe = regexp.MustCompile(`"access_id":"(.*?)"`)

var mixinTab = []int{46, 47, 18, 2, 53, 8, 23, 32, 15, 50, 10, 31, 58, 3, 45, 35, 27, 43, 5, 49, 33, 9, 42, 19, 29, 28, 14, 39, 12, 38, 41, 13, 37, 48, 7, 16, 24, 55, 40, 61, 26, 17, 0, 1, 60, 51, 30, 4, 22, 25, 54, 21, 56, 59, 6, 63, 57, 62, 11, 36, 20, 34, 44, 52}

func (s *Site) wbiKeys(ctx context.Context) (string, string, error) {
	s.mu.Lock()
	img, sub, at := s.imgKey, s.subKey, s.keysAt
	s.mu.Unlock()
	if img != "" && time.Since(at) < 6*time.Hour {
		return img, sub, nil
	}
	var r envelope[struct {
		WbiImg struct {
			ImgURL string `json:"img_url"`
			SubURL string `json:"sub_url"`
		} `json:"wbi_img"`
	}]
	// nav answers -101 signed out, with the keys all the same.
	if err := site.GetJSON(ctx, "https://api.bilibili.com/x/web-interface/nav", nil, s.headers(ctx), &r); err != nil {
		return "", "", err
	}
	key := func(u string) string {
		u = u[strings.LastIndex(u, "/")+1:]
		k, _, _ := strings.Cut(u, ".")
		return k
	}
	img, sub = key(r.Data.WbiImg.ImgURL), key(r.Data.WbiImg.SubURL)
	if img == "" || sub == "" {
		return "", "", fmt.Errorf("bilibili: no wbi keys")
	}
	s.mu.Lock()
	s.imgKey, s.subKey, s.keysAt = img, sub, time.Now()
	s.mu.Unlock()
	return img, sub, nil
}

// sign adds wts and w_rid to q.
func (s *Site) sign(ctx context.Context, q url.Values) error {
	img, sub, err := s.wbiKeys(ctx)
	if err != nil {
		return err
	}
	return wbiSign(q, img+sub, time.Now())
}

func wbiSign(q url.Values, keys string, now time.Time) error {
	if len(keys) < 64 {
		return fmt.Errorf("bilibili: short wbi keys")
	}
	var mixin strings.Builder
	for _, i := range mixinTab {
		mixin.WriteByte(keys[i])
	}
	q.Set("wts", strconv.FormatInt(now.Unix(), 10))
	q.Del("w_rid")
	keysSorted := make([]string, 0, len(q))
	for k := range q {
		keysSorted = append(keysSorted, k)
	}
	sort.Strings(keysSorted)
	parts := make([]string, 0, len(keysSorted))
	for _, k := range keysSorted {
		v := strings.Map(func(r rune) rune {
			if strings.ContainsRune("!'()*", r) {
				return -1
			}
			return r
		}, q.Get(k))
		q.Set(k, v)
		parts = append(parts, k+"="+queryEscape(v))
	}
	sum := md5.Sum([]byte(strings.Join(parts, "&") + mixin.String()[:32]))
	q.Set("w_rid", hex.EncodeToString(sum[:]))
	return nil
}

// queryEscape is Dart's Uri.encodeQueryComponent: spaces as +.
func queryEscape(s string) string { return url.QueryEscape(s) }
