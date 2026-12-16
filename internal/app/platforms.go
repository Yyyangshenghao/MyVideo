package app

import (
	"context"
	"encoding/json"
	"log"
	"maps"
	"path/filepath"
	"sort"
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
	// its live rooms and their areas; pageCount is its 搜索.
	page       int
	liveSearch bool // 搜索 searches rooms, not videos
	before     int  // the page shown before 搜索, for ⌘[

	lastIn map[string]int // the page last shown of each group of pages, to come back to
}

// showSearch shows 搜索, of rooms (live) or videos.
func (p *platform) showSearch(live bool) {
	if p.page < p.pageCount() {
		p.before = p.page
	}
	p.page, p.liveSearch = p.pageCount(), live
}

// closeSearch goes back to the page shown before 搜索. What it found
// stays for coming back, and the search says its query again, not what
// was typed and left.
func (p *platform) closeSearch() {
	p.page = p.before
	if p.vod != nil {
		p.vod.query, p.vod.author = p.vod.searched, nil
	}
}

func (p *platform) feeds() int {
	if p.vod == nil {
		return 0
	}
	return len(p.vod.p.Feeds())
}

// follows is the platform's list of followed rooms, or nil: the live
// site's own, or, for one signed out, its videos' account's.
func (p *platform) follows() site.FollowLister {
	if p.live == nil {
		return nil
	}
	if f, ok := p.live.(site.FollowLister); ok {
		return f
	}
	if p.vod != nil {
		f, _ := p.vod.p.(site.FollowLister)
		return f
	}
	return nil
}

// roomSearcher searches rooms through a platform's videos' account, for a
// live site whose search answers only those signed in, as Douyin's.
type roomSearcher interface {
	SearchRooms(ctx context.Context, keyword string, page int) (site.RoomPage, error)
}

// searchRooms is how the platform searches its rooms: through its videos'
// account when that can, else as its live site does.
func (p *platform) searchRooms() func(ctx context.Context, keyword string, page int) (site.RoomPage, error) {
	if p.vod != nil {
		if s, ok := p.vod.p.(roomSearcher); ok {
			return s.SearchRooms
		}
	}
	return p.live.Search
}

// histories is the platform's list of rooms watched lately, or nil.
func (p *platform) histories() site.HistoryLister {
	h, _ := p.live.(site.HistoryLister)
	return h
}

