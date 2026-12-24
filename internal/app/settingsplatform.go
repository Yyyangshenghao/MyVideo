package app

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// platformSetting is a setting in a platform's page of 设置, under the
// heading group; a platform has it when has says so, so a new platform
// gets the settings of what it can do, and a setting of one platform's own
// is one more entry here.
type platformSetting struct {
	group string
	has   func(p *platform) bool
	row   func(a *App, c *ui.Context, p *platform)
}

// platformSettings are what a platform's page offers, under their groups
// in the order they first come.
var platformSettings = []platformSetting{
	{group: "直播", has: func(p *platform) bool { return p.live != nil }, row: (*App).liveQualityRow},
	{group: "视频", has: func(p *platform) bool { return p.vod != nil }, row: (*App).vodQualityRow},
	{group: "视频", has: (*platform).levels, row: (*App).levelRow},
	{group: "推荐", has: (*platform).swipes, row: (*App).smoothRow},
	{group: "推荐", has: (*platform).feedFilterable, row: (*App).feedFilterRow},
}

// levels reports whether the platform's videos can level their loudness.
func (p *platform) levels() bool {
	if p.vod == nil {
		return false
	}
	_, ok := p.vod.p.(vod.Leveler)
	return ok
}

// levelRow is 音量均衡 in the page of a platform whose videos can level.
// Off by default, as MyDouyin's: on, each video starts some 0.4 s later.
func (a *App) levelRow(c *ui.Context, p *platform) {
	settingRow(c, "setting-level-"+p.id, "音量均衡", "自动拉平不同视频的响度差异；开启后每条视频起播会慢约半秒", func() {
		on := a.level
		if ui.Switch(c.Key("setting-level-switch-"+p.id), &on).Label("音量均衡").Changed() {
			a.level = on
			a.syncLevel()
			a.savePrefs()
		}
	})
}

// syncLevel tells the platforms that level (vod.Leveler) whether to.
func (a *App) syncLevel() {
	for _, st := range a.vods {
		if l, ok := st.p.(vod.Leveler); ok {
			l.SetLoudnessNorm(a.level)
		}
	}
}

// feedFilterable reports whether the platform's swipe feed can skip ads,
// rooms on air and 图文 posts.
func (p *platform) feedFilterable() bool {
	if p.vod == nil {
		return false
	}
	_, ok := p.vod.p.(vod.FeedFilterer)
	return ok
}

// platformPage is p's page of 设置, below its head: its settings by group.
func (a *App) platformPage(c *ui.Context, p *platform) {
	var groups []string
	for _, s := range platformSettings {
		if s.has(p) && !slices.Contains(groups, s.group) {
			groups = append(groups, s.group)
		}
	}
	if len(groups) == 0 {
		ui.Text(c, p.name+"没有可以设置的项").FontSize(12).TextColor(c.Theme().TextMuted).Padding(12, 8)
		return
	}
	for _, g := range groups {
		settingGroup(c, "platform-"+p.id+"-"+g, g, func() {
			for _, s := range platformSettings {
				if s.group == g && s.has(p) {
					s.row(a, c, p)
				}
			}
		})
	}
}

// platformHead is the top of p's page: its mark, name, what it has and
// its account, the way to sign in or out, and whether the switcher
// offers it, which the last platform on keeps.
func (a *App) platformHead(c *ui.Context, p *platform) {
	t := c.Theme()
	auth := p.auth()
	var acct vod.Account
	signed := false
	if auth != nil {
		acct, signed = auth.Account()
	}
	last := !p.off && len(a.shownPlatforms()) == 1
	ui.Row(c.Key("manage-"+p.id)).Padding(0, 8, 12).Gap(16).AlignItems(ui.Center).Children(func() {
		platformMark(c, p, acct.Avatar, 56, inksOf(c).pop)
		ui.Column(c).Grow(1).Shrink(1).Gap(4).Children(func() {
			name := t.Text
			if p.off {
				name = t.TextMuted
			}
			ui.Text(c, p.name).FontSize(22).FontWeight(700).TextColor(name).SingleLine()
			who := "无需账号"
			switch {
			case signed:
				who = "已登录 · " + acct.Name
			case auth != nil:
				who = "未登录"
			}
			state := p.abilities() + " · " + who
			if p.off {
				state += " · 已关闭，不出现在切换菜单里"
			}
			ui.Text(c, state).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
		})
		if auth != nil {
			if signed {
				if iconPill(c.Key("manage-logout-"+p.id), iconLogout, "退出"+p.name, false).Clicked() {
					a.logout(auth)
				}
			} else if iconPill(c.Key("manage-login-"+p.id), iconQR, "扫码登录"+p.name, true).Clicked() {
				a.loginTo(p)
			}
		}
		on := !p.off
		sw := ui.Switch(c.Key("manage-on-"+p.id), &on).Label("启用" + p.name).Disabled(last)
		if last {
			sw.Tooltip("至少留一个平台")
		} else {
			sw.Tooltip("启用" + p.name)
		}
		if sw.Changed() {
			a.setEnabled(p, on)
		}
	})
	ui.Box(c).Height(1).Margin(0, 8).Background(t.Border).Shrink(0)
}

// liveQualityRow is 直播默认清晰度 in p's page.
func (a *App) liveQualityRow(c *ui.Context, p *platform) {
	id := p.id
	settingRow(c, "setting-live-quality-"+id, "默认清晰度", "打开直播间时用的清晰度，没有这一档就用低一档；播放时仍可切换", func() {
		chosen := 0
		for i, q := range liveQualities {
			if q == a.liveQualityFor(id) {
				chosen = i
			}
		}
		if chips(c, "setting-live-quality-chips-"+id, &chosen, -1, liveQualities...) {
			if a.liveQuality == nil {
				a.liveQuality = map[string]string{}
			}
			a.liveQuality[id] = liveQualities[chosen]
			a.savePrefs()
		}
	})
}

// vodQualityRow is 视频默认清晰度 in p's page.
func (a *App) vodQualityRow(c *ui.Context, p *platform) {
	id := p.id
	settingRow(c, "setting-quality-"+id, "默认清晰度", "打开视频时用的清晰度，没有这一档就用低一档；智能交给平台选", func() {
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

// feedFilterRow is 推荐过滤 in the page of a platform whose swipe feed
// can skip things.
func (a *App) feedFilterRow(c *ui.Context, p *platform) {
	settingRow(c, "setting-feed-filter", "推荐过滤", "刷推荐时跳过点亮的内容，之后加载的生效；不过滤直播时，直播间直接在推荐里播放，发弹幕点「进入直播间」", func() {
		if feedFilterChips(c, "setting-feed-filter", &a.feedFilter) {
			a.syncFeedFilter()
			a.savePrefs()
		}
	})
}
