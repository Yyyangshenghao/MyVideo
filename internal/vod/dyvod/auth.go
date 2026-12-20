package dyvod

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"myvideo/internal/dy"
	"myvideo/internal/vod"
	"myvideo/internal/webpage"
)

// Douyin's login is the one its own page makes: the user scans the code
// the page shows, and the session it then holds, bound to this device by
// the page's scripts, is the one the client reads with. Writes go through
// the same page (dy.Web), never from Go with the session's cookies: Douyin
// logs such a session out everywhere. As MyDouyin does (internal/app/web.go).

var _ vod.Auth = (*Provider)(nil)

const site = "douyin.com"

// PageOptions is Douyin's page, for the app to make under a window and
// give to UsePage.
func PageOptions() webpage.Options {
	ua := ""
	if runtime.GOOS == "darwin" {
		// Fixed, not read from Safari: the user agent is part of the device
		// the login is bound to.
		ua = "Version/27.2 Safari/605.1.15"
	}
	return webpage.Options{
		Home:            dy.LoginURL,
		SignHTML:        signPage,
		SignReadyJS:     signPageCheckJS,
		FullReadyJS:     fullPageCheckJS,
		UserAgentSuffix: ua,
		PreloadScript:   pointerSeenJS,
		ReadyJS:         pointerWarmJS,
	}
}

// Douyin's security SDK holds back the page's every request, fetches
// included, until the document has seen a mousemove; held back, a read
// times out as dy.ErrVerify. The hidden page never sees a real mousemove on
// its own, so Douyin held back every reply read through it and the app
// brought up its verification (MyDouyin #363, #421; ported from its
// internal/app/web.go).
//
// pointerSeenJS, preloaded into each document, notes a move of the real
// pointer. pointerWarmJS, run once the page's SDKs are ready, gives a
// document that saw none one move at its middle and the SDK 0.3 s to let
// its requests go; a document that saw one, real or given, gets none, so a
// captcha the user solves sees only the user's moves.
const (
	pointerSeenJS = `addEventListener("mousemove", e => { if (e.isTrusted) window.__mdPointerSeen = true; }, { capture: true, passive: true });`
	pointerWarmJS = `if (!window.__mdPointerSeen) {
  window.__mdPointerSeen = true;
  document.dispatchEvent(new MouseEvent("mousemove", { clientX: Math.round(innerWidth / 2), clientY: Math.round(innerHeight / 2), bubbles: true }));
  await new Promise(r => setTimeout(r, 300));
}
return "";`
)

// page is the webpage.Page as dy.Web.
type page struct{ p *webpage.Page }

func (w page) Eval(ctx context.Context, js string) ([]byte, error) { return w.p.Eval(ctx, js) }
func (w page) Load(ctx context.Context, url string, shown bool) error {
	return w.p.Load(ctx, url, shown)
}
func (w page) Cookies() ([]dy.Cookie, error) { return cookies() }

// cookies are WebKit's douyin.com cookies as dy keeps them.
func cookies() ([]dy.Cookie, error) {
	list, err := webpage.Cookies(site)
	if err != nil {
		return nil, err
	}
	return dyCookies(list), nil
}

func dyCookies(list []mygo.Cookie) []dy.Cookie {
	cs := make([]dy.Cookie, len(list))
	for i, k := range list {
		cs[i] = dy.Cookie{Name: k.Name, Value: k.Value, Domain: k.Domain, Path: k.Path, Secure: k.Secure, HTTPOnly: k.HTTPOnly}
		if !k.Expires.IsZero() {
			cs[i].Expires = k.Expires.Unix()
		}
	}
	return cs
}

// sessionID is the session cookie of cs, or "".
func sessionID(cs []dy.Cookie) string {
	for _, c := range cs {
		if c.Name == "sessionid" {
			return c.Value
		}
	}
	return ""
}

// UsePage gives the Provider Douyin's page: its login and writes go
// through it. Without one Douyin is read signed out.
func (p *Provider) UsePage(pg *webpage.Page) {
	p.mu.Lock()
	p.page = pg
	p.mu.Unlock()
	p.c.SetWeb(page{pg})
}

