package app

import (
	"slices"
	"strconv"

	"github.com/egoist/mygo/ui"

	netimage "myvideo/internal/pics"
	"myvideo/internal/site"
	"myvideo/internal/vod"
)

var iconUndo = chromeIcon(`<path d="M8.5 5L4.5 9l4 4"/><path d="M4.5 9H14a5 5 0 0 1 0 10H9"/>`)

var iconHistory = svgIcon(`<circle cx="12" cy="12" r="8.5"/><path d="M12 7.5V12l3 2"/>`)

// historyButton is the way to 观看记录 at the top right.
func (a *App) historyButton(c *ui.Context) {
	if iconPill(c.Key("history"), iconHistory, "观看记录", false).Clicked() {
		a.toggleOverlay(overlayHistory)
	}
}

// historyPanel is 观看记录: the rooms and videos watched on every
// platform, latest first, to open again where they were left; right is
// the panel's distance from the window's right edge.
func (a *App) historyPanel(c *ui.Context, right float32) {
	if !a.shows(overlayHistory) {
		return
	}
	t := c.Theme()
	all := a.watchLog.entries()
	var ps []*platform // the platforms watched on, in the switcher's order
	for _, p := range a.platforms {
		for _, e := range all {
			if e.Platform == p.id {
				ps = append(ps, p)
				break
			}
		}
	}
	if !slices.ContainsFunc(ps, func(p *platform) bool { return p.id == a.historyPlatform }) {
		a.historyPlatform = "" // none of it left
	}
	es := filterWatched(all, a.historyKind, a.historyPlatform)
	filtered := len(es) < len(all)
	c.OnWindowShortcut(0, ui.KeyEscape, func() { a.closeOverlay(overlayHistory) })
	ui.Box(c.Key("history-backdrop")).Absolute().Top(0).Left(0).Right(0).Bottom(0).ZIndex(44).
		HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown {
				a.closeOverlay(overlayHistory)
				return true
			}
			return false
		})
	_, h := c.Size()
	ui.Column(c.Key("history-panel")).Absolute().Top(48).Right(right).Width(420).Padding(6).Gap(2).Radius(14).
		Background(inksOf(c).pop).Border(1, t.Border).Shadow(0, 8, 24, 0, inksOf(c).shadow).ZIndex(45).
		TransformOrigin(0.9, 0).Transition(menuMotion).Children(func() {
		ui.Row(c).Padding(6, 6, 2, 10).Gap(2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "观看记录").FontSize(15).FontWeight(700)
			ui.Text(c, strconv.Itoa(len(es))).FontSize(13).TextColor(inksOf(c).faint).FontFeatures("tnum").MarginLeft(6)
			ui.Spacer(c)
			label := "清空观看记录"
			if filtered {
				label = "清空筛出的记录"
			}
			if a.historyCleared != nil && panelButton(c.Key("history-undo"), iconUndo, "撤销清空", false).Clicked() {
				a.watchLog.restore(a.historyCleared)
				a.historyCleared = nil
			}
			if len(es) > 0 && panelButton(c.Key("history-clear"), iconTrash, label, false).Clicked() {
				a.historyCleared = es
				if filtered {
					for _, e := range es {
						a.watchLog.remove(e.key())
					}
				} else {
					a.watchLog.clear()
				}
			}
		})
		if len(all) == 0 {
			empty := "看过的直播间和视频会出现在这里"
			if a.historyCleared != nil {
				empty = "已清空，关闭这里之前可以点右上角撤销"
			}
			ui.Text(c, empty).FontSize(13).TextColor(t.TextMuted).Padding(10, 10, 14)
			return
		}
		ui.Row(c).Padding(0, 6, 4, 4).Gap(4).AlignItems(ui.Center).Children(func() {
			sortSwitch(c, "history-kind", &a.historyKind, watchKinds...)
			ui.Spacer(c)
			if len(ps) > 1 {
				platformPicker(c, "hp", &a.historyPlatform, ps)
			}
		})
		ui.Box(c).Height(1).Margin(0, 6, 4).Background(t.Border)
		if len(es) == 0 {
			ui.Text(c, "没有符合的记录").FontSize(13).TextColor(t.TextMuted).Padding(10, 10, 14)
			return
		}
		ui.Scroll(c.Key("history-list")).MaxHeight(max(160, h-140)).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				for _, e := range es {
					a.historyRow(c, e)
				}
			})
		})
	})
}

// watchKinds are what 观看记录 shows: everything, rooms, or videos.
var watchKinds = []string{"全部", "直播", "视频"}

const (
	watchAll = iota
	watchLive
	watchVideos
)

// filterWatched is the entries of kind (watchAll…) on platform ("" all).
func filterWatched(es []watchEntry, kind int, platform string) []watchEntry {
	var out []watchEntry
	for _, e := range es {
		if (kind == watchLive && !e.Live) || (kind == watchVideos && e.Live) {
			continue
		}
		if platform != "" && e.Platform != platform {
			continue
		}
		out = append(out, e)
	}
	return out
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
		progress := float32(-1)
		if e.Dur > 0 {
			progress = float32(min(1, max(0, float64(e.Pos)/float64(e.Dur))))
		}
		mediaThumb(c, e.Cover, e.Live, progress)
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
	link := shareURL(e.Platform, e.ID)
	if e.Live {
		link = roomURL(e.Platform, e.ID)
	}
	a.playCard(b, link, func() { a.openWatched(e) }, func(m *ui.Menu) {
		if m.Item("从观看记录中删除").Chosen() {
			a.watchLog.remove(e.key())
		}
	})
}

// mediaThumb is a 96×54 cover in a row of a panel: a live room's marked
// 直播, a video's with how far it was watched (progress from 0 to 1; < 0
// none).
func mediaThumb(c *ui.Context, cover string, live bool, progress float32) {
	t := c.Theme()
	ui.Box(c).Size(96, 54).Shrink(0).Radius(6).Background(t.SurfacePressed).Clip().Children(func() {
		if cover != "" {
			netPic(c, cover, netimage.Options{MaxSide: 240, Fit: ui.Cover}).Fill().IgnoreInput(true)
		}
		switch {
		case live:
			ui.Row(c).Absolute().Left(4).Bottom(4).Height(16).Padding(0, 5).Gap(4).Radius(8).
				Background(colScrim).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(5, 5).Radius(3).Background(colLive)
				ui.Text(c, "直播").FontSize(10).FontWeight(700).TextColor(colOnMedia)
			})
		case progress >= 0:
			ui.Box(c).Absolute().Left(0).Right(0).Bottom(0).Height(3).Background(ui.RGBA(255, 255, 255, 0.25)).Children(func() {
				ui.Box(c).Absolute().Left(0).Top(0).Bottom(0).WidthPercent(progress * 100).Background(t.Accent)
			})
		}
	})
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
	a.closeOverlay(overlayHistory)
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
