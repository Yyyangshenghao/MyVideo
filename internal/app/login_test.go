package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// loginAuth answers a login's polls with the states a test gives it.
type loginAuth struct {
	vod.Auth
	qrErr    error
	states   chan vod.QRState
	mu       sync.Mutex
	codes    int
	canceled int
	logouts  int
	polls    int
}

func (f *loginAuth) LoginQR(context.Context) (vod.QR, error) {
	f.mu.Lock()
	f.codes++
	f.mu.Unlock()
	return vod.QR{URL: "https://example.com/qr", Key: "k"}, f.qrErr
}

func (f *loginAuth) PollQR(ctx context.Context, key string) (vod.QRState, error) {
	f.mu.Lock()
	f.polls++
	f.mu.Unlock()
	select {
	case s := <-f.states:
		return s, nil
	case <-ctx.Done():
		return 0, ctx.Err()
	default:
		return vod.QRWaiting, nil
	}
}

func (f *loginAuth) CancelLogin() { f.mu.Lock(); f.canceled++; f.mu.Unlock() }

func (f *loginAuth) Logout(context.Context) error {
	f.mu.Lock()
	f.logouts++
	f.mu.Unlock()
	return nil
}

func (f *loginAuth) count(n *int) int { f.mu.Lock(); defer f.mu.Unlock(); return *n }

// postQueue stands in for the window's thread: what a login posts runs
// when the test drains it.
type postQueue chan func()

func (q postQueue) post(f func()) { q <- f }

// until runs what is posted until ok, or fails after a while.
func (q postQueue) until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for !ok() {
		select {
		case f := <-q:
			f()
		case <-time.After(5 * time.Millisecond): // ok may come of what posts nothing
		case <-deadline:
			t.Fatalf("never %s", what)
		}
	}
}

func fastQRPolls(t *testing.T) {
	old, oldPage := qrPollEvery, qrPagePollEvery
	qrPollEvery, qrPagePollEvery = 5*time.Millisecond, 5*time.Millisecond
	t.Cleanup(func() { qrPollEvery, qrPagePollEvery = old, oldPage })
}

// A login shows its code, then how the scan goes, and once confirmed
// closes and reloads what the account changes.
func TestLoginConfirmed(t *testing.T) {
	fastQRPolls(t)
	q := make(postQueue, 16)
	auth := &loginAuth{states: make(chan vod.QRState, 4)}
	st := &vodState{p: fakeVOD{id: "bilibili"}, auth: auth, mine: &mineState{}}
	a := &App{post: q.post, vods: []*vodState{st}}

	a.startLogin("哔哩哔哩", auth, nil)
	l := a.login
	if l == nil || l.status != "正在生成二维码…" {
		t.Fatalf("login = %+v", l)
	}
	q.until(t, "showed the code", func() bool { return l.qr != nil })
	if l.status != "用哔哩哔哩手机 App 扫码登录" {
		t.Errorf("status %q", l.status)
	}

	auth.states <- vod.QRScanned
	q.until(t, "told the scan", func() bool { return l.status == "已扫码，请在手机上确认" })

	auth.states <- vod.QRVerify
	q.until(t, "asked to verify", func() bool { return l.verify })

	auth.states <- vod.QRConfirmed
	q.until(t, "closed on confirming", func() bool { return a.login == nil })
	if st.mine != nil {
		t.Error("the account's page kept from before signing in")
	}
	if auth.count(&auth.canceled) != 1 {
		t.Errorf("CancelLogin called %d times", auth.count(&auth.canceled))
	}
}

// An expired code dims under 刷新二维码, which reads a new one.
func TestLoginExpired(t *testing.T) {
	fastQRPolls(t)
	q := make(postQueue, 16)
	auth := &loginAuth{states: make(chan vod.QRState, 1)}
	a := &App{post: q.post}
	a.startLogin("哔哩哔哩", auth, nil)
	l := a.login
	q.until(t, "showed the code", func() bool { return l.qr != nil })
	auth.states <- vod.QRExpired
	q.until(t, "expired", func() bool { return l.expired })
	if l.status != "二维码已过期" {
		t.Errorf("status %q", l.status)
	}
	polls := auth.count(&auth.polls)
	time.Sleep(30 * time.Millisecond)
	if n := auth.count(&auth.polls); n != polls {
		t.Errorf("polled %d more times after the code expired", n-polls)
	}

	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Box(c).Fill().Children(func() { a.loginSheet(c) })
	}, 800, 600)
	tt.Frame()
	if !tt.HasText("登录哔哩哔哩") || !tt.HasText("二维码已过期") {
		t.Fatalf("sheet shows %v", tt.Texts())
	}
	if err := tt.Click("刷新二维码"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.login == nil || a.login == l || a.login.expired {
		t.Fatal("刷新二维码 did not start a new login")
	}
	q.until(t, "read a new code", func() bool { return auth.count(&auth.codes) == 2 })

	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.login != nil {
		t.Error("取消 left the login open")
	}
}

// A code that cannot be read says so; a login closed stops polling, and
// what it had posted touches nothing.
func TestLoginFailsAndCloses(t *testing.T) {
	fastQRPolls(t)
	q := make(postQueue, 16)
	auth := &loginAuth{qrErr: errors.New("网络错误")}
	a := &App{post: q.post}
	a.startLogin("抖音", auth, nil)
	l := a.login
	q.until(t, "told the failure", func() bool { return strings.HasPrefix(l.status, "二维码生成失败") })

	auth = &loginAuth{states: make(chan vod.QRState, 1)}
	a.startLogin("抖音", auth, nil)
	l = a.login
	q.until(t, "showed the code", func() bool { return l.qr != nil })
	a.closeLogin()
	if a.login != nil || auth.count(&auth.canceled) != 1 {
		t.Fatalf("closed: login %v, canceled %d", a.login, auth.count(&auth.canceled))
	}
	auth.states <- vod.QRConfirmed // too late: the poll has stopped
	time.Sleep(30 * time.Millisecond)
	for len(q) > 0 {
		(<-q)()
	}
	if len(auth.states) != 1 {
		t.Error("polled after closing")
	}
}

func TestLogoutReloads(t *testing.T) {
	q := make(postQueue, 4)
	auth := &loginAuth{}
	st := &vodState{p: fakeVOD{id: "bilibili"}, auth: auth, mine: &mineState{}}
	a := &App{post: q.post, vods: []*vodState{st}}
	a.logout(auth)
	q.until(t, "reloaded after logging out", func() bool { return st.mine == nil })
	if auth.count(&auth.logouts) != 1 {
		t.Errorf("logouts %d", auth.count(&auth.logouts))
	}
}

func TestQRBitmap(t *testing.T) {
	if b, err := qrBitmap(vod.QR{}); b != nil || err != nil {
		t.Errorf("no code: %v, %v", b, err)
	}
	if b, err := qrBitmap(vod.QR{URL: "https://example.com"}); b == nil || err != nil {
		t.Errorf("a URL: %v, %v", b, err)
	}
	if _, err := qrBitmap(vod.QR{Image: []byte("not a png")}); err == nil {
		t.Error("a bad picture: no error")
	}
}
