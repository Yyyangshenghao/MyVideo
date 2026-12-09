package app

import "github.com/egoist/mygo/ui"

// settingsSection is a part of 设置, chosen at its left.
type settingsSection struct {
	name, note string
	icon       *ui.SVG
	view       func(a *App, c *ui.Context)
}

const (
	settingsAccounts = iota // 平台与账号
	settingsHotkeys         // 全局快捷键
	settingsPlayback        // 播放
)

var settingsSections = []settingsSection{
	settingsAccounts: {name: "平台与账号", note: "关掉的平台不出现在切换菜单里，至少留一个", icon: iconSettings, view: (*App).manageSection},
	settingsHotkeys:  {name: "全局快捷键", note: "MyVideo 在后台时也有效。点按键录制新组合，Esc 取消", icon: iconKeyboard, view: (*App).hotkeySection},
	settingsPlayback: {name: "播放", note: "播放窗口怎么开", icon: iconWindows, view: (*App).playbackSection},
}

// playbackSection is 播放 in 设置: whether a click opens a player window
// of its own or takes the place of the one last in front.
func (a *App) playbackSection(c *ui.Context) {
	newKeys := "⌘ 点击"
	if ui.Cmd != ui.Super {
		newKeys = "Ctrl 点击"
	}
	note := "关闭时点击在当前播放窗口里换着看，" + newKeys + "或鼠标中键新开窗口"
	if a.multiWindow {
		note = "每次点击都新开一个播放窗口"
	}
	settingRow(c, "setting-multi", "点击就新开窗口", note, func() {
		on := a.multiWindow
		if ui.Switch(c.Key("setting-multi-switch"), &on).Label("点击就新开窗口").Changed() {
			a.multiWindow = on
			a.savePrefs()
		}
	})
}

// settingRow is a row of 设置: name and note at the left, its control at
// the right.
func settingRow(c *ui.Context, key, name, note string, control func()) {
	t := c.Theme()
	row := ui.Row(c.Key(key)).Padding(10, 8).Gap(12).Radius(10).AlignItems(ui.Center)
	if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		ui.Column(c).Grow(1).Shrink(1).Gap(3).Children(func() {
			ui.Text(c, name).FontSize(14).FontWeight(700).SingleLine()
			ui.Text(c, note).FontSize(12).TextColor(t.TextMuted)
		})
		control()
	})
}

// settingsName is the keys opening 设置, as the menus show them.
func settingsName() string {
	if ui.Cmd == ui.Super {
		return "⌘,"
	}
	return "Ctrl+,"
}

// openSettings shows 设置 at section, closing the menus over the window.
func (a *App) openSettings(section int) {
	a.menuOpen, a.mineOpen, a.windowsOpen, a.followsOpen, a.historyOpen = false, false, false, false, false
	a.showSection(section)
	a.settingsOpen = true
}

func (a *App) showSection(section int) {
	if section != settingsHotkeys {
		a.stopRecording()
		a.recordNote = ""
	}
	a.settingsTab = section
}

func (a *App) closeSettings() {
	a.stopRecording()
	a.settingsOpen, a.recordNote = false, ""
}

// settingsSheet is 设置: its sections at the left, the one chosen at the
// right.
func (a *App) settingsSheet(c *ui.Context) {
	if !a.settingsOpen {
		return
	}
	t := c.Theme()
	w, h := c.Size()
	cw, ch := min(720, w-48), min(480, h-48)
	ui.Box(c.Key("settings-scrim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(colScrim).ZIndex(40).
		HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown {
				a.closeSettings()
				return true
			}
			return false
		})
	ui.Row(c.Key("settings-card")).Absolute().Left((w-cw)/2).Top((h-ch)/2).Size(cw, ch).AlignItems(ui.Stretch).Radius(14).Clip().
		Background(t.Surface).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.5)).ZIndex(41).Children(func() {
		ui.Column(c).Width(184).Shrink(0).Padding(20, 10, 16).Gap(2).Background(t.Background).Children(func() {
			ui.Text(c, "设置").FontSize(17).FontWeight(700).Padding(0, 10).MarginBottom(12)
			for i, s := range settingsSections {
				chosen := i == a.settingsTab
				b := ui.ButtonBase(c.Key("settings-tab-"+s.name)).Row().Height(36).Padding(0, 10).Gap(10).Radius(10).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(s.name).AccessSelected(chosen).Transition(hoverFade)
				bg, fg := t.SurfaceHover.Alpha(0), t.TextMuted
				switch {
				case chosen:
					bg, fg = t.SurfacePressed, t.Text
				case b.Hovered():
					bg, fg = t.SurfaceHover, t.Text
				}
				b.Background(bg).TextColor(fg).Children(func() {
					ui.Icon(c, s.icon).Size(18, 18)
					weight := 400
					if chosen {
						weight = 700
					}
					ui.Text(c, s.name).FontSize(14).FontWeight(weight).Grow(1).SingleLine()
				})
				if b.Clicked() {
					a.showSection(i)
				}
			}
		})
		s := settingsSections[a.settingsTab]
		ui.Column(c).Grow(1).Shrink(1).Padding(20, 20, 16).Gap(4).Children(func() {
			ui.Row(c).Gap(12).AlignItems(ui.Center).MarginBottom(8).Shrink(0).Children(func() {
				ui.Column(c).Grow(1).Shrink(1).Gap(2).Children(func() {
					ui.Text(c, s.name).FontSize(17).FontWeight(700)
					ui.Text(c, s.note).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
				})
				if frameButton(c.Key("settings-close"), iconClose, "关闭", false).Clicked() {
					a.closeSettings()
				}
			})
			ui.Scroll(c.Key("settings-body-" + s.name)).Grow(1).Shrink(1).Children(func() {
				ui.Column(c).Gap(4).Children(func() { s.view(a, c) })
			})
		})
	})
}