func (p *platform) pageCount() int {
	n := p.feeds()
	if p.live != nil {
		n += 2
	}
	if p.follows() != nil {
		n++
	}
	if p.histories() != nil {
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

// historyPage is the index of the page of rooms watched lately, after
// 关注, or -1.
func (p *platform) historyPage() int {
	if p.histories() == nil {
		return -1
	}
	n := p.feeds() + 1
	if p.follows() != nil {
		n++
	}
	return n
}

// pageGroup is a kind of page of a platform, as 视频 or 直播: the pages
// it holds, by index, and their names under it.
type pageGroup struct {
	name   string
	pages  []int
	labels []string
}

// pageGroups are the platform's pages by kind, the feeds of its videos by
// their Group and then its live pages as 直播; nil when its feeds have no
// groups, as they show in one row. A group only of feeds that need
// signing in, the account's own as 我的, comes last, after 直播.
func (p *platform) pageGroups() []pageGroup {
	if p.vod == nil {
		return nil
	}
	feeds := p.vod.p.Feeds()
	var gs []pageGroup
	at := map[string]int{}
	own := map[string]bool{} // the groups only of feeds needing sign-in
	for i, f := range feeds {
		if f.Group == "" {
			return nil
		}
		j, ok := at[f.Group]
		if !ok {
			j = len(gs)
			at[f.Group] = j
			gs = append(gs, pageGroup{name: f.Group})
			own[f.Group] = true
		}
		own[f.Group] = own[f.Group] && f.NeedsLogin
		gs[j].pages = append(gs[j].pages, i)
		gs[j].labels = append(gs[j].labels, f.Name)
	}
	if p.live != nil {
		// Under 直播 they need not say so.
		g := pageGroup{name: "直播", pages: []int{len(feeds)}, labels: []string{"推荐"}}
		if n := p.followPage(); n >= 0 {
			g.pages, g.labels = append(g.pages, n), append(g.labels, "关注")
		}
		if n := p.historyPage(); n >= 0 {
			g.pages, g.labels = append(g.pages, n), append(g.labels, "历史")
		}
		g.pages, g.labels = append(g.pages, p.pageCount()-1), append(g.labels, "分区")
		gs = append(gs, g)
	}
	sort.SliceStable(gs, func(i, j int) bool { return !own[gs[i].name] && own[gs[j].name] })
	return append(gs, pageGroup{name: "搜索", pages: []int{p.pageCount()}, labels: []string{"搜索"}})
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
		rec, follow, areas := "推荐", "关注", "分区"
		if p.vod != nil {
			rec, follow, areas = "直播", "直播关注", "直播分区" // its videos have a 关注 of their own
		}
		names = append(names, rec)
		if p.follows() != nil {
			names = append(names, follow)
		}
		if p.histories() != nil {
			names = append(names, "历史")
		}
		names = append(names, areas)
	}
	return append(names, "搜索")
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
	Platform string            `json:"platform,omitempty"`          // the one showing
	Disabled []string          `json:"disabled,omitempty"`          // left out of the switcher
	Solo     bool              `json:"soloAudio,omitempty"`         // 播放窗口's 声音独占
	Multi    bool              `json:"multiWindow,omitempty"`       // a click opens a window of its own
	Quality  map[string]string `json:"qualities,omitempty"`         // 默认清晰度 by platform; none the first of defaultQualities
	Live     map[string]string `json:"liveQualities,omitempty"`     // 直播默认清晰度 by platform; none 最高
	Sound    soundPrefs        `json:"sound,omitzero"`              // the volume, muted and speed the last player was left at
	Saver    bool              `json:"backgroundSaver,omitempty"`   // 后台直播省流
	Autoplay string            `json:"autoplay,omitempty"`          // 播完后
	Tray     bool              `json:"tray,omitempty"`              // 菜单栏图标
	Danmaku  danmakuPrefs      `json:"danmaku,omitzero"`            // 弹幕, for every platform
	Font     string            `json:"font,omitempty"`              // 界面字体; none the system's
	Detailed bool              `json:"windowsDetailed,omitempty"`   // 播放窗口's rows with covers
	Hotkeys  map[string]string `json:"hotkeys,omitempty"`           // 全局快捷键, by action; "" is none
	Special  []*specialFollow  `json:"special,omitempty"`           // 特别关注
	SideW    float32           `json:"sideWidth,omitempty"`         // the player's side panel, as its edge was dragged; 0 its default
	NoUpdate bool              `json:"noAutoUpdate,omitempty"`      // 自动检查更新 off
	NoReturn bool              `json:"noShowMainOnClose,omitempty"` // 关闭播放窗口后打开主窗口 off
	LiveFeed bool              `json:"liveInFeeds,omitempty"`       // 推荐过滤: 直播 not skipped
	AdsFeed  bool              `json:"adsInFeeds,omitempty"`        // 推荐过滤: 广告 not skipped
	NoAlbums bool              `json:"noAlbumsInFeeds,omitempty"`   // 推荐过滤: 图文 skipped
}

func prefsPath() string {
	dir := dataDir("")
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "settings.json")
}

// loadPrefs reads settings.json; one that does not decode is moved aside
// (readJSON) and the defaults are used.
func loadPrefs(path string) prefs {
	var pr prefs
	if readJSON(path, &pr) != nil {
		return prefs{}
	}
	return pr
}

