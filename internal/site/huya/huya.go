// Package huya is 虎牙直播, ported from Simple Live's huya_site.
package huya

import (
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"myvideo/internal/site"
)

const (
	mobileUA = "Mozilla/5.0 (Linux; Android 11; Pixel 5) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/90.0.4430.91 Mobile Safari/537.36 Edg/117.0.0.0"
	// sdkUA is the PC client's, which the stream CDN and wup.huya.com take.
	sdkUA = "HYSDK(Windows, 30000002)_APP(pc_exe&7060000&official)_SDK(trans&2.32.3.5646)"
)

// Site is 虎牙直播; signed in, it sends danmaku as the account.
type Site struct {
	mu        sync.Mutex
	dir       string         // where the session is kept
	sess      *session       // nil signed out
	loginHTTP *http.Client   // the QR login in progress, with its cookies
	histNext  map[int]string // the context History goes on from, by page
}

func New() *Site { return &Site{} }

func (*Site) ID() string   { return "huya" }
func (*Site) Name() string { return "虎牙" }

var buss = []site.Category{{ID: "1", Name: "网游"}, {ID: "2", Name: "单机"}, {ID: "8", Name: "娱乐"}, {ID: "3", Name: "手游"}}

func (s *Site) Categories(ctx context.Context) ([]site.Category, error) {
	out := make([]site.Category, 0, len(buss))
	for _, c := range buss {
		var r struct {
			Data []struct {
				GID          json.RawMessage `json:"gid"`
				GameFullName string          `json:"gameFullName"`
			} `json:"data"`
		}
		if err := site.GetJSON(ctx, "https://live.cdn.huya.com/liveconfig/game/bussLive", url.Values{"bussType": {c.ID}}, nil, &r); err != nil {
			return nil, err
		}
		for _, d := range r.Data {
			gid := parseGID(d.GID)
			c.Children = append(c.Children, site.SubCategory{ID: gid, Name: d.GameFullName, ParentID: c.ID, Pic: "https://huyaimg.msstatic.com/cdnimage/game/" + gid + "-MS.jpg"})
		}
		out = append(out, c)
	}
	return out, nil
}

// parseGID reads a gid sent as a number, a string or {"value": "1,2"}.
func parseGID(raw json.RawMessage) string {
	var obj struct {
		Value site.Str `json:"value"`
	}
	if len(raw) > 0 && raw[0] == '{' && json.Unmarshal(raw, &obj) == nil {
		v, _, _ := strings.Cut(string(obj.Value), ",")
		return v
	}
	var n site.Int
	if json.Unmarshal(raw, &n) == nil && n != 0 {
		return strconv.FormatInt(int64(n), 10)
	}
	var str site.Str
	_ = json.Unmarshal(raw, &str)
	return string(str)
}

type listRoom struct {
	ProfileRoom  site.Str `json:"profileRoom"`
	Screenshot   string   `json:"screenshot"`
	Introduction string   `json:"introduction"`
	RoomName     string   `json:"roomName"`
	Nick         string   `json:"nick"`
	Avatar180    string   `json:"avatar180"`
	TotalCount   site.Int `json:"totalCount"`
	GameFullName string   `json:"gameFullName"`
}

func cover(u string) string {
	u = site.HTTPS(u)
	if u != "" && !strings.Contains(u, "?") {
		u += "?x-oss-process=style/w338_h190&"
	}
	return u
}

func (s *Site) liveList(ctx context.Context, gameID string, page int) (site.RoomPage, error) {
	q := url.Values{"m": {"LiveList"}, "do": {"getLiveListByPage"}, "tagAll": {"0"}, "page": {strconv.Itoa(page)}}
	if gameID != "" {
		q.Set("gameId", gameID)
	}
	var r struct {
		Data struct {
			Page      site.Int   `json:"page"`
			TotalPage site.Int   `json:"totalPage"`
			Datas     []listRoom `json:"datas"`
		} `json:"data"`
	}
	if err := site.GetJSON(ctx, "https://www.huya.com/cache.php", q, nil, &r); err != nil {
		return site.RoomPage{}, err
	}
	out := site.RoomPage{HasMore: r.Data.Page < r.Data.TotalPage}
	for _, d := range r.Data.Datas {
		out.Rooms = append(out.Rooms, site.Room{ID: string(d.ProfileRoom), Title: firstNonEmpty(d.Introduction, d.RoomName), Cover: cover(d.Screenshot), User: d.Nick, Avatar: site.HTTPS(d.Avatar180), Online: int64(d.TotalCount), Area: d.GameFullName})
	}
	return out, nil
}

