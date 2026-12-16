package app

import (
	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// settingsSection is a part of 设置, chosen at its left.
type settingsSection struct {
	name, note string
	icon       *ui.SVG
	view       func(a *App, c *ui.Context)
}

const (
	settingsAccounts   = iota // 平台与账号
	settingsHotkeys           // 全局快捷键
	settingsPlayback          // 播放
	settingsDanmaku           // 弹幕
	settingsAppearance        // 外观
	settingsAbout             // 关于
)

var settingsSections = []settingsSection{
	settingsAccounts:   {name: "平台与账号", note: "关掉的平台不出现在切换菜单里，至少留一个", icon: iconSettings, view: (*App).manageSection},
	settingsHotkeys:    {name: "全局快捷键", note: "MyVideo 在后台时也有效。点按键录制新组合，Esc 取消", icon: iconKeyboard, view: (*App).hotkeySection},
	settingsPlayback:   {name: "播放", note: "播放窗口怎么开，直播和视频用什么清晰度", icon: iconWindows, view: (*App).playbackSection},
	settingsDanmaku:    {name: "弹幕", note: "直播和视频、所有平台通用，改了正在播的窗口也立刻生效", icon: iconDanmakuOn, view: (*App).danmakuSection},
	settingsAppearance: {name: "外观", note: "界面和文字的样子，改了所有窗口立刻生效", icon: iconFont, view: (*App).appearanceSection},
	settingsAbout:      {name: "关于", note: "版本、更新、诊断信息、缓存与设置备份", icon: iconInfo, view: (*App).aboutSection},
}

// danmakuSection is 弹幕 in 设置: how danmaku looks in every window.
func (a *App) danmakuSection(c *ui.Context) {
	d := &a.danmaku
	settingRow(c, "setting-dm-show", "默认显示弹幕", "新开的播放窗口是否显示弹幕，播放时仍可按 D 切换", func() {
		on := !d.Hide
		if ui.Switch(c.Key("setting-dm-show-switch"), &on).Label("默认显示弹幕").Changed() {
			d.Hide = !on
			a.savePrefs()
		}
	})
	for _, k := range danmakuKnobs {
		settingRow(c, "setting-dm-"+k.key, k.name, k.note, func() {
			if k.control(c, "setting-dm", d, 220) {
				a.savePrefsSoon()
			}
		})
	}
	settingRow(c, "setting-dm-kinds", "按类型屏蔽", "点亮的类型不显示；自己发的弹幕照常显示", func() {
		if kindChips(c, "setting-dm-kind", d) {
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
	a.blockWords(c)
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
			bg := t.SurfacePressed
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
	trayName := "菜单栏图标"
	if ui.Cmd != ui.Super {
		trayName = "托盘图标"
	}
	settingRow(c, "setting-tray", trayName, "图标菜单里能打开主窗口、看关注的直播、全部暂停；开着时关闭主窗口不退出，播放窗口照常播放", func() {
		on := a.trayOn
		if ui.Switch(c.Key("setting-tray-switch"), &on).Label(trayName).Changed() {
			a.trayOn = on
			a.syncTray()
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
	if a.hasFeedFilter() {
		settingRow(c, "setting-feed-filter", "推荐过滤", "抖音推荐刷视频时跳过点亮的内容，之后加载的生效；不过滤直播时，直播间显示成卡片，点进去在直播窗口里看", func() {
			if feedFilterChips(c, "setting-feed-filter", &a.feedFilter) {
				a.syncFeedFilter()
				a.savePrefs()
			}
		})
	}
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
	settingRow(c, "setting-saver", "后台直播省流", "同时开着两个以上直播间时，不在最前面的窗口 10 秒后降到最低清晰度，回到最前面时恢复", func() {
		on := a.saver
		if ui.Switch(c.Key("setting-saver-switch"), &on).Label("后台直播省流").Changed() {
			a.saver = on
			a.savePrefs()
			a.economize()
		}
	})
	for _, p := range a.platforms {
		if p.live == nil {
			continue
		}
		id := p.id
		settingRow(c, "setting-live-quality-"+id, p.name+" 直播默认清晰度", "打开直播间时用的清晰度，没有这一档就用低一档；播放时仍可切换", func() {
			chosen := 0
			for i, q := range liveQualities {
				if q == a.liveQualityFor(id) {
					chosen = i
				}
			}
			if chips(c, "setting-live-quality-chips-"+id, &chosen, -1, liveQualities...) {
				a.liveQuality[id] = liveQualities[chosen]
				a.savePrefs()
			}
		})
	}
	for _, p := range a.platforms {
		if p.vod == nil {
			continue // no videos: nothing to choose
		}
		id := p.id
		settingRow(c, "setting-quality-"+id, p.name+" 默认清晰度", "打开视频时用的清晰度，没有这一档就用低一档；智能交给平台选", func() {
			chosen := 0
			for i, q := range defaultQualities {
				if q == a.qualityFor(id) {
					chosen = i
				}
			}
			if chips(c, "setting-quality-chips-"+id, &chosen, -1, defaultQualities...) {
				if a.quality == nil {
					a.quality = map[string]string{}
				}
				a.quality[id] = defaultQualities[chosen]
				a.savePrefs()
			}
		})
	}
}

// feedFilterChips are 推荐过滤's kinds, lit when skipped; it reports a
// change.
func feedFilterChips(c *ui.Context, key string, f *vod.FeedFilter) bool {
	kinds := []struct {
		name string
		skip *bool
	}{{"广告", &f.Ads}, {"直播", &f.Live}, {"图文", &f.Albums}}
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

// openSettings shows 设置 at section, closing the menus over the window.
func (a *App) openSettings(section int) {
	a.showSection(section)
	a.overlay = overlaySettings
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
	a.closeOverlay(overlaySettings)
	a.recordNote = ""
}

// settingsSheet is 设置: its sections at the left, the one chosen at the
// right.
func (a *App) settingsSheet(c *ui.Context) {
	if !a.shows(overlaySettings) {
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
		// No padding at the right: the body's scroll bar runs in the
		// gutter by the card's edge rather than over its rows.
		ui.Column(c).Grow(1).Shrink(1).Padding(20, 0, 16, 20).Gap(4).Children(func() {
			// Right padding keeps a long note clear of the close button.
			ui.Column(c).Gap(2).MarginBottom(8).Shrink(0).PaddingRight(44).Children(func() {
				ui.Text(c, s.name).FontSize(17).FontWeight(700)
				ui.Text(c, s.note).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
			})
			ui.Scroll(c.Key("settings-body-"+s.name)).Grow(1).Shrink(1).Padding(0, 20, 0, 0).Children(func() {
				ui.Column(c).Gap(4).Children(func() { s.view(a, c) })
			})
		})
		if settingsClose(c).Clicked() {
			a.closeSettings()
		}
	})
}
