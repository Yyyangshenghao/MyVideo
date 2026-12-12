package app

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// 投币, after Bilibili's own: a sheet over the player with two cards, one
// coin or two, a switch that likes the video too, and the coins the
// account has left. A video takes two coins at most from an account.

type coinSheet struct {
	open bool
	n    int  // the coins chosen: 1 or 2
	like bool // 同时点赞
	busy bool
}

// coinsLeft is how many more coins the video takes from the account.
func coinsLeft(rel *vod.Relation) int { return max(0, 2-rel.Coins) }

// openCoins opens the sheet at one coin, liking too unless it is liked.
func (vw *videoWindow) openCoins(rel *vod.Relation) {
	vw.ix.coin = coinSheet{open: true, n: 1, like: !rel.Liked}
}

// coinBalance is the coins the account has to give, less those given
// since it was read; ok is false when the platform does not say.
func (vw *videoWindow) coinBalance() (float64, bool) {
	if vw.st.auth == nil {
		return 0, false
	}
	acc, ok := vw.st.auth.Account()
	if !ok {
		return 0, false
	}
	return max(0, acc.Coins-vw.st.coinsSpent), true
}

// coinSheetView is the sheet, while it is open.
func (vw *videoWindow) coinSheetView(c *ui.Context) {
	cs := &vw.ix.coin
	in, ok := capability[vod.Coiner](vw)
	rel := vw.ix.rel
	if !cs.open || !ok || rel == nil {
		cs.open = false
		return
	}
	t := c.Theme()
	left := coinsLeft(rel)
	balance, known := vw.coinBalance()
	usable := func(n int) bool { return n <= left && (!known || balance >= float64(n)) }
	if !usable(cs.n) && usable(1) {
		cs.n = 1
	}
	give := func() {
		if cs.busy || !usable(cs.n) {
			return
		}
		n, like, target := cs.n, cs.like && !rel.Liked, vw.ix.relTarget
		cs.busy = true
		vw.act(func(ctx context.Context) error { return in.Coin(ctx, target, n, like) }, func(err error) {
			cs.busy = false
			if err != nil {
				vw.sayErr("投币", err)
				return
			}
			cs.open = false
			rel.Coins += n
			vw.st.coinsSpent += float64(n)
			for range n {
				vw.bump(&vw.detail, func(s *vod.Stats) *int64 { return &s.Coins }, true)
			}
			if like {
				rel.Liked = true
				vw.bump(&vw.detail, func(s *vod.Stats) *int64 { return &s.Likes }, true)
			}
			msg := fmt.Sprintf("投了 %d 枚硬币", n)
			if like {
				msg += "，并点了赞"
			}
			vw.say(msg)
		})
	}
	ui.DialogBase(c.Key("coin-sheet"), &cs.open, func(back, panel ui.Element) {
		for n, k := range []ui.Key{ui.Key1, ui.Key2} {
			if panel.OverlayShortcut(0, k) && usable(n+1) {
				cs.n = n + 1
			}
		}
		if panel.OverlayShortcut(0, ui.KeyEnter) {
			give()
		}
		back.Background(ui.RGBA(0, 0, 0, 0.62))
		panel.Width(380).Gap(18).Padding(20).Radius(16).Background(sidePanelBg).Border(1, ui.RGBA(255, 255, 255, 0.06)).
			Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.5)).Label("投币")
		panel.Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Start).Children(func() {
				ui.Column(c).Grow(1).Gap(4).Children(func() {
					ui.Text(c, "给 UP 主投币").FontSize(17).FontWeight(700)
					note := "每个视频最多投 2 枚"
					if rel.Coins > 0 {
						note = fmt.Sprintf("已投 %d 枚，还能再投 %d 枚", rel.Coins, left)
					}
					if known {
						note += fmt.Sprintf(" · 余额 %s", coinAmount(balance))
					}
					ui.Text(c, note).FontSize(12).FontFeatures("tnum").TextColor(t.TextMuted)
				})
				if viewerButton(c, "coin-close", iconClear, "关闭（Esc）").Clicked() {
					cs.open = false
				}
			})
			ui.Row(c).Gap(12).Children(func() {
				for n := 1; n <= 2; n++ {
					why := ""
					switch {
					case n > left:
						why = "超过上限"
					case known && balance < float64(n):
						why = "硬币不足"
					}
					if coinCard(c, n, cs.n == n, why) {
						cs.n = n
					}
				}
			})
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				if !rel.Liked {
					ui.Switch(c.Key("coin-like"), &cs.like).Label("同时点赞")
					ui.Text(c, "同时点赞").FontSize(13).TextColor(t.TextMuted)
				}
				ui.Spacer(c)
				label := fmt.Sprintf("投 %d 枚（回车）", cs.n)
				ok := ui.ButtonBase(c.Key("coin-give")).Size(44, 44).Radius(22).Shrink(0).Cursor(ui.CursorPointer).
					Label(label).Tooltip(label).Disabled(cs.busy || !usable(cs.n)).Transition(hoverFade)
				bg := colBiliPink
				switch {
				case cs.busy || !usable(cs.n):
					bg = colBiliPink.Alpha(0.35)
				case ok.Pressed():
					bg = colBiliPinkPressed
				case ok.Hovered():
					bg = colBiliPinkHover
				}
				ok.Background(bg).TextColor(colOnMedia).Center().Children(func() {
					if cs.busy {
						ui.Spinner(c).Size(18, 18)
						return
					}
					pressedIcon(c, ok, iconConfirm, 20)
				})
				if ok.Clicked() {
					give()
				}
			})
		})
	})
}

