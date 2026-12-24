package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/media"
	"myvideo/internal/vod"
)

// settingsSection is a part of 设置 shared by every platform, chosen
// under 通用 at its left; each platform has a page of its own under 平台.
type settingsSection struct {
	name, note string
	icon       *ui.SVG
	view       func(a *App, c *ui.Context)
}

const (
	settingsPlayback   = iota // 播放
	settingsDanmaku           // 弹幕
	settingsAppearance        // 外观
	settingsHotkeys           // 全局快捷键
	settingsAbout             // 关于
)

var settingsSections = []settingsSection{
	settingsPlayback:   {name: "播放", note: "播放窗口怎么开、播完之后做什么；各平台的清晰度在左侧平台里", icon: iconWindows, view: (*App).playbackSection},
	settingsDanmaku:    {name: "弹幕", note: "直播和视频、所有平台通用，改了正在播的窗口也立刻生效", icon: iconDanmakuOn, view: (*App).danmakuSection},
	settingsAppearance: {name: "外观", note: "界面和文字的样子，改了所有窗口立刻生效", icon: iconFont, view: (*App).appearanceSection},
	settingsHotkeys:    {name: "全局快捷键", note: "MyVideo 在后台时也有效。点按键录制新组合，Esc 取消", icon: iconKeyboard, view: (*App).hotkeySection},
	settingsAbout:      {name: "关于", note: "版本、更新、诊断信息、缓存与设置备份", icon: iconInfo, view: (*App).aboutSection},
}

// danmakuSection is 弹幕 in 设置: how danmaku looks in every window.
func (a *App) danmakuSection(c *ui.Context) {
	d := &a.danmaku
	settingGroup(c, "setting-dm-show-group", "显示", func() {
		settingRow(c, "setting-dm-show", "默认显示弹幕", "新开的播放窗口是否显示弹幕，播放时仍可按 D 切换", func() {
			on := !d.Hide
			if ui.Switch(c.Key("setting-dm-show-switch"), &on).Label("默认显示弹幕").Changed() {
				d.Hide = !on
				a.savePrefs()
			}
		})
		settingRow(c, "setting-dm-select", "弹幕可选中", "鼠标移到弹幕上会停住，可复制或屏蔽；关闭后点弹幕等于点画面", func() {
			on := !d.NoSelect
			if ui.Switch(c.Key("setting-dm-select-switch"), &on).Label("弹幕可选中").Changed() {
				d.NoSelect = !on
				a.savePrefs()
			}
		})
		settingRow(c, "setting-dm-merge", "合并重复弹幕", "5 秒内内容相同的弹幕只显示一条", func() {
			on := d.Merge
			if ui.Switch(c.Key("setting-dm-merge-switch"), &on).Label("合并重复弹幕").Changed() {
				d.Merge = on
				a.savePrefs()
			}
		})
	})
	settingGroup(c, "setting-dm-look-group", "样式", func() {
		for _, k := range danmakuKnobs {
			settingRow(c, "setting-dm-"+k.key, k.name, k.note, func() {
				if k.control(c, "setting-dm", d, 220) {
					a.savePrefsSoon()
				}
			})
		}
		settingRow(c, "setting-dm-font", "弹幕字体", "默认和界面用同一种字体", func() {
			if fontPicker(c, &a.dmFontPick, "setting-dm-font-picker", "弹幕字体", fontFollowApp, &d.Font, 220) {
				a.savePrefs()
				a.redrawAll()
			}
		})
		settingRow(c, "setting-dm-"+edgeKnob.key, edgeKnob.name, edgeKnob.note, func() {
			if edgeKnob.control(c, "setting-dm", d, 220) {
				a.savePrefs()
			}
		})
	})
	settingGroup(c, "setting-dm-block-group", "屏蔽", func() {
		settingRow(c, "setting-dm-kinds", "按类型屏蔽", "点亮的类型不显示；自己发的弹幕照常显示", func() {
			if kindChips(c, "setting-dm-kind", d) {
				a.savePrefs()
			}
		})
		a.blockWords(c)
	})
}