func (p *Provider) webPage() *webpage.Page {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.page
}

// Start reads the login WebKit keeps, as the app starts, and calls done
// once it knows whether there is one.
func (p *Provider) Start(done func()) {
	go func() {
		defer done()
		cs, err := cookies()
		switch {
		case err != nil:
			// WebKit did not answer: go on with what the client kept, if
			// Douyin knows it.
			if p.loadSelf() {
				p.setSignedIn(true)
			}
		case !dy.LoggedIn(cs):
			p.c.Logout() // a cookies.json of a login WebKit no longer has
		default:
			// Douyin turns a read from Go away now and then: only the page
			// saying the session is gone logs it out (MyDouyin's
			// resolveStartupLogin).
			if ok, err := p.c.CheckLogin(cs); (err != nil || !ok) && p.pageCheck(30*time.Second) == checkInvalid {
				p.c.Logout()
				return
			}
			if p.c.SaveCookies(cs) == nil {
				p.setSignedIn(true)
				p.loadSelf()
			}
		}
	}()
	p.watchOnce.Do(func() { go p.watchSession() })
}

// OnSessionLost has fn told, off the main thread, when Douyin lets the
// session signed in go while the app runs: the account is signed out by
// then, and its avatar should give way to the sign-in.
func (p *Provider) OnSessionLost(fn func()) {
	p.mu.Lock()
	p.onLost = fn
	p.mu.Unlock()
}

// sessionEvery is how often a session signed in is checked: Douyin may let
// it go (another device's login, its own risk control) with nothing read
// refused, as the feeds read on signed out.
const sessionEvery = 10 * time.Minute

// watchSession checks the session signed in every sessionEvery, as Start
// does: Go asks first, and only when it is turned away is the page asked,
// whose word alone signs out.
func (p *Provider) watchSession() {
	for range time.Tick(sessionEvery) {
		p.mu.Lock()
		on := p.signed && !p.loggingIn
		p.mu.Unlock()
		if !on {
			continue
		}
		cs, err := cookies()
		switch {
		case err != nil:
		case !dy.LoggedIn(cs):
			p.sessionLost()
		default:
			if ok, err := p.c.CheckLogin(cs); err != nil || !ok {
				p.sessionDoubt()
			}
		}
	}
}

// sessionDoubt has the page asked, once at a time, whether the session
// signed in still holds, after Douyin refused a read or write for want of
// a login: a read from Go is turned away now and then, so only the page
// saying it is gone signs out.
func (p *Provider) sessionDoubt() {
	p.mu.Lock()
	if !p.signed || p.loggingIn || p.rechecking {
		p.mu.Unlock()
		return
	}
	p.rechecking = true
	check := p.check
	p.mu.Unlock()
	if check == nil {
		check = p.pageCheck
	}
	go func() {
		gone := check(30*time.Second) == checkInvalid
		p.mu.Lock()
		p.rechecking = false
		p.mu.Unlock()
		if gone {
			p.sessionLost()
		}
	}()
}

// sessionLost signs out a session Douyin let go, as Start does one found
// gone, and tells the app.
func (p *Provider) sessionLost() {
	p.mu.Lock()
	was := p.signed && !p.loggingIn
	if was {
		p.signed, p.self = false, nil
	}
	fn := p.onLost
	p.mu.Unlock()
	if !was {
		return
	}
	p.c.Logout()
	if fn != nil {
		fn()
	}
}

type loginCheck string

const (
	checkValid   loginCheck = "valid"
	checkInvalid loginCheck = "invalid"
)

// pageCheck asks Douyin, from the page, whether its session holds: valid,
// invalid, or "" when it cannot tell.
func (p *Provider) pageCheck(timeout time.Duration) loginCheck {
	pg := p.webPage()
	if pg == nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	b, err := pg.Eval(ctx, dy.LoginCheckJS)
	var res string
	if err != nil || json.Unmarshal(b, &res) != nil {
		return ""
	}
	return loginCheck(res)
}

