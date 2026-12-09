package app

import (
	"context"
	"errors"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// A platform may hold a read back until the user passes its check, a
// captcha, on the platform's own page (vod.VerifyRequired). The page then
// shows over the browser window until the check is passed or let go.

type verifySheet struct {
	st     *vodState
	cancel context.CancelFunc
}

// verifyKey is the check err asks for, if it asks one st can pass.
func verifyKey(st *vodState, err error) (string, bool) {
	var vr *vod.VerifyRequired
	if !errors.As(err, &vr) || st.page == nil {
		return "", false
	}
	if _, ok := st.p.(vod.Verifier); !ok {
		return "", false
	}
	return vr.Key, true
}

// openVerify brings the check up; done runs on the main thread when it
// ends, with nil once passed.
func (a *App) openVerify(st *vodState, key string, done func(err error)) {
	v, ok := st.p.(vod.Verifier)
	if !ok || st.page == nil {
		return
	}
	a.closeLogin()
	a.closeVerify()
	// Made now, for this frame to lay it out: the check takes the page's size.
	if err := st.page.Open(""); err != nil {
		done(err)
		return
	}
	st.page.SetShown(true)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	vs := &verifySheet{st: st, cancel: cancel}
	a.verify = vs
	a.win.Focus()
	go func() {
		err := v.Verify(ctx, key)
		a.win.Update(func() {
			if a.verify != vs {
				return // closed already
			}
			a.closeVerify()
			done(err)
		})
	}()
}

func (a *App) closeVerify() {
	if vs := a.verify; vs != nil {
		vs.cancel()
		vs.st.page.SetShown(false)
		a.verify = nil
	}
}

// verifyView draws the check over the window, when one is open.
func (a *App) verifyView(c *ui.Context) {
	vs := a.verify
	if vs == nil {
		return
	}
	t := c.Theme()
	view := vs.st.page.View()
	ui.Column(c.Key("verify-scrim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Background(colScrim).ZIndex(50).Children(func() {
		w, h := c.Size()
		ui.Column(c.Key("verify-page")).Width(min(960, w-48)).Height(min(660, h-48)).Radius(14).Clip().Background(t.Surface).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.5)).Children(func() {
			ui.Row(c).Height(48).Padding(0, 16).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "请在下方完成"+vs.st.p.Name()+"的验证，完成后会自动继续").Bold().Grow(1)
				if iconPill(c.Key("verify-close"), iconClear, "取消", false).Clicked() {
					a.closeVerify()
				}
			})
			if view != nil {
				ui.WebView(c, view).Grow(1)
			} else {
				ui.Column(c).Grow(1).Center().Children(func() { ui.Spinner(c) })
			}
		})
	})
}

// retryButton is what a list or the comments offer when a read failed: the
// platform's check when it asks one, else 重试.
func (a *App) retryButton(c *ui.Context, st *vodState, key string, err error, retry func(), label string) {
	if k, ok := verifyKey(st, err); ok {
		if iconPill(c.Key(key+"-verify"), iconShield, "去验证", true).Clicked() {
			a.openVerify(st, k, func(err error) {
				if err == nil {
					retry()
				}
			})
		}
		return
	}
	if iconPill(c.Key(key+"-retry"), iconReload, label, false).Clicked() {
		retry()
	}
}