// blockWords is 屏蔽词 in 设置 › 弹幕: a field adding a word, and the
// words, each with its × to take it away.
func (a *App) blockWords(c *ui.Context) {
	t := c.Theme()
	d := &a.danmaku
	settingRow(c, "setting-dm-block", "屏蔽词", "含这些词的弹幕不显示，直播里也按发送者名字屏蔽；/正则/ 也可以", func() {
		in := ui.TextInput(c.Key("setting-dm-block-input"), &a.blockDraft).Placeholder("输入后回车添加").Width(180).
			Radius(pillRadius).PaddingX(12)
		if in.Submitted() {
			if d.addBlock(a.blockDraft) {
				a.savePrefs()
			}
			a.blockDraft = ""
		}
	})
	if len(d.Block) == 0 {
		return
	}
	ui.Row(c.Key("setting-dm-block-list")).Wrap().Gap(6).Padding(0, 8, 8).Children(func() {
		for _, w := range d.Block {
			b := ui.ButtonBase(c.Key("block:" + w)).Row().Height(26).PaddingX(10).Gap(6).Radius(13).AlignItems(ui.Center).
				Cursor(ui.CursorPointer).Label("移除屏蔽词 " + w).Tooltip("移除").Transition(hoverFade)
			bg := t.Surface
			if b.Hovered() {
				bg = t.SurfaceHover
			}
			b.Background(bg).Children(func() {
				ui.Text(c, w).FontSize(12).SingleLine()
				ui.Icon(c, iconClose).Size(12, 12).TextColor(t.TextMuted)
			})
			if b.Clicked() {
				d.removeBlock(w)
				a.savePrefs()
			}
		}
	})
}

// playbackSection is 播放 in 设置: whether a click opens a player window
// of its own or takes the place of the one last in front, and what every
// platform's players share. What differs by platform is in its own page.
func (a *App) playbackSection(c *ui.Context) {
	newKeys := "⌘ 点击"
	if ui.Cmd != ui.Super {
		newKeys = "Ctrl 点击"
	}
	note := "关闭时点击在当前播放窗口里换着看，" + newKeys + "或鼠标中键新开窗口"
	if a.multiWindow {
		note = "每次点击都新开一个播放窗口"
	}
	trayName := "菜单栏图标"
	if ui.Cmd != ui.Super {
		trayName = "托盘图标"
	}
	settingGroup(c, "setting-window-group", "窗口", func() {
		settingRow(c, "setting-multi", "点击就新开窗口", note, func() {
			on := a.multiWindow
			if ui.Switch(c.Key("setting-multi-switch"), &on).Label("点击就新开窗口").Changed() {
				a.multiWindow = on
				a.savePrefs()
			}
		})
		settingRow(c, "setting-return", "关闭播放窗口后打开主窗口", "最后一个播放窗口关闭时，把主窗口带回前面", func() {
			on := a.returnMain
			if ui.Switch(c.Key("setting-return-switch"), &on).Label("关闭播放窗口后打开主窗口").Changed() {
				a.returnMain = on
				a.savePrefs()
			}
		})
		settingRow(c, "setting-autopause", "后台自动暂停", "最小化或被完全挡住的播放窗口自动暂停，露出来时接着播；最前面的窗口和平铺在旁边的照常播放。直播间在后台 10 秒后暂停并停止加载，回来时从最新画面播放", func() {
			on := a.autoPause
			if ui.Switch(c.Key("setting-autopause-switch"), &on).Label("后台自动暂停").Changed() {
				a.setAutoPause(on)
			}
		})
		settingRow(c, "setting-tray", trayName, "图标菜单里能打开主窗口、看关注的直播、全部暂停；开着时关闭主窗口不退出，播放窗口照常播放", func() {
			on := a.trayOn
			if ui.Switch(c.Key("setting-tray-switch"), &on).Label(trayName).Changed() {
				a.trayOn = on
				a.syncTray()
				a.savePrefs()
			}
		})
	})
	settingGroup(c, "setting-video-group", "视频", func() {
		settingRow(c, "setting-autoplay", "视频播完后", "最后一P播完时：连播合集的下一个；或没有合集时再播相关推荐的第一个。5 秒倒计时内可取消", func() {
			chosen := 0
			for i, m := range autoplayChoices {
				if m == a.autoplayMode() {
					chosen = i
				}
			}
			if chips(c, "setting-autoplay-chips", &chosen, -1, autoplayChoices...) {
				a.autoplay = autoplayChoices[chosen]
				a.savePrefs()
			}
		})
	})
	settingGroup(c, "setting-live-group", "直播", func() {
		settingRow(c, "setting-saver", "后台直播省流", "同时开着两个以上直播间时，不在最前面的窗口 10 秒后降到最低清晰度，回到最前面时恢复", func() {
			on := a.saver
			if ui.Switch(c.Key("setting-saver-switch"), &on).Label("后台直播省流").Changed() {
				a.saver = on
				a.savePrefs()
				a.economize()
			}
		})
		note := fmt.Sprintf("开启后边看边把直播录到磁盘缓存，按 ← 倒退、→ 前进，暂停后从暂停处接着看；每个直播间最多回看 %d 分钟，关闭窗口即删除", int(media.ShiftMaxAge/time.Minute))
		settingRow(c, "setting-timeshift", "直播回看", note, func() {
			on := a.timeshift
			if ui.Switch(c.Key("setting-timeshift-switch"), &on).Label("直播回看").Changed() {
				a.timeshift = on
				a.savePrefs()
				a.syncTimeshift()
			}
		})
	})
}

