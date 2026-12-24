package app

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"
	qrcode "github.com/skip2/go-qrcode"

	"myvideo/internal/vod"
	"myvideo/internal/webpage"
)

// login is a QR sign-in shown over the browser window.
type login struct {
	name    string // the platform's, as 哔哩哔哩
	auth    vod.Auth
	page    *webpage.Page // the platform's own page the login is on, if any (Douyin)
	qr      *ui.Bitmap
	expired bool // the code shows dimmed under a way to read a new one
	status  string
	verify  bool // the platform asks more than the scan, on its page, which shows
	cancel  context.CancelFunc
}

// openLogin is the sign-in of st's platform.
func (a *App) openLogin(st *vodState) {
	a.startLogin(st.p.Name(), st.auth, st.page)
}

// startLogin shows a QR code for auth's sign-in and polls it until it is
// scanned and confirmed, it expires, or the sheet closes. page is the
// platform's own page the login is on, or nil.
func (a *App) startLogin(name string, auth vod.Auth, page *webpage.Page) {
	a.closeLogin()
	ctx, cancel := context.WithCancel(context.Background())
	l := &login{name: name, auth: auth, page: page, status: "正在生成二维码…", cancel: cancel}
	a.login = l
	if l.page != nil {
		// Its code shows only on a page laid out: make it now, for this
		// frame to lay it out under the sheet; LoginQR goes on from there.
		if err := l.page.Open(""); err != nil {
			l.status = "登录页打不开：" + humanErr(err)
			return
		}
		l.page.SetShown(true)
	}
	go a.pollLogin(ctx, l)
}

// pollLogin reads the code, and how its scan goes, until the login ends.
func (a *App) pollLogin(ctx context.Context, l *login) {
	set := func(fn func()) {
		a.update(func() {
			if a.login == l {
				fn()
			}
		})
	}
	for {
		qr, err := l.auth.LoginQR(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			set(func() { l.status = "二维码生成失败：" + humanErr(err) })
			return
		}
		bmp, err := qrBitmap(qr)
		if err != nil {
			set(func() { l.status = "二维码生成失败：" + humanErr(err) })
			return
		}
		set(func() {
			if bmp != nil {
				l.qr, l.status = bmp, "用"+l.name+"手机 App 扫码登录"
			}
		})
		if a.pollQR(ctx, l, qr, set) {
			return
		}
		// The platform's page put up a new code: read it.
	}
}

// qrBitmap draws qr: its picture, or its URL as a code; nil for neither, as
// when the platform's page asks to verify instead.
func qrBitmap(qr vod.QR) (*ui.Bitmap, error) {
	png := qr.Image
	if png == nil && qr.URL != "" {
		var err error
		if png, err = qrcode.Encode(qr.URL, qrcode.Medium, 512); err != nil {
			return nil, err
		}
	}
	if png == nil {
		return nil, nil
	}
	return ui.DecodeBitmap(png)
}

// How often a code is polled: one the platform's page drew, sooner.
var qrPollEvery, qrPagePollEvery = 2 * time.Second, 600 * time.Millisecond

// pollQR polls qr until the login ends (true), or until a code the
// platform's page drew expires, which says to read its next one (false).
func (a *App) pollQR(ctx context.Context, l *login, qr vod.QR, set func(func())) bool {
	every := qrPollEvery
	if l.page != nil {
		every = qrPagePollEvery // the page renews its code itself
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return true
		case <-tick.C:
		}
		state, err := l.auth.PollQR(ctx, qr.Key)
		if ctx.Err() != nil {
			return true
		}
		if err != nil {
			continue // a missed poll: ask again
		}
		switch state {
		case vod.QRScanned:
			set(func() { l.status = "已扫码，请在手机上确认" })
		case vod.QRVerify:
			set(func() { l.verify = true })
		case vod.QRExpired:
			if l.page != nil {
				return false
			}
			set(func() { l.expired, l.status = true, "二维码已过期" })
			return true
		case vod.QRConfirmed:
			a.update(func() {
				if a.login == l {
					a.closeLogin()
				}
				a.signedIn()
			})
			return true
		}
	}
}

