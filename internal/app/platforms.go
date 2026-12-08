package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"myvideo/internal/site"
	"myvideo/internal/vod"
)

// platform is one of the platforms the window switches between, with its
// live rooms, its videos, or both; the window shows one at a time.
type platform struct {
	id, name string
	live     site.Site // nil for a platform without live rooms
	vod      *vodState // nil for one without videos
	off      bool      // left out of the switcher, in 平台与账号

	// start sets going what the platform runs in the background, as
	// Douyin's hidden page: once, and only while it is wanted.
	start   func()
	started bool

	// page is what the platform shows: its feeds of videos first, then
	// its live rooms and their areas; pageCount is the search's results.
	page       int
	liveSearch bool // the results are rooms, not videos
	before     int  // the page the search took the place of
}

// showSearch shows what the search found in place of the page showing.
func (p *platform) showSearch(live bool) {
	if p.page < p.pageCount() {
		p.before = p.page
	}
	p.page, p.liveSearch = p.pageCount(), live
}

// closeSearch goes back to the page the search took the place of.
func (p *platform) closeSearch() {
	p.page = p.before
	if p.vod != nil {
		p.vod.query, p.vod.author = "", nil
	}
}

func (p *platform) feeds() int {
	if p.vod == nil {
		return 0
	}
	return len(p.vod.p.Feeds())
}

// follows is the platform's list of followed rooms, or nil.
func (p *platform) follows() site.FollowLister {
	f, _ := p.live.(site.FollowLister)
	return f
}

func (p *platform) pageCount() int {
	n := p.feeds()
	if p.live != nil {
		n += 2
	}
	if p.follows() != nil {
		n++
	}
	return n
}

// followPage is the index of the page of followed rooms, or -1.
func (p *platform) followPage() int {
	if p.follows() == nil {
		return -1
	}
	return p.feeds() + 1
}

// pageNames are the chips over the platform's pages.
func (p *platform) pageNames() []string {
	var names []string
	if p.vod != nil {
		for _, f := range p.vod.p.Feeds() {
			names = append(names, f.Name)
		}
	}
	if p.live != nil {
		rec, areas := "推荐", "分区"
		if p.vod != nil {
			rec, areas = "直播", "直播分区"
		}
		names = append(names, rec)
		if p.follows() != nil {
			names = append(names, "关注")
		}
		names = append(names, areas)
	}
	return names
}

// onLive is whether the platform shows live rooms now, which the search
// in the title bar then looks for.
func (p *platform) onLive() bool {
	if p.vod == nil {
		return true
	}
	if p.page >= p.pageCount() {
		return p.liveSearch
	}
	return p.page >= p.feeds()
}

// abilities is what the platform has, as 直播 · 视频.
func (p *platform) abilities() string {
	switch {
	case p.live != nil && p.vod != nil:
		return "直播 · 视频"
	case p.vod != nil:
		return "视频"
	}
	return "直播"
}

// auth is the platform's account, or nil for one without sign-in.
func (p *platform) auth() vod.Auth {
	if p.vod != nil && p.vod.auth != nil {
		return p.vod.auth
	}
	if a, ok := p.live.(vod.Auth); ok {
		return a
	}
	return nil
}

// newPlatforms puts each live site together with the videos of the same
// platform, in the order of the sites; videos of a platform without live
// rooms come after.
func newPlatforms(live []site.Site, vods []*vodState) []*platform {
	var ps []*platform
	for _, s := range live {
		ps = append(ps, &platform{id: s.ID(), name: s.Name(), live: s})
	}
	for _, st := range vods {
		found := false
		for _, p := range ps {
			if p.id == st.p.ID() {
				p.vod, found = st, true
			}
		}
		if !found {
			ps = append(ps, &platform{id: st.p.ID(), name: st.p.Name(), vod: st})
		}
	}
	return ps
}