func (s *Site) CategoryRooms(ctx context.Context, sub site.SubCategory, page int) (site.RoomPage, error) {
	return s.liveList(ctx, sub.ID, page)
}

func (s *Site) Recommend(ctx context.Context, page int) (site.RoomPage, error) {
	return s.liveList(ctx, "", page)
}

func (s *Site) Search(ctx context.Context, keyword string, page int) (site.RoomPage, error) {
	q := url.Values{"m": {"Search"}, "do": {"getSearchContent"}, "q": {keyword}, "uid": {"0"}, "v": {"4"}, "typ": {"-5"}, "livestate": {"0"}, "rows": {"20"}, "start": {strconv.Itoa((page - 1) * 20)}}
	var r struct {
		// Only section "3" (live rooms) is read; the other sections change
		// shape over time (some are arrays), so they are left undecoded.
		Response struct {
			Live struct {
				NumFound site.Int `json:"numFound"`
				Docs     []struct {
					RoomID         site.Str `json:"room_id"`
					Screenshot     string   `json:"game_screenshot"`
					Introduction   string   `json:"game_introduction"`
					RoomName       string   `json:"game_roomName"`
					Nick           string   `json:"game_nick"`
					Avatar         string   `json:"game_imgUrl"`
					GameTotalCount site.Int `json:"game_total_count"`
					GameName       string   `json:"gameName"`
				} `json:"docs"`
			} `json:"3"`
		} `json:"response"`
	}
	if err := site.GetJSON(ctx, "https://search.cdn.huya.com/", q, nil, &r); err != nil {
		return site.RoomPage{}, err
	}
	res := r.Response.Live
	out := site.RoomPage{HasMore: int64(res.NumFound) > int64(page*20)}
	for _, d := range res.Docs {
		out.Rooms = append(out.Rooms, site.Room{ID: string(d.RoomID), Title: firstNonEmpty(d.Introduction, d.RoomName), Cover: cover(d.Screenshot), User: d.Nick, Avatar: site.HTTPS(d.Avatar), Online: int64(d.GameTotalCount), Area: d.GameName})
	}
	return out, nil
}

// line is one CDN of a room's stream.
type line struct {
	FlvURL       string
	FlvAntiCode  string
	StreamName   string
	CdnType      string
	PresenterUID int64
}

type bitRate struct {
	Name string
	Rate int64
}

// roomData is Detail.Data for Huya.
type roomData struct {
	Lines        []line
	BitRates     []bitRate
	PresenterUID int64 // whose chat groups the room's danmaku come in
	Tid, Sid     int64 // the room's channel and sub-channel, which a danmaku is sent to
}

var (
	initRe    = regexp.MustCompile(`window\.HNF_GLOBAL_INIT.=.\{[\s\S]*?\}[\s\S]*?</script>`)
	initHead  = regexp.MustCompile(`window\.HNF_GLOBAL_INIT.=.`)
	funcRe    = regexp.MustCompile(`function.*?\(.*?\).\{[\s\S]*?\}`)
	channelRe = regexp.MustCompile(`lChannelId":([0-9]+)`)
	subRe     = regexp.MustCompile(`lSubChannelId":([0-9]+)`)
)

type roomInit struct {
	RoomInfo struct {
		ELiveStatus int `json:"eLiveStatus"`
		TLiveInfo   struct {
			SIntroduction string   `json:"sIntroduction"`
			SRoomName     string   `json:"sRoomName"`
			SScreenshot   string   `json:"sScreenshot"`
			LTotalCount   site.Int `json:"lTotalCount"`
			LProfileRoom  site.Str `json:"lProfileRoom"`
			LUid          site.Int `json:"lUid"`
			TLiveStream   struct {
				VStreamInfo struct {
					Value []struct {
						SFlvURL      string `json:"sFlvUrl"`
						SFlvAntiCode string `json:"sFlvAntiCode"`
						SStreamName  string `json:"sStreamName"`
						SCdnType     string `json:"sCdnType"`
					} `json:"value"`
				} `json:"vStreamInfo"`
				VBitRateInfo struct {
					Value []struct {
						SDisplayName string   `json:"sDisplayName"`
						IBitRate     site.Int `json:"iBitRate"`
					} `json:"value"`
				} `json:"vBitRateInfo"`
			} `json:"tLiveStreamInfo"`
		} `json:"tLiveInfo"`
		TProfileInfo struct {
			SNick      string `json:"sNick"`
			SAvatar180 string `json:"sAvatar180"`
		} `json:"tProfileInfo"`
	} `json:"roomInfo"`
}

