package app

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

type coinVOD struct{ picVOD }

func (coinVOD) Coin(context.Context, vod.Target, int, bool) error { return nil }
func (coinVOD) Triple(context.Context, vod.Target) (vod.Relation, error) {
	return vod.Relation{}, nil
}

type coinAuth struct {
	vod.Auth
	coins float64
}

func (a coinAuth) Account() (vod.Account, bool) { return vod.Account{ID: "1", Coins: a.coins}, true }

// The sheet offers what the video still takes and the account can give:
// one coin given leaves one; a balance of one leaves one; 2 picks two
// when both are open.
func TestCoinSheet(t *testing.T) {
	for _, tc := range []struct {
		name    string
		given   int
		balance float64
		want    int // the coins 2 leaves chosen
	}{{"open", 0, 10, 2}, {"given one", 1, 10, 1}, {"poor", 0, 1, 1}} {
		st := &vodState{p: coinVOD{}, auth: coinAuth{coins: tc.balance}}
		vw := &videoWindow{app: &App{}, st: st, key: "k", video: vod.Video{ID: "1"}}
		rel := &vod.Relation{Coins: tc.given}
		vw.ix.rel, vw.ix.relTarget = rel, vw.target()
		vw.openCoins(rel)
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(appTheme)
			ui.Box(c).Fill().Background(colSidebar)
			vw.coinSheetView(c)
		}, 900, 600)
		for range 6 {
			tt.Frame()
			tt.Advance(100 * time.Millisecond)
		}
		if tc.name == "open" {
			shotTo(t, tt, "coin-sheet.png")
		}
		tt.Key(0, ui.Key2)
		tt.Frame()
		if vw.ix.coin.n != tc.want {
			t.Errorf("%s: 2 pressed chose %d, want %d", tc.name, vw.ix.coin.n, tc.want)
		}
		if !vw.ix.coin.like {
			t.Errorf("%s: 同时点赞 starts off", tc.name)
		}
		if tc.name == "open" {
			for range 4 {
				tt.Advance(100 * time.Millisecond)
				tt.Frame()
			}
			shotTo(t, tt, "coin-sheet-2.png")
		}
	}
}