// prefs is what MyVideo keeps of the window between runs, in settings.json.
type prefs struct {
	Platform string   `json:"platform,omitempty"` // the one showing
	Disabled []string `json:"disabled,omitempty"` // left out of the switcher
}

func prefsPath() string {
	dir := dataDir("")
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "settings.json")
}

func loadPrefs(path string) prefs {
	var pr prefs
	if path != "" {
		if b, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(b, &pr)
		}
	}
	return pr
}

// applyPrefs turns platforms off and picks the one showing as pr says;
// with every platform off, the first comes back.
func (a *App) applyPrefs(pr prefs) {
	for _, p := range a.platforms {
		for _, id := range pr.Disabled {
			if p.id == id {
				p.off = true
			}
		}
	}
	if len(a.shownPlatforms()) == 0 && len(a.platforms) > 0 {
		a.platforms[0].off = false
	}
	a.cur = a.shownPlatforms()[0]
	for _, p := range a.shownPlatforms() {
		if p.id == pr.Platform {
			a.cur = p
		}
	}
}

func (a *App) savePrefs() {
	path := a.prefsFile
	if path == "" {
		return
	}
	pr := prefs{Platform: a.cur.id}
	for _, p := range a.platforms {
		if p.off {
			pr.Disabled = append(pr.Disabled, p.id)
		}
	}
	if b, err := json.MarshalIndent(pr, "", "  "); err == nil {
		_ = os.WriteFile(path, b, 0o600)
	}
}

// platformFor is the platform with id, or nil.
func (a *App) platformFor(id string) *platform {
	for _, p := range a.platforms {
		if p.id == id {
			return p
		}
	}
	return nil
}

// wake starts what p runs in the background, the first time it is wanted.
func (a *App) wake(p *platform) {
	if p == nil || p.started || p.start == nil {
		return
	}
	p.started = true
	p.start()
}

// shownPlatforms is the platforms the switcher offers.
func (a *App) shownPlatforms() []*platform {
	var ps []*platform
	for _, p := range a.platforms {
		if !p.off {
			ps = append(ps, p)
		}
	}
	return ps
}

func (a *App) switchTo(p *platform) {
	a.menuOpen = false
	a.wake(p)
	if a.cur != p {
		a.cur = p
		a.savePrefs()
	}
}

// setEnabled turns p on or off in the switcher; the last one on stays,
// and turning off the one showing shows the first left.
func (a *App) setEnabled(p *platform, on bool) {
	if !on && !p.off && len(a.shownPlatforms()) == 1 {
		return
	}
	p.off = !on
	if on {
		a.wake(p)
	}
	if a.cur.off {
		a.cur = a.shownPlatforms()[0]
	}
	a.savePrefs()
}

// login starts the sign-in of p.
func (a *App) loginTo(p *platform) {
	a.wake(p) // its sign-in may go through what it runs, as Douyin's page
	if p.vod != nil && p.vod.auth != nil {
		a.openLogin(p.vod)
		return
	}
	if auth := p.auth(); auth != nil {
		a.startLogin(p.name, auth, nil)
	}
}

var (
	iconChevronDown = chromeIcon(`<path d="M7.5 10l4.5 4.5 4.5-4.5"/>`)
	iconCheck       = chromeIcon(`<path d="M6 12.5l4 4 8-9"/>`)
	iconSettings    = chromeIcon(`<path d="M4 7h10M18 7h2M4 17h2M10 17h10"/><circle cx="16" cy="7" r="2"/><circle cx="8" cy="17" r="2"/>`)
)

