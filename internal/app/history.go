package app

import (
	"strconv"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"myvideo/internal/site"
	"myvideo/internal/vod"
)

var iconHistory = svgIcon(`<circle cx="12" cy="12" r="8.5"/><path d="M12 7.5V12l3 2"/>`)

// historyButton is the way to 观看记录 at the top right.
func (a *App) historyButton(c *ui.Context) {
	if iconPill(c.Key("history"), iconHistory, "观看记录", false).Clicked() {
		a.historyOpen = !a.historyOpen
		a.windowsOpen, a.followsOpen, a.mineOpen = false, false, false
	}
}

// historyPanel is 观看记录: the rooms and videos watched on every
// platform, latest first, to open again where they were left; right is
// the panel's distance from the window's right edge.
func (a *App) historyPanel(c *ui.Context, right float32) {
	if !a.historyOpen {
		return
	}
	t := c.Theme()
	es := a.watchLog.entries()
	c.OnWindowShortcut(0, ui.KeyEscape, func() { a.historyOpen = false })
	ui.Box(c.Key("history-backdrop")).Absolute().Top(0).Left(0).Right(0).Bottom(0).ZIndex(44).
		HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown {
				a.historyOpen = false
				return true
			}
			return false
		})
	_, h := c.Size()
	ui.Column(c.Key("history-panel")).Absolute().Top(48).Right(right).Width(420).Padding(6).Gap(2).Radius(14).
		Background(t.Surface).Border(1, t.Border).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.5)).ZIndex(45).
		TransformOrigin(0.9, 0).Transition(menuMotion).Children(func() {
		ui.Row(c).Padding(6, 6, 6, 10).Gap(2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "观看记录").FontSize(15).FontWeight(700)
			ui.Text(c, strconv.Itoa(len(es))).FontSize(13).TextColor(colFaint).FontFeatures("tnum").MarginLeft(6)
			ui.Spacer(c)
			if len(es) > 0 && panelButton(c.Key("history-clear"), iconClear, "清空观看记录", false).Clicked() {
				a.watchLog.clear()
			}
		})
		if len(es) == 0 {
			ui.Text(c, "看过的直播间和视频会出现在这里").FontSize(13).TextColor(t.TextMuted).Padding(10, 10, 14)
			return
		}
		ui.Box(c).Height(1).Margin(0, 6, 4).Background(t.Border)
		ui.Scroll(c.Key("history-list")).MaxHeight(max(160, h-140)).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				for _, e := range es {
					a.historyRow(c, e)
				}
			})
		})
	})
}

// historyRow is one entry: its cover, with how far the video was
// watched, what it is, and when; the row opens it again.
func (a *App) historyRow(c *ui.Context, e watchEntry) {
	t := c.Theme()
	key := "hist-" + e.key()
	b := ui.ButtonBase(c.Key(key)).Row().Padding(6, 6, 6, 6).Margin(0, listGutter, 0, 0).Gap(10).Radius(10).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("打开 " + e.Title).Transition(hoverFade)
	hover := b.Hovered()
	bg := t.SurfaceHover.Alpha(0)
	if hover {
		bg = t.SurfaceHover
	}
	b.Background(bg).Children(func() {
		ui.Box(c).Size(96, 54).Shrink(0).Radius(6).Background(t.SurfacePressed).Clip().Children(func() {
			if e.Cover != "" {
				netimage.Image(c, e.Cover, netimage.Options{MaxSide: 240, Fit: ui.Cover}).Fill().IgnoreInput(true)
			}
			switch {
			case e.Live:
				ui.Row(c).Absolute().Left(4).Bottom(4).Height(16).Padding(0, 5).Gap(4).Radius(8).
					Background(colScrim).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(5, 5).Radius(3).Background(colLive)
					ui.Text(c, "直播").FontSize(10).FontWeight(700).TextColor(colOnMedia)
				})
			case e.Dur > 0:
				f := float32(min(1, max(0, float64(e.Pos)/float64(e.Dur))))
				ui.Box(c).Absolute().Left(0).Right(0).Bottom(0).Height(3).Background(ui.RGBA(255, 255, 255, 0.25)).Children(func() {
					ui.Box(c).Absolute().Left(0).Top(0).Bottom(0).WidthPercent(f * 100).Background(t.Accent)
				})
			}
		})
		ui.Column(c).Grow(1).Shrink(1).Gap(3).Children(func() {
			ui.Text(c, e.Title).FontSize(13).FontWeight(700).MaxLines(2).Ellipsis("…")
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				if p := a.platformFor(e.Platform); p != nil {
					platformLogo(c, p, 14)
				}
				ui.Text(c, watchedNote(e)).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Shrink(1)
			})
		})
		if hover && panelButton(c.Key(key+"-rm"), iconClear, "从观看记录中删除", false).Clicked() {
			a.watchLog.remove(e.key())
		}
	})
	a.playOnClick(b, func() { a.openWatched(e) })
}

// watchedNote is who, when, and how far: 作者 · 3分钟前 · 看到 12:34.
func watchedNote(e watchEntry) string {
	s := commentTime(e.At)
	if e.User != "" {
		s = e.User + " · " + s
	}
	switch {
	case e.done():
		s += " · 已看完"
	case !e.Live && e.Pos > 0:
		s += " · 看到 " + clock(e.Pos)
	}
	return s
}

// openWatched opens e again: a room in a window, a video where it was left.
func (a *App) openWatched(e watchEntry) {
	a.historyOpen = false
	p := a.platformFor(e.Platform)
	if p == nil {
		return
	}
	a.wake(p)
	if e.Live {
		if p.live != nil {
			a.openRoom(p.live, site.Room{ID: e.ID, Title: e.Title, Cover: e.Cover, User: e.User, Avatar: e.Avatar})
		}
		return
	}
	if p.vod != nil {
		a.openVideo(p.vod, nil, vod.Video{ID: e.ID, Title: e.Title, Cover: e.Cover,
			Author: vod.Author{ID: e.UserID, Name: e.User, Avatar: e.Avatar}})
	}
}
