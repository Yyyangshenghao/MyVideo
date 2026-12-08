package huya

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"myvideo/internal/site"
	"myvideo/internal/vod"
)

// Huya signs in by a QR code its phone app scans, through the web's UDB
// login (udblgn.huya.com, as HyUDBWebSDK calls it). What it leaves is the
// cookies of huya.com, which the chat takes to send as the account.

const (
	udbAppID   = "5002"
	udbVersion = "2.5"
	udbAppKey  = "bfd434f70d40433c6b57a781dbcee91a"
	udbURL     = "https://udblgn.huya.com"
)

// ErrLoginRequired is returned for what needs an account, signed out.
var ErrLoginRequired = errors.New("请先登录虎牙")

// session is the signed-in account, kept across runs.
type session struct {
	Cookies map[string]string `json:"cookies"`
	Name    string            `json:"name"`
	Avatar  string            `json:"avatar"`
}

func (ss *session) uid() int64 {
	if ss == nil {
		return 0
	}
	for _, k := range []string{"yyuid", "udb_uid"} {
		if n, err := strconv.ParseInt(ss.Cookies[k], 10, 64); err == nil && n > 0 {
			return n
		}
	}
	return 0
}

// cookieHeader is the session's cookies as a request's Cookie header, in a
// stable order.
func (ss *session) cookieHeader() string {
	keys := make([]string, 0, len(ss.Cookies))
	for k := range ss.Cookies {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+ss.Cookies[k])
	}
	return strings.Join(parts, "; ")
}

// UseProfile keeps the session in dir, and signs in with the one there.
func (s *Site) UseProfile(dir string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dir = dir
	if dir == "" {
		return
	}
	b, err := os.ReadFile(filepath.Join(dir, "huya-session.json"))
	if err != nil {
		return
	}
	var ss session
	if json.Unmarshal(b, &ss) == nil && ss.uid() > 0 {
		s.sess = &ss
		if ss.Name == "" || ss.Avatar == "" {
			go s.fillProfile(&ss)
		}
	}
}