// applyPrefs turns platforms off and picks the one showing as pr says;
// with every platform off, the first comes back.
func (a *App) applyPrefs(pr prefs) {
	a.soloAudio, a.multiWindow, a.windowsDetailed = pr.Solo, pr.Multi, pr.Detailed
	a.hotkeys = defaultHotkeys(pr.Hotkeys)
	a.danmaku = pr.Danmaku
	a.font = pr.Font
	setAppFont(a.font)
	a.quality, a.liveQuality = maps.Clone(pr.Quality), maps.Clone(pr.Live)
	if a.quality == nil {
		a.quality = map[string]string{}
	}
	if a.liveQuality == nil {
		a.liveQuality = map[string]string{}
	}
	a.sound, a.saver, a.autoplay, a.trayOn = pr.Sound, pr.Saver, pr.Autoplay, pr.Tray
	a.sideW = pr.SideW
	a.upd.auto = !pr.NoUpdate
	a.returnMain = !pr.NoReturn
	a.feedFilter = vod.FeedFilter{Ads: !pr.AdsFeed, Live: !pr.LiveFeed, Albums: pr.NoAlbums}
	a.syncFeedFilter()
	a.follow.special = map[string]*specialFollow{}
	for _, s := range pr.Special {
		if s != nil && s.ID != "" {
			a.follow.special[s.key()] = s
		}
	}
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
	if b, err := json.MarshalIndent(a.currentPrefs(), "", "  "); err == nil {
		if err := writeFileAtomic(path, b); err != nil {
			log.Printf("myvideo: settings: %v", err)
		}
	}
}