// roomInit reads a room's page: its HNF_GLOBAL_INIT, channel and sub-channel.
func (s *Site) roomInit(ctx context.Context, roomID string) (*roomInit, int64, int64, error) {
	body, _, err := site.Get(ctx, "https://m.huya.com/"+url.PathEscape(roomID), nil, map[string]string{"User-Agent": mobileUA})
	if err != nil {
		return nil, 0, 0, err
	}
	text := initRe.Find(body)
	if text == nil {
		return nil, 0, 0, fmt.Errorf("huya: room %s: no HNF_GLOBAL_INIT", roomID)
	}
	js := initHead.ReplaceAll(text, nil)
	js = []byte(strings.Replace(string(js), "</script>", "", 1))
	js = funcRe.ReplaceAll(js, []byte(`""`))
	var r roomInit
	if err := json.Unmarshal(js, &r); err != nil {
		return nil, 0, 0, fmt.Errorf("huya: room %s: %w", roomID, err)
	}
	var topSid int64
	if m := channelRe.FindSubmatch(body); m != nil {
		topSid, _ = strconv.ParseInt(string(m[1]), 10, 64)
	}
	var subSid int64
	if m := subRe.FindSubmatch(body); m != nil {
		subSid, _ = strconv.ParseInt(string(m[1]), 10, 64)
	}
	return &r, topSid, subSid, nil
}

func (s *Site) Detail(ctx context.Context, roomID string) (*site.Detail, error) {
	r, topSid, subSid, err := s.roomInit(ctx, roomID)
	if err != nil {
		return nil, err
	}
	li := r.RoomInfo.TLiveInfo
	data := &roomData{PresenterUID: int64(li.LUid), Tid: topSid, Sid: subSid}
	for _, v := range li.TLiveStream.VStreamInfo.Value {
		if v.SFlvURL == "" {
			continue
		}
		data.Lines = append(data.Lines, line{FlvURL: site.HTTPS(v.SFlvURL), FlvAntiCode: v.SFlvAntiCode, StreamName: v.SStreamName, CdnType: v.SCdnType, PresenterUID: topSid})
	}
	for _, b := range li.TLiveStream.VBitRateInfo.Value {
		if strings.Contains(b.SDisplayName, "HDR") {
			continue
		}
		data.BitRates = append(data.BitRates, bitRate{Name: b.SDisplayName, Rate: int64(b.IBitRate)})
	}
	id := string(li.LProfileRoom)
	if id == "" || id == "0" {
		id = roomID
	}
	return &site.Detail{
		ID:     id,
		Title:  firstNonEmpty(li.SIntroduction, li.SRoomName),
		Cover:  site.HTTPS(li.SScreenshot),
		User:   r.RoomInfo.TProfileInfo.SNick,
		Avatar: site.HTTPS(r.RoomInfo.TProfileInfo.SAvatar180),
		Online: int64(li.LTotalCount),
		Live:   r.RoomInfo.ELiveStatus == 2,
		URL:    "https://www.huya.com/" + roomID,
		Intro:  li.SIntroduction,
		Data:   data,
	}, nil
}

func (s *Site) Qualities(ctx context.Context, d *site.Detail) ([]site.Quality, error) {
	data, _ := d.Data.(*roomData)
	if !d.Live || data == nil || len(data.Lines) == 0 {
		return nil, site.ErrOffline
	}
	rates := data.BitRates
	if len(rates) == 0 {
		rates = []bitRate{{Name: "原画"}, {Name: "高清", Rate: 2000}}
	}
	out := make([]site.Quality, 0, len(rates))
	for _, b := range rates {
		out = append(out, site.Quality{Name: b.Name, Data: b.Rate})
	}
	return out, nil
}

// Stream signs each CDN line's FLV address with a fresh token.
func (s *Site) Stream(ctx context.Context, d *site.Detail, q site.Quality) (site.Stream, error) {
	data, _ := d.Data.(*roomData)
	if data == nil || len(data.Lines) == 0 {
		return site.Stream{}, site.ErrOffline
	}
	rate, _ := q.Data.(int64)
	var urls []string
	var lastErr error
	for _, l := range data.Lines {
		anti, err := cdnToken(ctx, l.StreamName)
		if err != nil || anti == "" {
			lastErr = err
			anti = l.FlvAntiCode
		}
		anti = buildAntiCode(l.StreamName, l.PresenterUID, anti, time.Now())
		u := l.FlvURL + "/" + l.StreamName + ".flv?" + anti + "&codec=264"
		if rate > 0 {
			u += "&ratio=" + strconv.FormatInt(rate, 10)
		}
		urls = append(urls, u)
	}
	if len(urls) == 0 {
		return site.Stream{}, fmt.Errorf("huya: no lines: %v", lastErr)
	}
	return site.Stream{URLs: urls, Headers: map[string]string{"User-Agent": sdkUA}}, nil
}