// coinCard is the choice of n coins: n coins drawn over "n 枚", chosen in
// a ring of Bilibili's pink; why, if not "", is why it cannot be chosen. It
// reports a click on it.
func coinCard(c *ui.Context, n int, chosen bool, why string) bool {
	t := c.Theme()
	off := why != ""
	b := ui.ButtonBase(c.Key(fmt.Sprint("coin-card-", n))).Grow(1).Basis(0).Height(132).Radius(12).Column().
		Gap(12).Center().Cursor(ui.CursorPointer).FocusRing(false).Label(fmt.Sprintf("%d 枚硬币（%d）", n, n)).Disabled(off)
	bg, ring := t.Surface, ui.RGBA(255, 255, 255, 0)
	switch {
	case off:
	case chosen:
		bg, ring = t.SurfaceHover, colBiliPink
	case b.Hovered():
		bg = t.SurfaceHover
	}
	bg = b.AnimateColor("bg", bg, ui.Animation{Duration: 140 * time.Millisecond})
	ring = b.AnimateColor("ring", ring, ui.Animation{Duration: 140 * time.Millisecond})
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.97
	}
	b.Background(bg).Border(1.5, ring).AnimatePose(pose, ui.Snappy)
	if off {
		b.Opacity(0.4)
	}
	b.Children(func() {
		const size = 40
		w := float32(size + (n-1)*28)
		ui.Box(c).Size(w, size).Children(func() {
			for i := range n {
				coinFace(c, size, chosen && !off).Absolute().Left(float32(i) * 28).Top(0)
			}
		})
		ui.Column(c).Gap(2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("%d 枚", n)).FontSize(15).FontWeight(700).FontFeatures("tnum")
			if why != "" {
				ui.Text(c, why).FontSize(11).TextColor(t.TextMuted)
			}
		})
	})
	return b.Clicked()
}

// coinFace is one coin, size wide: Bilibili's pink with 币 when lit, an
// outline otherwise; a ring of the sheet's ground keeps two apart.
func coinFace(c *ui.Context, size float32, lit bool) ui.Element {
	t := c.Theme()
	bg, fg, edge := t.SurfacePressed, t.TextMuted, t.TextMuted.Alpha(0.6)
	if lit {
		bg, fg, edge = colBiliPink, colOnMedia, colBiliPink
	}
	return ui.Box(c).Size(size, size).Radius(size / 2).Background(sidePanelBg).Center().Children(func() {
		ui.Box(c).Size(size-4, size-4).Radius((size-4)/2).Background(bg).Border(1.5, edge).Center().Children(func() {
			ui.Text(c, "币").FontSize(size * 0.42).FontWeight(700).TextColor(fg)
		})
	})
}

// coinAmount is a balance of coins, as 12 or 12.5.
func coinAmount(f float64) string {
	if f == float64(int64(f)) {
		return fmt.Sprint(int64(f))
	}
	return fmt.Sprintf("%.1f", f)
}