func (p *Provider) setSignedIn(on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.signed = on
	if !on {
		p.self = nil
	}
}

// loadSelf reads the account signed in. The login does not wait on it: the
// read goes from Go, which Douyin turns away now and then.
func (p *Provider) loadSelf() bool {
	u, err := p.c.Self()
	if err != nil || u.ID == "" {
		return false
	}
	p.mu.Lock()
	p.self = &u
	p.mu.Unlock()
	return true
}

func (p *Provider) Account() (vod.Account, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.signed {
		return vod.Account{}, false
	}
	if p.self == nil {
		return vod.Account{Name: "抖音用户"}, true // signed in, its profile not read yet
	}
	return vod.Account{ID: p.self.ID, Name: p.self.Name, Avatar: p.self.Avatar}, true
}

// loginState is what dy.LoginStateJS reads of the page.
type loginState struct {
	Src                                               string // the code, as a data URL
	Scanned, Expired, Verify, SignedIn, CaptchaHidden bool
}

func (p *Provider) loginState(ctx context.Context, pg *webpage.Page) loginState {
	var st loginState
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	js := dy.LoginStateJS
	p.mu.Lock()
	if p.verifying {
		js = "window.__mdNoTabClick = true;\n" + js // leave the verification's tabs as the user set them
	}
	p.mu.Unlock()
	if b, err := pg.EvalNow(ctx, js); err == nil {
		json.Unmarshal(b, &st)
	}
	return st
}

var _ vod.LoginCanceler = (*Provider)(nil)

// LoginQR opens Douyin's login page and reads the code it shows; called
// again in the same login, as when the page renewed its code, it reads the
// new one without loading the page anew. The app lays the page out
// meanwhile, which the code needs to show.
func (p *Provider) LoginQR(ctx context.Context) (vod.QR, error) {
	pg := p.webPage()
	if pg == nil {
		return vod.QR{}, errors.New("抖音页面还没准备好")
	}
	p.mu.Lock()
	begin := !p.loggingIn
	p.loggingIn = true
	p.mu.Unlock()
	if begin {
		was, _ := cookies() // a session Douyin let go may linger: the login is a new one
		p.mu.Lock()
		p.oldSession, p.verifying = sessionID(was), false
		p.mu.Unlock()
		if err := pg.OpenNow(dy.LoginURL); err != nil {
			p.CancelLogin()
			return vod.QR{}, err
		}
	}
	for {
		select {
		case <-ctx.Done():
			return vod.QR{}, ctx.Err()
		case <-time.After(400 * time.Millisecond):
		}
		st := p.loginState(ctx, pg)
		switch {
		case st.Verify, st.SignedIn:
			return vod.QR{}, nil // nothing to scan: PollQR says what instead
		case st.Src != "" && !st.Expired:
			img, err := dataURL(st.Src)
			if err != nil {
				return vod.QR{}, err
			}
			return vod.QR{Image: img, Key: st.Src}, nil
		}
	}
}

func dataURL(s string) ([]byte, error) {
	i := strings.IndexByte(s, ',')
	if !strings.HasPrefix(s, "data:") || i < 0 {
		return nil, errors.New("抖音的二维码读不出来")
	}
	return base64.StdEncoding.DecodeString(s[i+1:])
}

// PollQR reads how far the login on the page has come. key is the code
// shown: once the page shows another, it is QRExpired, and LoginQR reads
// the new one.
func (p *Provider) PollQR(ctx context.Context, key string) (vod.QRState, error) {
	pg := p.webPage()
	if pg == nil {
		return vod.QRExpired, errors.New("抖音页面还没准备好")
	}
	st := p.loginState(ctx, pg)
	p.mu.Lock()
	old, verified := p.oldSession, p.verifying
	if st.Verify {
		p.verifying = true
	}
	p.mu.Unlock()
	if !st.Verify {
		if cs, err := cookies(); err == nil && dy.LoggedIn(cs) && (sessionID(cs) != old || st.SignedIn || verified) {
			if p.finishLogin(ctx, pg) {
				return vod.QRConfirmed, nil
			}
		}
	}
	switch {
	case st.Verify:
		return vod.QRVerify, nil
	case st.Expired || st.Src != "" && st.Src != key:
		return vod.QRExpired, nil
	case st.Scanned:
		return vod.QRScanned, nil
	}
	return vod.QRWaiting, nil
}