func (s *Site) LiveStatus(ctx context.Context, roomID string) (bool, error) {
	r, _, _, err := s.roomInit(ctx, roomID)
	if err != nil {
		return false, err
	}
	return r.RoomInfo.ELiveStatus == 2, nil
}

// cdnToken asks liveui.getCdnTokenInfoEx for the stream's FLV anti-code.
func cdnToken(ctx context.Context, stream string) (string, error) {
	req := tupRequest("liveui", "getCdnTokenInfoEx", func(w *tarsWriter) {
		w.string("", 0)                      // sFlvUrl
		w.string(stream, 1)                  // sStreamName
		w.int(0, 2)                          // iLoopTime
		w.structure(3, func(w *tarsWriter) { // tId: HuyaUserId
			w.int(0, 0)
			w.string("", 1)
			w.string("", 2)
			w.string("pc_exe&7060000&official", 3)
			w.string("", 4)
			w.int(0, 5)
			w.string("", 6)
			w.string("", 7)
		})
		w.int(66, 4) // iAppId
	})
	body, _, err := site.Post(ctx, "http://wup.huya.com", "application/x-wup", req, map[string]string{"Origin": "https://m.huya.com/", "Referer": "https://m.huya.com/", "User-Agent": sdkUA})
	if err != nil {
		return "", err
	}
	code, rsp, err := tupResponse(body)
	if err != nil {
		return "", err
	}
	if code != 0 {
		return "", fmt.Errorf("huya: getCdnTokenInfoEx: code %d", code)
	}
	return rsp.str(0), nil
}

// rotl64 rotates the low 32 bits of t left by 8 and keeps the high ones.
func rotl64(t int64) int64 {
	low := uint64(t) & 0xFFFFFFFF
	rotated := ((low << 8) | (low >> 24)) & 0xFFFFFFFF
	return int64(uint64(t)&^0xFFFFFFFF | rotated)
}

// buildAntiCode signs an anti-code for stream as the PC client does; an
// anti-code with no fm goes as it is.
func buildAntiCode(stream string, presenterUID int64, antiCode string, now time.Time) string {
	m, err := url.ParseQuery(antiCode)
	if err != nil || m.Get("fm") == "" {
		return antiCode
	}
	ctype := m.Get("ctype")
	if ctype == "" {
		ctype = "huya_pc_exe"
	}
	platformID, _ := strconv.Atoi(m.Get("t"))
	isWap := platformID == 103
	seqID := presenterUID + now.UnixMilli()
	hash := md5hex(fmt.Sprintf("%d|%s|%d", seqID, ctype, platformID))
	convertUID := rotl64(presenterUID)
	calcUID := convertUID
	if isWap {
		calcUID = presenterUID
	}
	fm, err := url.QueryUnescape(m.Get("fm"))
	if err != nil {
		fm = m.Get("fm")
	}
	raw, err := base64.StdEncoding.DecodeString(fm)
	if err != nil {
		return antiCode
	}
	prefix, _, _ := strings.Cut(string(raw), "_")
	wsTime := m.Get("wsTime")
	wsSecret := md5hex(fmt.Sprintf("%s_%d_%s_%s_%s", prefix, calcUID, stream, hash, wsTime))
	parts := []string{
		"wsSecret=" + wsSecret,
		"wsTime=" + wsTime,
		"seqid=" + strconv.FormatInt(seqID, 10),
		"ctype=" + ctype,
		"ver=1",
		"fs=" + m.Get("fs"),
		"fm=" + url.QueryEscape(m.Get("fm")),
		"t=" + strconv.Itoa(platformID),
	}
	if isWap {
		ws, _ := strconv.ParseInt(wsTime, 16, 64)
		ct := int64((float64(ws) + rand.Float64()) * 1000)
		uuid := int64(floatMod(float64(ct%1e10)+rand.Float64(), 1e3, 0xffffffff))
		parts = append(parts, "uid="+strconv.FormatInt(presenterUID, 10), "uuid="+strconv.FormatInt(uuid, 10))
	} else {
		parts = append(parts, "u="+strconv.FormatInt(convertUID, 10))
	}
	return strings.Join(parts, "&")
}

// floatMod is (x * mul) % mod, in floats as Simple Live computes it.
func floatMod(x, mul, mod float64) float64 {
	v := x * mul
	return v - mod*float64(int64(v/mod))
}

func md5hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
