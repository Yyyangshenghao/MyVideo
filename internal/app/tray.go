package app

// 菜单栏图标 (设置 › 播放): an icon in the menu bar (the notification area
// elsewhere) whose menu opens the browser, the followed rooms on air, and
// pauses or mutes every player; with it, closing the browser keeps the app
// and its players running, until 退出.

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"sort"
	"sync"

	"github.com/egoist/mygo"

	"myvideo/internal/site"
)

// trayIcon is a play mark in a rounded screen, black on clear at 32×32, a
// template that macOS tints to the menu bar.
var trayIcon = sync.OnceValue(func() []byte {
	const n = 32
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	ink := color.NRGBA{A: 255}
	inside := func(x, y float64) bool { // the rounded screen's outline, 2.5 px wide
		const x0, y0, x1, y1, r, w = 2.5, 5.5, 29.5, 26.5, 5.0, 2.5
		d := func(x0, y0, x1, y1, r float64) float64 { // signed distance to a rounded rect
			cx, cy := max(x0+r-x, 0, x-(x1-r)), max(y0+r-y, 0, y-(y1-r))
			if cx > 0 && cy > 0 {
				return sqrt(cx*cx+cy*cy) - r
			}
			return max(x0-x, x-x1, y0-y, y-y1)
		}
		dd := d(x0, y0, x1, y1, r)
		return dd <= 0 && dd > -w
	}
	triangle := func(x, y float64) bool { // pointing right, centred
		const ax, ay, bx, by, cx, cy = 13.0, 11.0, 13.0, 21.0, 21.5, 16.0
		s := func(px, py, qx, qy, rx, ry float64) float64 { return (px-rx)*(qy-ry) - (qx-rx)*(py-ry) }
		d1, d2, d3 := s(x, y, ax, ay, bx, by), s(x, y, bx, by, cx, cy), s(x, y, cx, cy, ax, ay)
		return !((d1 < 0 || d2 < 0 || d3 < 0) && (d1 > 0 || d2 > 0 || d3 > 0))
	}
	for y := range n {
		for x := range n {
			hits := 0 // 4×4 samples a pixel, for smooth edges
			for sy := range 4 {
				for sx := range 4 {
					px, py := float64(x)+(float64(sx)+0.5)/4, float64(y)+(float64(sy)+0.5)/4
					if inside(px, py) || triangle(px, py) {
						hits++
					}
				}
			}
			if hits > 0 {
				c := ink
				c.A = uint8(255 * hits / 16)
				img.SetNRGBA(x, y, c)
			}
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
})

func sqrt(x float64) float64 {
	z := x / 2
	for range 20 {
		if z == 0 {
			return 0
		}
		z -= (z*z - x) / (2 * z)
	}
	return z
}

// syncTray shows the icon while 菜单栏图标 is on, and takes it away when off.
func (a *App) syncTray() {
	if !a.trayOn {
		if a.tray != nil {
			a.tray.Destroy()
			a.tray = nil
		}
		return
	}
	if a.tray != nil {
		return
	}
	t, err := mygo.NewTray(mygo.TrayOptions{ID: "myvideo", Icon: trayIcon(), IconIsTemplate: true, ToolTip: "MyVideo"})
	if err != nil {
		log.Printf("myvideo: tray: %v", err)
		a.trayOn = false // without the icon, a hidden browser could not come back
		return
	}
	a.tray = t
	pop := func() {
		t.SetMenu(a.trayMenu())
		defer t.SetMenu(nil)
		t.PopUpMenu()
	}
	t.OnClick(pop)
	t.OnRightClick(pop)
}

// trayMenu is the icon's menu as things are now.
func (a *App) trayMenu() *mygo.Menu {
	item := func(label string, fn func()) *mygo.MenuItem {
		return &mygo.MenuItem{Label: label, Click: func(*mygo.MenuItem, *mygo.Window) { fn() }}
	}
	items := []*mygo.MenuItem{item("打开 MyVideo", a.showMain)}
	type onAir struct {
		p    *platform
		room site.Room
	}
	var live []onAir
	for _, p := range a.shownPlatforms() {
		if st := a.follow.byPlatform[p.id]; st != nil && p.live != nil {
			for _, r := range st.live {
				live = append(live, onAir{p, r})
			}
		}
	}
	if len(live) > 0 {
		sort.SliceStable(live, func(i, j int) bool { return live[i].room.Online > live[j].room.Online })
		items = append(items, mygo.Separator(), &mygo.MenuItem{Label: fmt.Sprintf("关注的直播（%d）", len(live)), Disabled: true})
		for i, l := range live {
			if i == 10 {
				break
			}
			l := l
			it := item(l.room.User, func() { a.openRoom(l.p.live, l.room) })
			it.Subtitle, it.Badge = l.room.Title, l.p.name
			items = append(items, it)
		}
	}
	if ms := a.managedWindows(); len(ms) > 0 {
		play, mute := "全部暂停", "全部静音"
		if !windowsPlaying(ms) {
			play = "全部继续"
		}
		if windowsMuted(ms) {
			mute = "取消全部静音"
		}
		items = append(items, mygo.Separator(), &mygo.MenuItem{Label: fmt.Sprintf("播放窗口（%d）", len(ms)), Disabled: true},
			item(play, a.toggleAllPlaying), item(mute, a.toggleAllMuted))
	}
	items = append(items, mygo.Separator(), item("设置…", func() { a.showMain(); a.openSettings(settingsPlayback) }),
		item("退出 MyVideo", func() { mygo.App.Quit() }))
	return mygo.NewMenu(items)
}
