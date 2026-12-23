package app

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// 界面大小, after DESIGN.md: every length and text size in this package is as
// at 100%, and the user has every window's whole content zoomed
// (Context.SetZoom), text, icons, spacing and covers alike, drawn sharp at
// that size. A window's own size does not change it: a bigger one shows more.

// uiScales are 界面大小's choices, in percent.
var uiScales = []int{80, 90, 100, 110, 125, 150, 175, 200}

// zoomStep is what the zoom goes in steps of where a small window holds it
// back (windowSize.zoom).
const zoomStep = 0.01

// windowSize is a window's size in its own DIPs, not the zoomed content's.
type windowSize struct{ w, h float32 }

// The least size of each kind of window, which its layout is made for.
var (
	browserLeast = windowSize{720, 480}
	liveLeast    = windowSize{480, 300}
	videoLeast   = windowSize{640, 400}
	swipeLeast   = windowSize{400, 520}
)

// zoom is the zoom of the content of a window of size s, now zoomed by
// cur, at 界面大小 scale (1 for 100%): never so far that the content is left
// less than least, though always 1 in a window smaller than that (小窗).
// cur holds until the window is clearly at another step, so that rounding
// never has a frame go back and forth between two.
func (least windowSize) zoom(s windowSize, cur, scale float32) float32 {
	z := min(scale, max(1, min(s.w/least.w, s.h/least.h)))
	if d := z - cur; d < 0.6*zoomStep && d > -0.6*zoomStep {
		return cur
	}
	return float32(math.Round(float64(z)/zoomStep) * zoomStep)
}

// fitContent zooms the content of the window c builds, least at its least,
// to 界面大小, and takes the keys that change it. A window's view calls
// it first, before anything reads c.Size.
func (a *App) fitContent(c *ui.Context, least windowSize) {
	cur := c.Zoom()
	w, h := c.Size() // the content's, as zoomed now
	c.SetZoom(least.zoom(windowSize{w * cur, h * cur}, cur, float32(a.scale())/100))
	bigger := func() { a.stepScale(1) }
	c.OnWindowShortcut(ui.Cmd, ui.KeyEqual, bigger)
	c.OnWindowShortcut(ui.Cmd|ui.Shift, ui.KeyEqual, bigger) // typed as +
	c.OnWindowShortcut(ui.Cmd, ui.KeyMinus, func() { a.stepScale(-1) })
	c.OnWindowShortcut(ui.Cmd, ui.Key0, func() { a.setScale(100) })
	a.scaleToast(c)
}

// scale is 界面大小, in percent: 100 until chosen, or for a value
// settings.json has that is no choice.
func (a *App) scale() int {
	if slices.Contains(uiScales, a.uiScale) {
		return a.uiScale
	}
	return 100
}

func (a *App) setScale(percent int) {
	if percent != a.scale() {
		a.uiScale = percent
		a.savePrefs()
	}
	a.toastMsg, a.scaleAt = "", time.Now()
	a.redrawAll()
}

// scaleToast says 界面大小 a while after it was asked for, in the window in
// front, and what a small window shows instead. It is over a player's
// controls, not on them.
func (a *App) scaleToast(c *ui.Context) {
	left := scaleToastFor - c.Now().Sub(a.scaleAt)
	if left <= 0 || !c.WindowActive() {
		return
	}
	c.After(left)
	s := fmt.Sprintf("界面大小 %d%%", a.scale())
	if got := int(math.Round(float64(c.Zoom()) * 100)); got < a.scale() {
		s += fmt.Sprintf("（窗口较小，实际 %d%%）", got)
	}
	toastBox(c, "scale-toast", 100, s)
}

const scaleToastFor = 1500 * time.Millisecond

// stepScale goes to the next 界面大小 up (1) or down (-1), stopping at
// either end.
func (a *App) stepScale(by int) {
	i := slices.Index(uiScales, a.scale()) + by
	a.setScale(uiScales[max(0, min(i, len(uiScales)-1))])
}

// scaleRow is 界面大小 in 设置 › 外观: its choices under it rather than
// beside, more of them than a small window has room for there.
func (a *App) scaleRow(c *ui.Context) {
	keys := "⌘+ / ⌘- 调整，⌘0 恢复"
	if ui.Cmd != ui.Super {
		keys = "Ctrl+加号 / 减号调整，Ctrl+0 恢复"
	}
	settingRow(c, "setting-scale", "界面大小", "所有窗口的文字、图标和封面；窗口小时会少放大一些。"+keys, func() {})
	ui.Row(c.Key("setting-scale-chips")).Wrap().Gap(8).Padding(0, 8, 10).Role(ui.RoleTabList).Children(func() {
		for _, s := range uiScales {
			l := strconv.Itoa(s) + "%"
			if chip(c.Key("setting-scale-"+l), l, s == a.scale()).Clicked() {
				a.setScale(s)
			}
		}
	})
}

// appMenu is macOS's menu bar: MyGo's but for 显示, whose items to reload
// and zoom a web page do nothing to these windows and yet took ⌘R, ⌘+, ⌘-
// and ⌘0 before they reached them. Its zoom is 界面大小; ⌘R is the
// browser's (browserKeys).
func (a *App) appMenu() *mygo.Menu {
	item := func(label, key string, do func()) *mygo.MenuItem {
		return &mygo.MenuItem{Label: label, Accelerator: key, Click: func(*mygo.MenuItem, *mygo.Window) { do() }}
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Role: mygo.RoleFileMenu},
		{Role: mygo.RoleEditMenu},
		{Label: "显示", Submenu: []*mygo.MenuItem{
			item("放大界面", "CmdOrCtrl+Plus", func() { a.stepScale(1) }),
			item("缩小界面", "CmdOrCtrl+-", func() { a.stepScale(-1) }),
			item("默认大小", "CmdOrCtrl+0", func() { a.setScale(100) }),
			mygo.Separator(),
			{Role: mygo.RoleToggleDevTools},
			{Role: mygo.RoleToggleFullScreen},
		}},
		{Role: mygo.RoleWindowMenu},
	})
}

// centerLights keeps w's traffic lights, which the system draws at one
// size, in the middle of its title row, height high in the zoomed content.
func centerLights(c *ui.Context, w *mygo.Window, height int) {
	placeLights(w, lightsInset(height, c.Zoom()))
}

// lightsInset is how far the traffic lights are from the top of a title row
// height high zoomed by zoom: framed's, when it is not.
func lightsInset(height int, zoom float32) float64 {
	return math.Round((float64(height)*float64(zoom) - 16) / 2)
}
