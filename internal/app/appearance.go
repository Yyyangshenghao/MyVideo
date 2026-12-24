package app

import (
	"fmt"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// 主题 in 设置 › 外观: 深色, 浅色, or as the system is. It is every
// window's; what is over a picture stays dark in each (mediaTheme).

// The themes of settings.json; anything else is 深色, as it was before
// there was a choice.
const (
	themeLight  = "light"
	themeSystem = "system"
)

// themeChoices are 主题's, in order.
var themeChoices = []struct{ key, name string }{
	{themeSystem, "跟随系统"}, {themeLight, "浅色"}, {"", "深色"},
}

// MyGo's theme, which waits for a running app: a test has its own.
var (
	systemIsDark   = func() bool { return mygo.Theme.IsDark() }
	setThemeSource = func(s mygo.ThemeSource) { mygo.Theme.SetSource(s) }
)

// themeKey is the choice made: "" too for a value that is none.
func (a *App) themeKey() string {
	if a.theme == themeLight || a.theme == themeSystem {
		return a.theme
	}
	return ""
}

// applyTheme puts the windows, those open and those to come, and the
// system's own menus and dialogs in the theme chosen.
func (a *App) applyTheme() {
	source := mygo.ThemeDark
	switch a.themeKey() {
	case themeLight:
		source = mygo.ThemeLight
	case themeSystem:
		source = mygo.ThemeSystem
	}
	setThemeSource(source)
	a.showTheme(source == mygo.ThemeLight || source == mygo.ThemeSystem && !systemIsDark())
}

// systemThemeChanged follows the system, if it is to.
func (a *App) systemThemeChanged() {
	if a.themeKey() == themeSystem {
		a.showTheme(!systemIsDark())
	}
}

// showTheme redraws every window in the light theme or the dark, if they
// are not in it.
func (a *App) showTheme(light bool) {
	if light == !appTheme.Dark {
		return
	}
	setLight(light)
	if a.win != nil && !a.win.IsDestroyed() {
		_ = a.win.SetBackgroundColor(themeBackground())
	}
	a.redrawAll()
}

// themeBackground is the canvas as a window's BackgroundColor, seen until
// its first frame.
func themeBackground() string {
	b := appTheme.Background
	return fmt.Sprintf("#%02X%02X%02X", b.R, b.G, b.B)
}

// themeRow is 主题 in 设置 › 外观.
func (a *App) themeRow(c *ui.Context) {
	settingRow(c, "setting-theme", "主题", "所有窗口一起换；视频画面和画面上的控件始终是深色", func() {
		ui.Row(c.Key("setting-theme-chips")).Gap(8).Shrink(0).Role(ui.RoleTabList).Children(func() {
			for _, ch := range themeChoices {
				if chip(c.Key("setting-theme-"+ch.name), ch.name, ch.key == a.themeKey()).Clicked() {
					a.theme = ch.key
					a.savePrefs()
					a.applyTheme()
				}
			}
		})
	})
}