// platformLogo is a platform's official logo, or its first character on
// charcoal while it loads, when it cannot, or for one without a logo.
func platformLogo(c *ui.Context, p *platform, size float32) {
	t := c.Theme()
	if icon := appIcons[p.id]; icon != "" {
		opt := netimage.Options{MaxSide: 192}
		if src, _ := netimage.Load(c, icon, opt); src != nil {
			netimage.Image(c, icon, opt).Size(size, size).Radius(size * 0.24).Shrink(0)
			return
		}
	}
	if p.id == "huya" {
		// The logo is the tiger and the wordmark beside it: the box shows
		// the tiger alone, as wide as the box and in its middle.
		opt := netimage.Options{MaxSide: 480}
		if src, _ := netimage.Load(c, huyaLogo, opt); src != nil {
			k := size / huyaTiger.w
			ui.Box(c).Size(size, size).Shrink(0).Clip().Children(func() {
				netimage.Image(c, huyaLogo, opt).Size(huyaLogoW*k, huyaLogoH*k).Absolute().
					Left(-huyaTiger.x * k).Top(size/2 - huyaTiger.cy*k)
			})
			return
		}
	}
	ui.Box(c).Size(size, size).Radius(size / 2).Shrink(0).Background(t.SurfacePressed).Center().Children(func() {
		ui.Text(c, firstRune(p.name)).FontSize(size * 0.45).FontWeight(700).TextColor(t.Text)
	})
}

// avatarImage is the account's avatar at size once it has come, and
// whether it has: never an empty circle while it loads or when it cannot.
func avatarImage(c *ui.Context, avatar string, size float32) bool {
	if avatar == "" {
		return false
	}
	opt := netimage.Options{MaxSide: 96}
	if src, _ := netimage.Load(c, avatar, opt); src == nil {
		return false
	}
	netimage.Image(c, avatar, opt).Size(size, size).Radius(size / 2).Shrink(0)
	return true
}

// platformMark is a platform's logo, with the account's avatar, when one
// is given and has come, small at its bottom right, ringed in ring.
func platformMark(c *ui.Context, p *platform, avatar string, size float32, ring ui.Color) {
	ui.Box(c).Size(size, size).Shrink(0).Children(func() {
		platformLogo(c, p, size)
		if avatar == "" {
			return
		}
		badge := float32(int(size * 0.5))
		ui.Box(c).Absolute().Right(-3).Bottom(-3).Size(badge+4, badge+4).Radius(badge/2 + 2).Background(ring).Center().Children(func() {
			avatarImage(c, avatar, badge)
		})
	})
}

// numberKeys are the keys that switch to the platforms in the menu's
// order, with ui.Cmd: ⌘1 on macOS, Ctrl+1 elsewhere.
var numberKeys = []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9}

func shortcutName(i int) string {
	mod := "Ctrl+"
	if ui.Cmd == ui.Super {
		mod = "⌘"
	}
	return mod + string(rune('1'+i))
}

// platformShortcuts are the window's keys for the switcher: a number for
// each platform turned on, and Esc to close the menu or 平台与账号.
func (a *App) platformShortcuts(c *ui.Context) {
	for i, p := range a.shownPlatforms() {
		if i >= len(numberKeys) {
			break
		}
		c.OnShortcut(ui.Cmd, numberKeys[i], func() { a.switchTo(p) })
	}
	if (a.menuOpen || a.manageOpen) && a.login == nil { // the login's own 取消 comes first
		c.OnShortcut(0, ui.KeyEscape, func() {
			if a.menuOpen {
				a.menuOpen = false
				return
			}
			a.manageOpen = false
		})
	}
}

// platformPill is the switcher at the top left: the platform showing,
// which opens the menu of the others.
func (a *App) platformPill(c *ui.Context) {
	t := c.Theme()
	p := a.cur
	b := ui.ButtonBase(c.Key("platform-pill")).Row().Height(36).Padding(0, 12, 0, 6).Gap(8).Radius(pillRadius).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("切换平台").Tooltip("切换平台").Transition(hoverFade)
	switch {
	case a.menuOpen:
		b.Background(t.SurfacePressed)
	case b.Hovered():
		b.Background(t.SurfaceHover)
	default:
		b.Background(t.Surface)
	}
	b.Children(func() {
		platformLogo(c, p, 24)
		ui.Text(c, p.name).FontSize(15).FontWeight(700).SingleLine()
		turn := float32(0)
		if a.menuOpen {
			turn = 180
		}
		chev := ui.Icon(c.Key("chevron"), iconChevronDown).Size(16, 16).TextColor(t.TextMuted)
		chev.Rotate(chev.AnimateTo("turn", turn, ui.Snappy))
	})
	if b.Clicked() {
		a.menuOpen = !a.menuOpen
	}
}