func (s *Site) save(ss *session) error {
	s.mu.Lock()
	s.sess = ss
	dir := s.dir
	s.mu.Unlock()
	if dir == "" {
		return nil
	}
	path := filepath.Join(dir, "huya-session.json")
	if ss == nil {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	b, err := json.Marshal(ss)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

func (s *Site) session() *session {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sess
}

func (s *Site) Account() (vod.Account, bool) {
	ss := s.session()
	uid := ss.uid()
	if uid == 0 {
		return vod.Account{}, false
	}
	name := ss.Name
	if name == "" {
		name = "虎牙用户 " + strconv.FormatInt(uid, 10)
	}
	return vod.Account{ID: strconv.FormatInt(uid, 10), Name: name, Avatar: ss.Avatar}, true
}

// udbCall posts one UDB command, as HyUDBWebSDK's Message.encode builds it.
func udbCall(ctx context.Context, hc *http.Client, path, uri string, data any, out any) error {
	sign := md5.Sum([]byte(udbAppID + "_" + udbVersion + "_" + udbAppKey))
	body, err := json.Marshal(map[string]any{
		"uri": uri, "version": udbVersion, "context": fmt.Sprintf("WB-%d--", time.Now().UnixNano()),
		"appId": udbAppID, "appSign": hex.EncodeToString(sign[:]), "authId": "", "sdid": "",
		"lcid": "2052", "byPass": "3", "requestId": strconv.FormatInt(time.Now().UnixMilli(), 10), "data": data,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, udbURL+path, strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://www.huya.com")
	req.Header.Set("Referer", "https://www.huya.com/")
	req.Header.Set("User-Agent", site.UserAgent)
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	var env struct {
		ReturnCode  site.Int        `json:"returnCode"`
		Description string          `json:"description"`
		Data        json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(b, &env); err != nil {
		return fmt.Errorf("huya: login: HTTP %d: %w", resp.StatusCode, err)
	}
	if env.ReturnCode != 0 {
		return fmt.Errorf("huya: login: %d %s", env.ReturnCode, env.Description)
	}
	return json.Unmarshal(env.Data, out)
}

func (s *Site) LoginQR(ctx context.Context) (vod.QR, error) {
	jar, _ := cookiejar.New(nil)
	hc := &http.Client{Jar: jar, Timeout: 15 * time.Second, Transport: site.HTTP.Transport}
	s.mu.Lock()
	s.loginHTTP = hc
	s.mu.Unlock()
	var r struct {
		QrID string `json:"qrId"`
	}
	err := udbCall(ctx, hc, "/qrLgn/getQrId", "70001", map[string]string{"behavior": "", "type": "", "domainList": "", "page": "https://www.huya.com/"}, &r)
	if err != nil {
		return vod.QR{}, err
	}
	if r.QrID == "" {
		return vod.QR{}, errors.New("huya: login: no qrId")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, udbURL+"/qrLgn/getQrImg?k="+url.QueryEscape(r.QrID)+"&appId="+udbAppID, nil)
	if err != nil {
		return vod.QR{}, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return vod.QR{}, err
	}
	defer resp.Body.Close()
	png, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return vod.QR{}, err
	}
	return vod.QR{Image: png, Key: r.QrID}, nil
}

func (s *Site) PollQR(ctx context.Context, key string) (vod.QRState, error) {
	s.mu.Lock()
	hc := s.loginHTTP
	s.mu.Unlock()
	if hc == nil {
		return vod.QRExpired, nil
	}
	var r struct {
		Stage         int             `json:"stage"`
		DomainURLList json.RawMessage `json:"domainUrlList"`
	}
	err := udbCall(ctx, hc, "/qrLgn/tryQrLogin", "70003", map[string]string{"qrId": key, "remember": "1", "domainList": "", "behavior": "", "page": "https://www.huya.com/"}, &r)
	if err != nil {
		return vod.QRWaiting, err
	}
	switch r.Stage {
	case 0, 4:
		return vod.QRWaiting, nil
	case 1, 10:
		return vod.QRScanned, nil
	case 2, 3:
		return vod.QRConfirmed, s.signedIn(ctx, hc, r.DomainURLList)
	default: // 5 expired, 6 invalid, 7 cancelled, 8 the account refused
		return vod.QRExpired, nil
	}
}

// signedIn keeps the cookies the login left on huya.com.
func (s *Site) signedIn(ctx context.Context, hc *http.Client, domainURLs json.RawMessage) error {
	// The web visits these for the login's cookies on each domain.
	var urls []string
	_ = json.Unmarshal(domainURLs, &urls)
	for _, u := range urls {
		if !strings.HasPrefix(u, "https://") || !strings.Contains(u, ".huya.com") {
			continue
		}
		if req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil); err == nil {
			if resp, err := hc.Do(req); err == nil {
				resp.Body.Close()
			}
		}
	}
	ss := &session{Cookies: map[string]string{}}
	for _, host := range []string{"https://www.huya.com/", "https://udblgn.huya.com/"} {
		u, _ := url.Parse(host)
		for _, c := range hc.Jar.Cookies(u) {
			ss.Cookies[c.Name] = c.Value
		}
	}
	if ss.uid() == 0 {
		names := make([]string, 0, len(ss.Cookies))
		for k := range ss.Cookies {
			names = append(names, k)
		}
		return fmt.Errorf("huya: login left no account (cookies %v)", names)
	}
	ss.Name, ss.Avatar = profile(ctx, ss)
	s.mu.Lock()
	s.loginHTTP = nil
	s.mu.Unlock()
	return s.save(ss)
}

// profile reads the account's nickname and avatar, from its cookies, or
// else from huya.com: checkLogin's, or the personal center's page.
func profile(ctx context.Context, ss *session) (name, avatar string) {
	name, _ = url.QueryUnescape(ss.Cookies["nickname"])
	avatar, _ = url.QueryUnescape(ss.Cookies["avatar"])
	h := map[string]string{"Cookie": ss.cookieHeader(), "Referer": "https://www.huya.com/"}
	if name == "" || avatar == "" {
		var r struct {
			UserNick string `json:"userNick"`
			UserLogo string `json:"userLogo"`
		}
		if body, _, err := site.Get(ctx, "https://www.huya.com/udb_web/checkLogin.php", nil, h); err == nil && json.Unmarshal(body, &r) == nil {
			name, avatar = firstNonEmpty(name, r.UserNick), firstNonEmpty(avatar, r.UserLogo)
		}
	}
	if name == "" || avatar == "" {
		if body, _, err := site.Get(ctx, "https://i.huya.com/", nil, h); err == nil {
			n, a := centerProfile(string(body))
			name, avatar = firstNonEmpty(name, n), firstNonEmpty(avatar, a)
		}
	}
	return name, site.HTTPS(avatar)
}

var (
	centerAvatar = regexp.MustCompile(`class="user_icon"\s+src="([^"]+)"`)
	centerNick   = regexp.MustCompile(`class="uesr_n">([^<]+)<`) // sic
)

// centerProfile is the nickname and avatar on i.huya.com, the account's
// personal center.
func centerProfile(page string) (name, avatar string) {
	if m := centerNick.FindStringSubmatch(page); m != nil {
		name = html.UnescapeString(strings.TrimSpace(m[1]))
	}
	if m := centerAvatar.FindStringSubmatch(page); m != nil {
		avatar = html.UnescapeString(m[1])
	}
	return name, avatar
}

// fillProfile reads the profile of a session saved without one, as
// those of before profile read the personal center, and keeps it.
func (s *Site) fillProfile(ss *session) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	name, avatar := profile(ctx, ss)
	if name == "" && avatar == "" {
		return
	}
	s.mu.Lock()
	if s.sess != ss {
		s.mu.Unlock()
		return
	}
	next := &session{Cookies: ss.Cookies, Name: firstNonEmpty(ss.Name, name), Avatar: firstNonEmpty(ss.Avatar, avatar)}
	s.mu.Unlock()
	_ = s.save(next)
}

func (s *Site) CancelLogin() {
	s.mu.Lock()
	s.loginHTTP = nil
	s.mu.Unlock()
}

func (s *Site) Logout(ctx context.Context) error {
	return s.save(nil)
}
