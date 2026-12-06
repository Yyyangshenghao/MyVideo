package app

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"
	qrcode "github.com/skip2/go-qrcode"

	"myvideo/internal/vod"
)

// login is a QR sign-in shown over the browser window.
type login struct {
	name   string // the platform's, as 哔哩哔哩
	auth   vod.Auth
	qr     *ui.Bitmap
	status string
	cancel context.CancelFunc
}

// openLogin shows a QR code for auth and polls it until it is scanned and
// confirmed, it expires, or the sheet closes.
func (a *App) openLogin(name string, auth vod.Auth) {
	a.closeLogin()
	ctx, cancel := context.WithCancel(context.Background())
	l := &login{name: name, auth: auth, status: "正在生成二维码…", cancel: cancel}
	a.login = l
	go func() {
		qr, err := auth.LoginQR(ctx)
		if err != nil {
			a.win.Update(func() { l.status = "二维码生成失败：" + err.Error() })
			return
		}
		png, err := qrcode.Encode(qr.URL, qrcode.Medium, 512)
		var bmp *ui.Bitmap
		if err == nil {
			bmp, err = ui.DecodeBitmap(png)
		}
		if err != nil {
			a.win.Update(func() { l.status = "二维码生成失败：" + err.Error() })
			return
		}
		a.win.Update(func() { l.qr, l.status = bmp, "用"+name+"手机 App 扫码登录" })
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			state, err := auth.PollQR(ctx, qr.Key)
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				continue // a missed poll: ask again
			}
			switch state {
			case vod.QRScanned:
				a.win.Update(func() { l.status = "已扫码，请在手机上确认" })
			case vod.QRExpired:
				a.win.Update(func() { l.qr, l.status = nil, "二维码已过期" })
				return
			case vod.QRConfirmed:
				a.win.Update(func() {
					if a.login == l {
						a.login = nil
					}
					a.signedIn()
				})
				return
			}
		}
	}()
}

func (a *App) closeLogin() {
	if a.login != nil {
		a.login.cancel()
		a.login = nil
	}
}

// signedIn reloads what the account changes: the feeds of every platform.
func (a *App) signedIn() {
	for _, st := range a.vods {
		st.resetFeeds()
	}
}

func (a *App) logout(auth vod.Auth) {
	go func() {
		_ = auth.Logout(context.Background())
		a.win.Update(a.signedIn)
	}()
}

// loginSheet draws the login over the window, when one is open.
func (a *App) loginSheet(c *ui.Context) {
	l := a.login
	if l == nil {
		return
	}
	t := c.Theme()
	ui.Column(c.Key("login-scrim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Background(ui.RGBA(0, 0, 0, 0.55)).ZIndex(50).Children(func() {
		ui.Column(c).Width(320).Padding(24).Gap(14).Radius(14).Background(t.Surface).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "登录"+l.name).Bold().FontSize(17)
			ui.Box(c).Size(220, 220).Radius(8).Background(ui.RGB(255, 255, 255)).Center().Children(func() {
				if l.qr != nil {
					ui.Image(c, l.qr).Size(208, 208)
				} else {
					ui.Spinner(c)
				}
			})
			ui.Text(c, l.status).TextColor(t.TextMuted).FontSize(13)
			ui.Row(c).Gap(8).Children(func() {
				if l.qr == nil && l.status == "二维码已过期" {
					if ui.Button(c.Key("login-again"), "刷新二维码").Clicked() {
						a.openLogin(l.name, l.auth)
					}
				}
				if ui.Button(c.Key("login-close"), "取消").Clicked() {
					a.closeLogin()
				}
			})
		})
	})
}