// feedFilterChips are 推荐过滤's kinds, lit when skipped; it reports a
// change. Ads have none: they are always skipped, and Douyin's web feed
// hardly brings any.
func feedFilterChips(c *ui.Context, key string, f *vod.FeedFilter) bool {
	kinds := []struct {
		name string
		skip *bool
	}{{"直播", &f.Live}, {"图文", &f.Albums}}
	changed := false
	ui.Row(c.Key(key)).Gap(6).AlignItems(ui.Center).Children(func() {
		for _, k := range kinds {
			if chip(c.Key(key+"-"+k.name), k.name, *k.skip).Tooltip("过滤" + k.name).Clicked() {
				*k.skip, changed = !*k.skip, true
			}
		}
	})
	return changed
}

// settingHover is the ground of a row of 设置 under the pointer: fainter
// than a control's own, which has to show on it.
func settingHover(c *ui.Context) ui.Color { return veil(c, 0.04) }

// settingRow is a row of 设置: name and note at the left, its control at
// the right.
func settingRow(c *ui.Context, key, name, note string, control func()) {
	t := c.Theme()
	row := ui.Row(c.Key(key)).Padding(10, 8).Gap(16).Radius(10).AlignItems(ui.Center)
	if row.Hovered() {
		row.Background(settingHover(c))
	}
	row.Children(func() {
		ui.Column(c).Grow(1).Shrink(1).Gap(3).Children(func() {
			ui.Text(c, name).FontSize(14).FontWeight(700).SingleLine()
			ui.Text(c, note).FontSize(12).TextColor(t.TextMuted)
		})
		control()
	})
}

// settingGroup is a few rows of 设置 under a small heading, set off from
// the groups around it.
func settingGroup(c *ui.Context, key, title string, rows func()) {
	t := c.Theme()
	ui.Column(c.Key(key)).Gap(2).PaddingTop(12).Shrink(0).Children(func() {
		ui.Text(c, title).FontSize(12).FontWeight(700).TextColor(t.TextMuted).Padding(0, 8, 4).SingleLine()
		rows()
	})
}

