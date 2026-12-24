package app

import "github.com/egoist/mygo/ui"

var (
	iconDynamic = svgIcon(`<path d="M4 6.5h16M4 12h16M4 17.5h10"/>`)
	iconLater   = svgIcon(`<rect x="3.5" y="5" width="17" height="14" rx="2.5"/><path d="M10.5 9.3l4.2 2.7-4.2 2.7z"/>`)
)

// pageIcons are the icons of the account's pages in 我的, by name.
var pageIcons = map[string]*ui.SVG{
	"动态": iconDynamic, "关注": iconFollowing, "直播关注": iconFollowing, "历史": iconHistory,
	"稍后再看": iconLater, "收藏": iconFav, "点赞": iconLike, "喜欢": iconHeart, "作品": iconPosts,
}

// accountPages are the pages of p only an account has, by index: the
// feeds needing sign-in, then the rooms followed and watched.
func (p *platform) accountPages() []int {
	var pages []int
	if p.vod != nil {
		for i, f := range p.vod.p.Feeds() {
			if f.NeedsLogin {
				pages = append(pages, i)
			}
		}
	}
	for _, n := range []int{p.followPage(), p.historyPage()} {
		if n >= 0 {
			pages = append(pages, n)
		}
	}
	return pages
}

// accountButton is the account of the platform showing, at the top
// right: its avatar, which opens 我的, or the way to sign in.
func (a *App) accountButton(c *ui.Context) {
	p := a.cur
	auth := p.auth()
	if auth == nil {
		return
	}
	t := c.Theme()
	acct, ok := auth.Account()
	if !ok {
		if iconPill(c.Key("acct-login-"+p.id), iconLogin, "扫码登录"+p.name, false).Clicked() {
			a.loginTo(p)
		}
		return
	}
	b := ui.ButtonBase(c.Key("acct-"+p.id)).Size(36, 36).Radius(18).Shrink(0).Cursor(ui.CursorPointer).
		Label("我的").Tooltip("我的 · " + acct.Name).Transition(hoverFade)
	switch {
	case a.shows(overlayMine):
		b.Background(t.SurfacePressed)
	case b.Hovered():
		b.Background(t.SurfaceHover)
	default:
		b.Background(t.SurfaceHover.Alpha(0))
	}
	b.Center().Children(func() {
		if !avatarImage(c, acct.Avatar, 28) {
			platformLogo(c, p, 28)
		}
	})
	if b.Clicked() {
		a.toggleOverlay(overlayMine)
	}
}

// minePanel is 我的 under the avatar: the account of the platform showing,
// its own pages to go to, 设置 and signing out; right is the panel's
// distance from the window's right edge.
func (a *App) minePanel(c *ui.Context, right float32) {
	if !a.shows(overlayMine) {
		return
	}
	p := a.cur
	auth := p.auth()
	if auth == nil {
		a.closeOverlay(overlayMine)
		return
	}
	acct, ok := auth.Account()
	if !ok {
		a.closeOverlay(overlayMine)
		return
	}
	t := c.Theme()
	c.OnWindowShortcut(0, ui.KeyEscape, func() { a.closeOverlay(overlayMine) })
	ui.Box(c.Key("mine-backdrop")).Absolute().Top(0).Left(0).Right(0).Bottom(0).ZIndex(44).
		HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown {
				a.closeOverlay(overlayMine)
				return true
			}
			return false
		})
	ui.Column(c.Key("mine-panel")).Absolute().Top(48).Right(right).Width(264).Padding(6).Gap(2).Radius(14).
		Background(inksOf(c).pop).Border(1, t.Border).Shadow(0, 8, 24, 0, inksOf(c).shadow).ZIndex(45).
		TransformOrigin(0.9, 0).Transition(menuMotion).Children(func() {
		ui.Row(c).Padding(10, 10, 12).Gap(12).AlignItems(ui.Center).Children(func() {
			platformMark(c, p, acct.Avatar, 44, inksOf(c).pop)
			ui.Column(c).Grow(1).Shrink(1).Gap(3).Children(func() {
				ui.Text(c, acct.Name).FontSize(15).FontWeight(700).SingleLine().Ellipsis("…")
				sub := p.name
				if acct.VIP {
					sub += " · 大会员"
				}
				ui.Text(c, sub).FontSize(12).TextColor(t.TextMuted).SingleLine()
			})
		})
		names := p.pageNames()
		if pages := p.accountPages(); len(pages) > 0 {
			ui.Box(c).Height(1).Margin(0, 6, 4).Background(t.Border)
			for _, n := range pages {
				name := names[n]
				icon := pageIcons[name]
				if icon == nil {
					icon = iconEnter
				}
				if mineItem(c, "mine-page-"+name, icon, name, "", p.page == n).Clicked() {
					a.closeOverlay(overlayMine)
					p.page = n
					a.pageShown(p)
				}
			}
		}
		ui.Box(c).Height(1).Margin(4, 6).Background(t.Border)
		if mineItem(c, "mine-settings", iconSettings, "设置…", settingsName(), false).Clicked() {
			a.openPlatformSettings(a.cur)
		}
		if mineItem(c, "mine-logout", iconLogout, "退出登录", "", false).Clicked() {
			a.closeOverlay(overlayMine)
			a.logout(auth)
		}
	})
}

// mineItem is a row of 我的: icon, name, and the keys for it or a check
// for the page showing.
func mineItem(c *ui.Context, key string, icon *ui.SVG, name, keys string, chosen bool) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key(key)).Row().Height(36).Padding(0, 10).Gap(12).Radius(10).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(name).AccessSelected(chosen).Transition(hoverFade)
	bg := t.SurfaceHover.Alpha(0)
	if b.Hovered() {
		bg = t.SurfaceHover
	}
	b.Background(bg).Children(func() {
		ui.Icon(c, icon).Size(18, 18).TextColor(t.TextMuted)
		weight := 400
		if chosen {
			weight = 700
		}
		ui.Text(c, name).FontSize(14).FontWeight(weight).Grow(1).SingleLine()
		if keys != "" {
			ui.Text(c, keys).FontSize(11).TextColor(t.TextMuted).SingleLine()
		}
		if chosen {
			ui.Icon(c, iconCheck).Size(16, 16)
		}
	})
	return b
}