func (a *App) closeLogin() {
	if l := a.login; l != nil {
		l.cancel()
		if c, ok := l.auth.(vod.LoginCanceler); ok {
			c.CancelLogin()
		}
		if l.page != nil {
			l.page.SetShown(false)
		}
		a.login = nil
	}
}

// signedIn reloads what the account changes: the feeds of every platform.
func (a *App) signedIn() {
	for _, st := range a.vods {
		st.resetFeeds()
	}
	a.readFollows(true) // who is followed, as the account now signed in has it
}

// sessionLost is a platform's session gone while the app ran: its avatar
// gives way to the sign-in, the feeds read signed out, and the toast says
// why, rather than the avatar staying over an account no longer signed in.
func (a *App) sessionLost(name string) {
	a.signedIn()
	a.toast(name + "登录已失效，请重新扫码登录")
}

func (a *App) logout(auth vod.Auth) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = auth.Logout(ctx)
		a.update(a.signedIn)
	}()
}

// loginSheet draws the login over the window, when one is open.
func (a *App) loginSheet(c *ui.Context) {
	l := a.login
	if l == nil {
		return
	}
	t := c.Theme()
	var view ui.NativeWebView
	if l.page != nil && l.page.View() != nil {
		view = l.page.View()
	}
	ui.Themed(c.Key("login-scrim"), raisedTheme(t)).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Background(inksOf(c).scrim).ZIndex(50).Children(func() {
		if l.verify && view != nil {
			w, h := c.Size()
			ui.Column(c.Key("login-page")).Width(min(960, w-48)).Height(min(660, h-48)).Radius(14).Clip().Background(inksOf(c).pop).Shadow(0, 8, 24, 0, inksOf(c).shadow).Children(func() {
				ui.Row(c).Height(48).Padding(0, 16).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "请在下方完成登录或身份验证").Bold().Grow(1)
					if iconPill(c.Key("login-close"), iconClear, "取消", false).Clicked() {
						a.closeLogin()
					}
				})
				ui.WebView(c, view).Grow(1)
			})
			return
		}
		ui.Box(c.Key("login-card")).Size(320, 400).Radius(14).Clip().Shadow(0, 8, 24, 0, inksOf(c).shadow).Children(func() {
			if view != nil { // the platform's page, laid out for its code to show, under what covers it
				ui.WebView(c, view).Absolute().Top(0).Left(0).Right(0).Bottom(0)
			}
			// Absolute too, to paint after the page: a positioned element paints over one in the flow.
			ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Padding(24).Gap(14).Background(inksOf(c).pop).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "登录"+l.name).Bold().FontSize(17)
				ui.Box(c).Size(220, 220).Radius(8).Clip().Background(ui.RGB(255, 255, 255)).Center().Children(func() {
					if l.qr != nil {
						ui.Image(c, l.qr).Size(208, 208)
					} else {
						ui.Spinner(c)
					}
					if l.expired {
						ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Background(ui.RGBA(18, 18, 18, 0.82)).Children(func() {
							if iconPill(c.Key("login-again"), iconReload, "刷新二维码", true).Clicked() {
								a.startLogin(l.name, l.auth, l.page)
							}
						})
					}
				})
				ui.Text(c, l.status).TextColor(t.TextMuted).FontSize(13).TextAlign(ui.Center).MaxLines(2).Ellipsis("…").MaxWidth(272)
				ui.Spacer(c)
				ui.Row(c).Gap(8).Children(func() {
					if view != nil { // also the way on when the page shows no code
						if iconPill(c.Key("login-web"), iconGlobe, "网页登录", false).Clicked() {
							l.verify = true
						}
					}
					if iconPill(c.Key("login-close"), iconClear, "取消", false).Clicked() {
						a.closeLogin()
					}
				})
			})
		})
	})
}