// settingsClose is the close button in the card's top right corner, out
// of the header: small and faint until hovered.
func settingsClose(c *ui.Context) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key("settings-close")).Absolute().Top(12).Right(12).Size(28, 28).Radius(14).Center().
		Cursor(ui.CursorPointer).Label("关闭").Tooltip("关闭（Esc）").Transition(hoverFade)
	bg, fg := t.SurfaceHover.Alpha(0), t.TextMuted
	switch {
	case b.Pressed():
		bg, fg = t.SurfacePressed, t.Text
	case b.Hovered():
		bg, fg = t.SurfaceHover, t.Text
	}
	return b.Background(bg).TextColor(fg).Children(func() {
		ui.Icon(c, iconClose).Size(16, 16)
	})
}

// settingsName is the keys opening 设置, as the menus show them.
func settingsName() string {
	if ui.Cmd == ui.Super {
		return "⌘,"
	}
	return "Ctrl+,"
}

// openSettings shows 设置 at a section of 通用, closing the menus over
// the window.
func (a *App) openSettings(section int) {
	a.showSection(section)
	a.overlay = overlaySettings
}

// openPlatformSettings shows 设置 at p's own page.
func (a *App) openPlatformSettings(p *platform) {
	a.showPlatform(p)
	a.overlay = overlaySettings
}

// reopenSettings shows 设置 where it was left.
func (a *App) reopenSettings() {
	a.overlay = overlaySettings
}

func (a *App) showSection(section int) {
	if section != settingsHotkeys || a.settingsPlat != "" {
		a.stopRecording()
		a.recordNote = ""
	}
	a.settingsTab, a.settingsPlat = section, ""
}

func (a *App) showPlatform(p *platform) {
	a.stopRecording()
	a.recordNote = ""
	a.settingsPlat = p.id
}

// settingsPlatform is the platform whose page 设置 shows, or nil when it
// shows a section of 通用.
func (a *App) settingsPlatform() *platform {
	if a.settingsPlat == "" {
		return nil
	}
	for _, p := range a.platforms {
		if p.id == a.settingsPlat {
			return p
		}
	}
	return nil
}

func (a *App) closeSettings() {
	a.stopRecording()
	a.closeOverlay(overlaySettings)
	a.recordNote = ""
}

// settingsSize is the card of 设置 in a window w by h: most of the window,
// no smaller than it used to be nor so big its rows run too long, and
// always clear of the window's edges.
func settingsSize(w, h float32) (cw, ch float32) {
	cw = min(max(w*0.86, 720), 1080, w-48)
	ch = min(max(h*0.86, 480), 780, h-48)
	return cw, ch
}

// settingsSheet is 设置: 通用's sections and each platform at the left,
// the one chosen at the right.
func (a *App) settingsSheet(c *ui.Context) {
	if !a.shows(overlaySettings) {
		return
	}
	t := c.Theme()
	w, h := c.Size()
	cw, ch := settingsSize(w, h)
	ui.Box(c.Key("settings-scrim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(inksOf(c).scrim).ZIndex(40).
		HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown {
				a.closeSettings()
				return true
			}
			return false
		})
	plat := a.settingsPlatform()
	ui.Row(c.Key("settings-card")).Absolute().Left((w-cw)/2).Top((h-ch)/2).Size(cw, ch).AlignItems(ui.Stretch).Radius(14).Clip().
		Background(inksOf(c).pop).Shadow(0, 8, 24, 0, inksOf(c).shadow).ZIndex(41).Children(func() {
		a.settingsNav(c, plat)
		// No padding at the right: the body's scroll bar runs in the
		// gutter by the card's edge rather than over its rows.
		ui.Themed(c, raisedTheme(t)).Background(ui.Transparent).Grow(1).Shrink(1).Padding(24, 0, 16, 28).Gap(4).Children(func() {
			key, body := "", func() {}
			if plat != nil {
				key, body = "platform-"+plat.id, func() { a.platformPage(c, plat) }
				// Right padding keeps the switches clear of the close button.
				ui.Box(c).Shrink(0).PaddingRight(44).MaxWidth(settingsBodyW + 44).Children(func() { a.platformHead(c, plat) })
			} else {
				s := settingsSections[a.settingsTab]
				key, body = s.name, func() { s.view(a, c) }
				ui.Column(c).Gap(4).MarginBottom(4).Shrink(0).Padding(0, 44, 0, 8).Children(func() {
					ui.Text(c, s.name).FontSize(22).FontWeight(700)
					ui.Text(c, s.note).FontSize(12).TextColor(t.TextMuted)
				})
			}
			ui.Scroll(c.Key("settings-body-"+key)).Grow(1).Shrink(1).Padding(0, 28, 8, 0).Children(func() {
				ui.Column(c).Gap(4).MaxWidth(settingsBodyW).Children(body)
			})
		})
		if settingsClose(c).Clicked() {
			a.closeSettings()
		}
	})
}