// CancelLogin ends a login the user closed: the next LoginQR begins anew.
func (p *Provider) CancelLogin() {
	p.mu.Lock()
	p.loggingIn = false
	p.mu.Unlock()
}

// finishLogin keeps the session once Douyin, asked from the page, accepts
// it: a cookie alone is not enough.
func (p *Provider) finishLogin(ctx context.Context, pg *webpage.Page) bool {
	if p.pageCheck(8*time.Second) != checkValid {
		return false
	}
	cs, err := cookies()
	if err != nil || !dy.LoggedIn(cs) || p.c.SaveCookies(cs) != nil {
		return false
	}
	p.mu.Lock()
	p.signed, p.loggingIn = true, false
	p.mu.Unlock()
	p.loadSelf()          // the name and picture to show; the login stands without them
	go p.c.RefreshGuard() // the ticket guard's material, which some reads want
	return true
}

func (p *Provider) Logout(ctx context.Context) error {
	p.mu.Lock()
	p.self, p.signed, p.loggingIn = nil, false, false
	pg := p.page
	p.mu.Unlock()
	err := p.c.Logout()
	if e := webpage.ClearCookies(site); err == nil {
		err = e
	}
	if pg != nil {
		pg.Destroy()
	}
	return err
}

// signedIn is ErrLoginRequired signed out.
func (p *Provider) signedIn() (dy.User, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.signed {
		return dy.User{}, vod.ErrLoginRequired
	}
	if p.self == nil {
		return dy.User{}, nil
	}
	return *p.self, nil
}

var _ vod.Verifier = (*Provider)(nil)

// Verify passes the check Douyin held a read back for (dy.ErrVerify), as
// MyDouyin's verify: Douyin's page loads where the app shows it, then asks
// key, the path held back, itself. Douyin's scripts bring the captcha up for
// the user to pass; once the page has its answer, the client reads on.
func (p *Provider) Verify(ctx context.Context, key string) error {
	pg := p.webPage()
	if pg == nil {
		return errors.New("抖音页面还没准备好")
	}
	if err := pg.OpenNow(dy.LoginURL); err != nil {
		return err
	}
	select { // past the page before, still complete
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(500 * time.Millisecond):
	}
	q, _ := json.Marshal(key)
	answer := make(chan bool, 1)
	asked := false
	for {
		if !asked && p.captchaState(ctx, pg) == "none" {
			asked = true
			go func() {
				// The page asks only once laid out: Douyin's captcha takes the
				// page's size as it comes up, and keeps it.
				b, err := pg.Eval(ctx, `while (!(innerWidth > 0 && innerHeight > 0)) await new Promise(r => setTimeout(r, 100));
const r = await fetch(`+string(q)+`, { credentials: "include" });
return r.status === 200 && (await r.text()).length > 0;`)
				answer <- err == nil && string(b) == "true"
			}()
		}
		select {
		case ok := <-answer:
			if !ok {
				pg.Destroy() // not its failed challenge for the next try
				return errors.New("验证没有完成")
			}
			p.c.SyncCookies()
			p.c.RefreshGuard()
			p.c.KeepReplyPage() // Douyin holds Go's reads back a while after a check
			return nil
		case <-ctx.Done():
			pg.Destroy()
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// captchaState is whether the page holds Douyin's captcha: none, shown,
// hidden (its frame not loaded yet), or "" when the page did not answer.
func (p *Provider) captchaState(ctx context.Context, pg *webpage.Page) string {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	b, err := pg.Eval(ctx, dy.CaptchaStateJS)
	var s string
	if err != nil || json.Unmarshal(b, &s) != nil {
		return ""
	}
	return s
}