// menuMotion brings a menu down out of its button, a little small and
// clear, and takes it back up faster than it came.
var menuMotion = ui.ElementTransition{Colors: true, Duration: 180 * time.Millisecond,
	Enter: &ui.Motion{Opacity: 0, Y: -6, Scale: 0.97}, Exit: &ui.Motion{Opacity: 0, Y: -4, Scale: 0.98}, ExitDuration: 120 * time.Millisecond}

// platformMenu is the switcher's menu under the pill at x: the platforms
// turned on, and the way to 平台与账号.
func (a *App) platformMenu(c *ui.Context, x float32) {
	if !a.menuOpen {
		return
	}
	t := c.Theme()
	ui.Box(c.Key("platform-menu-backdrop")).Absolute().Top(0).Left(0).Right(0).Bottom(0).ZIndex(44).
		HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown {
				a.menuOpen = false
				return true
			}
			return false
		})
	ui.Column(c.Key("platform-menu")).Absolute().Top(48).Left(x).Width(264).Padding(6).Gap(2).Radius(14).
		Background(t.Surface).Border(1, t.Border).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.5)).ZIndex(45).
		TransformOrigin(0.15, 0).Transition(menuMotion).Children(func() {
		for i, p := range a.shownPlatforms() {
			chosen := p == a.cur
			b := ui.ButtonBase(c.Key("platform-"+p.id)).Row().Padding(8, 10).Gap(10).Radius(10).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("切换到" + p.name).AccessSelected(chosen).Transition(hoverFade)
			bg := t.SurfaceHover.Alpha(0)
			if b.Hovered() {
				bg = t.SurfaceHover
			}
			b.Background(bg)
			b.Children(func() {
				avatar := ""
				if auth := p.auth(); auth != nil {
					if acct, ok := auth.Account(); ok {
						avatar = acct.Avatar
					}
				}
				platformMark(c, p, avatar, 32, t.Surface)
				ui.Column(c).Grow(1).Shrink(1).Gap(2).Children(func() {
					w := 400
					if chosen {
						w = 700
					}
					ui.Text(c, p.name).FontSize(14).FontWeight(w).SingleLine()
					ui.Text(c, p.abilities()).FontSize(12).TextColor(t.TextMuted).SingleLine()
				})
				if i < len(numberKeys) {
					ui.Text(c, shortcutName(i)).FontSize(11).TextColor(t.TextMuted).SingleLine()
				}
				ui.Box(c).Size(16, 16).Center().Children(func() {
					if chosen {
						ui.Icon(c, iconCheck).Size(16, 16)
					}
				})
			})
			if b.Clicked() {
				a.switchTo(p)
			}
		}
		ui.Box(c).Height(1).Margin(4, 6).Background(t.Border)
		m := ui.ButtonBase(c.Key("platform-manage")).Row().Padding(8, 10).Gap(10).Radius(10).
			AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("平台与账号")
		if m.Hovered() {
			m.Background(t.SurfaceHover)
		}
		m.Children(func() {
			ui.Box(c).Size(32, 32).Center().Children(func() { ui.Icon(c, iconSettings).Size(18, 18).TextColor(t.TextMuted) })
			ui.Text(c, "平台与账号…").FontSize(14).Grow(1)
		})
		if m.Clicked() {
			a.menuOpen, a.manageOpen = false, true
		}
	})
}