// settingsBodyW is as wide as the rows of 设置 grow: past it a name and
// its control are too far apart to read as one.
const settingsBodyW = 760

// settingsNav is the left of 设置: 通用's sections, then each platform.
func (a *App) settingsNav(c *ui.Context, plat *platform) {
	ui.Column(c).Width(220).Shrink(0).Padding(24, 12, 16).Gap(2).Background(inksOf(c).well).Children(func() {
		ui.Text(c, "设置").FontSize(17).FontWeight(700).Padding(0, 10).MarginBottom(10).Shrink(0)
		ui.Scroll(c.Key("settings-nav")).Grow(1).Shrink(1).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				navHeading(c, "通用")
				for i, s := range settingsSections {
					chosen := plat == nil && i == a.settingsTab
					if settingsNavItem(c, "settings-tab-"+s.name, s.name, "", chosen, func() {
						ui.Icon(c, s.icon).Size(18, 18)
					}, nil).Clicked() {
						a.showSection(i)
					}
				}
				navHeading(c, "平台")
				for _, p := range a.platforms {
					var acct vod.Account
					signed := false
					if auth := p.auth(); auth != nil {
						acct, signed = auth.Account()
					}
					trail := ""
					switch {
					case p.off:
						trail = "已关闭"
					case p.auth() != nil && !signed:
						trail = "未登录"
					}
					var avatar func()
					if signed && acct.Avatar != "" {
						avatar = func() { avatarImage(c, acct.Avatar, 18) }
					}
					if settingsNavItem(c, "settings-platform-"+p.id, p.name, trail, plat == p, func() {
						platformLogo(c, p, 20)
					}, avatar).Clicked() {
						a.showPlatform(p)
					}
				}
			})
		})
	})
}

// navHeading names a group of 设置's left: 通用, 平台.
func navHeading(c *ui.Context, name string) {
	ui.Text(c, name).FontSize(12).FontWeight(700).TextColor(c.Theme().TextMuted).Padding(14, 10, 6).SingleLine()
}

// settingsNavItem is a row of 设置's left: its icon, name and, faint at
// its right, trail or what end draws.
func settingsNavItem(c *ui.Context, key, name, trail string, chosen bool, icon, end func()) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key(key)).Row().Height(36).Padding(0, 10).Gap(10).Radius(10).Shrink(0).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(name).AccessSelected(chosen).Transition(hoverFade)
	bg, fg := t.SurfaceHover.Alpha(0), t.TextMuted
	switch {
	case chosen:
		bg, fg = t.SurfacePressed, t.Text
	case b.Hovered():
		bg, fg = t.SurfaceHover, t.Text
	}
	return b.Background(bg).TextColor(fg).Children(func() {
		ui.Box(c).Size(20, 20).Center().Shrink(0).Children(icon)
		weight := 400
		if chosen {
			weight = 700
		}
		ui.Text(c, name).FontSize(14).FontWeight(weight).Grow(1).Shrink(1).SingleLine().Ellipsis("…")
		if trail != "" {
			ui.Text(c, trail).FontSize(11).TextColor(t.TextMuted).SingleLine()
		}
		if end != nil {
			end()
		}
	})
}