// currentPrefs is what settings.json keeps of the app as it is now.
func (a *App) currentPrefs() prefs {
	pr := prefs{Platform: a.cur.id, Solo: a.soloAudio, Multi: a.multiWindow, Detailed: a.windowsDetailed, Hotkeys: a.hotkeys, Quality: a.quality, Live: a.liveQuality, Sound: a.sound, Saver: a.saver, Autoplay: a.autoplay, Tray: a.trayOn, Danmaku: a.danmaku, Font: a.font, SideW: a.sideW, NoUpdate: !a.upd.auto, NoReturn: !a.returnMain, LiveFeed: !a.feedFilter.Live, AdsFeed: !a.feedFilter.Ads, NoAlbums: a.feedFilter.Albums}
	for _, s := range a.follow.special {
		pr.Special = append(pr.Special, s)
	}
	sort.Slice(pr.Special, func(i, j int) bool { return pr.Special[i].key() < pr.Special[j].key() })
	for _, p := range a.platforms {
		if p.off {
			pr.Disabled = append(pr.Disabled, p.id)
		}
	}
	return pr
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
	a.closeOverlay(overlayMenu)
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
		if src, _ := netPicLoad(c, icon, opt); src != nil {
			netPic(c, icon, opt).Size(size, size).Radius(size * 0.24).Shrink(0)
			return
		}
	}
	if p.id == "huya" {
		// The logo is the tiger and the wordmark beside it: the box shows
		// the tiger alone, as wide as the box and in its middle.
		opt := netimage.Options{MaxSide: 480}
		if src, _ := netPicLoad(c, huyaLogo, opt); src != nil {
			k := size / huyaTiger.w
			ui.Box(c).Size(size, size).Shrink(0).Clip().Children(func() {
				netPic(c, huyaLogo, opt).Size(huyaLogoW*k, huyaLogoH*k).Absolute().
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
	if src, _ := netPicLoad(c, avatar, opt); src == nil {
		return false
	}
	netPic(c, avatar, opt).Size(size, size).Radius(size / 2).Shrink(0)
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
// each platform turned on, ⌘, for 设置, and Esc to close the menu or 设置.
func (a *App) platformShortcuts(c *ui.Context) {
	for i, p := range a.shownPlatforms() {
		if i >= len(numberKeys) {
			break
		}
		c.OnWindowShortcut(ui.Cmd, numberKeys[i], func() { a.switchTo(p) })
	}
	c.OnWindowShortcut(ui.Cmd|ui.Shift, ui.KeyP, func() { a.toggleOverlay(overlayWindows) })
	c.OnWindowShortcut(ui.Cmd, ui.KeyL, a.openClipboardLink)
	c.OnWindowShortcut(ui.Cmd, ui.KeyComma, func() {
		if a.shows(overlaySettings) {
			a.closeSettings()
		} else {
			a.openSettings(a.settingsTab)
		}
	})
	if (a.shows(overlayMenu) || a.shows(overlaySettings) || a.shows(overlayWindows)) && a.login == nil && a.recording == "" { // the login's own 取消 comes first
		c.OnWindowShortcut(0, ui.KeyEscape, func() {
			switch {
			case a.shows(overlayMenu):
				a.closeOverlay(overlayMenu)
			case a.shows(overlaySettings):
				a.closeSettings()
			default:
				a.closeOverlay(overlayWindows)
			}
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
	case a.shows(overlayMenu):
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
		if a.shows(overlayMenu) {
			turn = 180
		}
		chev := ui.Icon(c.Key("chevron"), iconChevronDown).Size(16, 16).TextColor(t.TextMuted)
		chev.Rotate(chev.AnimateTo("turn", turn, ui.Snappy))
	})
	if b.Clicked() {
		a.toggleOverlay(overlayMenu)
	}
}

// menuMotion brings a menu down out of its button, a little small and
// clear, and takes it back up faster than it came.
var menuMotion = ui.ElementTransition{Colors: true, Duration: 180 * time.Millisecond,
	Enter: &ui.Motion{Opacity: 0, Y: -6, Scale: 0.97}, Exit: &ui.Motion{Opacity: 0, Y: -4, Scale: 0.98}, ExitDuration: 120 * time.Millisecond}

// platformMenu is the switcher's menu under the pill at x: the platforms
// turned on, and the way to 设置.
func (a *App) platformMenu(c *ui.Context, x float32) {
	if !a.shows(overlayMenu) {
		return
	}
	t := c.Theme()
	ui.Box(c.Key("platform-menu-backdrop")).Absolute().Top(0).Left(0).Right(0).Bottom(0).ZIndex(44).
		HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown {
				a.closeOverlay(overlayMenu)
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
		m := ui.ButtonBase(c.Key("platform-settings")).Row().Padding(8, 10).Gap(10).Radius(10).
			AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("设置")
		if m.Hovered() {
			m.Background(t.SurfaceHover)
		}
		m.Children(func() {
			ui.Box(c).Size(32, 32).Center().Children(func() { ui.Icon(c, iconSettings).Size(18, 18).TextColor(t.TextMuted) })
			ui.Text(c, "设置…").FontSize(14).Grow(1)
			ui.Text(c, settingsName()).FontSize(11).TextColor(t.TextMuted).SingleLine()
			ui.Box(c).Size(16, 16)
		})
		if m.Clicked() {
			a.openSettings(settingsAccounts)
		}
	})
}

// manageSection is 平台与账号 in 设置: each platform, whether the switcher
// offers it, and its account.
func (a *App) manageSection(c *ui.Context) {
	t := c.Theme()
	last := len(a.shownPlatforms()) == 1
	for i, p := range a.platforms {
		if i > 0 {
			ui.Box(c).Height(1).Margin(0, 8).Background(t.Border)
		}
		a.manageRow(c, p, last)
	}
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
				if iconPill(c.Key("manage-logout-"+p.id), iconLogout, "退出"+p.name, false).Clicked() {
					a.logout(auth)
				}
			} else if iconPill(c.Key("manage-login-"+p.id), iconQR, "扫码登录"+p.name, false).Clicked() {
				a.loginTo(p)
			}
		}
		on := !p.off
		if ui.Switch(c.Key("manage-on-"+p.id), &on).Label("启用" + p.name).Disabled(!p.off && last).Changed() {
			a.setEnabled(p, on)
		}
	})
}
