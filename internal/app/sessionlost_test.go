package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A session the platform let go while the app ran takes the avatar at the
// top right away for the sign-in, and the toast says why.
func TestSessionLostShowsSignIn(t *testing.T) {
	auth := &fakeAuth{in: true}
	st := &vodState{p: fakeVOD{id: "douyin"}, auth: auth}
	p := &platform{id: "douyin", name: "抖音", vod: st}
	a := &App{cur: p, platforms: []*platform{p}, vods: []*vodState{st}}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appTheme).Fill().Children(func() { a.accountButton(c) })
	}, 200, 80)
	tt.Frame()
	if _, ok := tt.Find("我的"); !ok {
		t.Fatal("signed in, no avatar")
	}
	auth.in = false
	a.sessionLost("抖音")
	tt.Frame()
	if _, ok := tt.Find("我的"); ok {
		t.Fatal("the avatar still shows over an account signed out")
	}
	if _, ok := tt.Find("扫码登录抖音"); !ok {
		t.Fatal("no sign-in")
	}
	if a.toastMsg != "抖音登录已失效，请重新扫码登录" {
		t.Fatalf("toast = %q", a.toastMsg)
	}
}