// accountButton is the account of the platform showing, at the top
// right: its avatar, which opens 平台与账号, or the way to sign in.
func (a *App) accountButton(c *ui.Context) {
	p := a.cur
	auth := p.auth()
	if auth == nil {
		return
	}
	t := c.Theme()
	acct, ok := auth.Account()
	if !ok {
		if pill(ui.Button(c.Key("acct-login-"+p.id), "登录")).Tooltip("扫码登录" + p.name).Clicked() {
			a.loginTo(p)
		}
		return
	}
	b := ui.ButtonBase(c.Key("acct-"+p.id)).Size(36, 36).Radius(18).Shrink(0).Cursor(ui.CursorPointer).
		Label(acct.Name).Tooltip(p.name + " · " + acct.Name)
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Center().Children(func() {
		if !avatarImage(c, acct.Avatar, 28) {
			platformLogo(c, p, 28)
		}
	})
	if b.Clicked() {
		a.manageOpen = true
	}
}

// manageSheet is 平台与账号: each platform, whether the switcher offers
// it, and its account.
func (a *App) manageSheet(c *ui.Context) {
	if !a.manageOpen {
		return
	}
	t := c.Theme()
	w, h := c.Size()
	cw := min(520, w-48)
	ui.Box(c.Key("manage-scrim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(colScrim).ZIndex(40).
		HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown {
				a.manageOpen = false
				return true
			}
			return false
		})
	ui.Column(c.Key("manage-card")).Absolute().Left((w-cw)/2).Top(max(24, h/2-220)).Width(cw).
		Padding(20, 20, 16).Gap(4).Radius(14).Background(t.Surface).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.5)).ZIndex(41).Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).MarginBottom(8).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "平台与账号").FontSize(17).FontWeight(700)
				ui.Text(c, "关掉的平台不出现在切换菜单里，至少留一个").FontSize(12).TextColor(t.TextMuted)
			})
			if frameButton(c.Key("manage-close"), iconClose, "关闭", false).Clicked() {
				a.manageOpen = false
			}
		})
		last := len(a.shownPlatforms()) == 1
		for i, p := range a.platforms {
			if i > 0 {
				ui.Box(c).Height(1).Margin(0, 8).Background(t.Border)
			}
			a.manageRow(c, p, last)
		}
	})
}

func (a *App) manageRow(c *ui.Context, p *platform, last bool) {
	t := c.Theme()
	auth := p.auth()
	var acct vod.Account
	signed := false
	if auth != nil {
		acct, signed = auth.Account()
	}
	row := ui.Row(c.Key("manage-"+p.id)).Padding(10, 8).Gap(12).Radius(10).AlignItems(ui.Center)
	if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		platformMark(c, p, acct.Avatar, 40, t.Surface)
		ui.Column(c).Grow(1).Shrink(1).Gap(3).Children(func() {
			name := t.Text
			if p.off {
				name = t.TextMuted
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, p.name).FontSize(14).FontWeight(700).TextColor(name).SingleLine()
				ui.Text(c, p.abilities()).FontSize(12).TextColor(t.TextMuted).SingleLine()
			})
			who := "无需账号"
			switch {
			case signed:
				who = "已登录 · " + acct.Name
			case auth != nil:
				who = "未登录"
			}
			ui.Text(c, who).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
		})
		if auth != nil {
			if signed {
				if pill(ui.Button(c.Key("manage-logout-"+p.id), "退出")).Label("退出" + p.name).Clicked() {
					a.logout(auth)
				}
			} else if pill(ui.Button(c.Key("manage-login-"+p.id), "扫码登录")).Label("登录" + p.name).Clicked() {
				a.loginTo(p)
			}
		}
		on := !p.off
		if ui.Switch(c.Key("manage-on-"+p.id), &on).Label("启用" + p.name).Disabled(!p.off && last).Changed() {
			a.setEnabled(p, on)
		}
	})
}
