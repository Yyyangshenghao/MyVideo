package app

// MyVideo updates itself with MyGo's signed updates, as MyDouyin does:
// mygo build signs each release's archive and manifest with the key whose
// public half mygo.json holds, and they go up with the GitHub release. The
// app reads the latest release's manifest at launch and every few hours,
// unless 设置 › 关于 turns that off, and when asked there; a newer version
// shows as a button in the title bar, which opens its notes and the install
// dialog. A build of go build, which has no key, never checks.
//
// Installing leaves the running app as it is: the new version runs once the
// app relaunches. The download goes on behind the dialog once it is closed,
// and the app relaunches only when asked.

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// updateEvery is how often the app checks again while it runs.
const updateEvery = 6 * time.Hour

// release is a newer version, its notes, and how to install it.
type release struct {
	Version string
	Notes   string
	install func(ctx context.Context, progress func(done, total int64)) error
}

// updates is where updating is at, on the main thread like the rest of App.
type updates struct {
	check      func(context.Context) (*release, error) // nil while the build cannot update; a nil release when up to date
	auto       bool                                    // checking by itself (设置 › 关于)
	checking   bool
	latest     bool   // the last check found nothing newer
	checkErr   string // why the last check asked for in 设置 failed
	found      *release
	dialogOpen bool    // the notes & install dialog is open
	dismissed  bool    // 稍后 for the version found: the title bar leaves it out
	busy       bool    // downloading and installing found
	ready      bool    // found is installed, and runs once the app relaunches
	progress   float64 // of the download, 0 to 1
	err        string  // why installing failed
}

var (
	iconUpdate  = svgIcon(`<path d="M12 4v11M7.5 10.5L12 15l4.5-4.5"/><path d="M5 19h14"/>`)
	iconRestart = svgIcon(`<path d="M19.5 12a7.5 7.5 0 1 1-2.2-5.3"/><path d="M19.5 4.5v4h-4"/>`)
	iconSnooze  = svgIcon(`<circle cx="12" cy="12" r="8"/><path d="M12 8v4.5l3 2"/>`)
	iconRefresh = svgIcon(`<path d="M19.5 12a7.5 7.5 0 1 1-2.2-5.3L19.5 9"/><path d="M19.5 4.5V9H15"/>`)
)

// watchUpdates checks for a newer version now and every updateEvery, when
// the build can update itself.
func (a *App) watchUpdates() {
	if !mygo.Updater.Enabled() {
		return
	}
	a.upd.check = func(ctx context.Context) (*release, error) {
		u, err := mygo.Updater.Check(ctx)
		if err != nil || u == nil {
			return nil, err
		}
		return &release{Version: u.Version, Notes: strings.TrimSpace(u.Notes), install: u.Install}, nil
	}
	go func() {
		for {
			a.win.Update(func() {
				if a.upd.auto {
					a.checkUpdate(false)
				}
			})
			time.Sleep(updateEvery)
		}
	}()
}

// checkUpdate asks whether there is a newer version. manual is 设置
// asking, which is told why it failed; the app's own check is quiet, the
// next one comes in updateEvery.
func (a *App) checkUpdate(manual bool) {
	u := &a.upd
	if u.check == nil || u.busy || u.ready || u.checking {
		return
	}
	check := u.check
	u.checking, u.checkErr = true, ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		r, err := check(ctx)
		a.win.Update(func() {
			u.checking = false
			switch {
			case err != nil:
				if manual {
					u.checkErr = "检查失败：" + humanErr(err)
				}
			case r == nil:
				u.latest = true
				if manual {
					a.toast("已是最新版本")
				}
			case !u.busy:
				prev := ""
				if u.found != nil {
					prev = u.found.Version
				}
				u.found, u.err, u.latest = r, "", false
				if manual || r.Version != prev {
					u.dismissed = false
				}
				if manual {
					u.dialogOpen = true
				}
			}
		})
	}()
}

// installUpdate downloads the version found, checks its signature and puts
// it in place; waited for in the dialog, it then relaunches.
func (a *App) installUpdate() {
	u := &a.upd
	r := u.found
	if r == nil || u.busy || u.ready {
		return
	}
	u.busy, u.progress, u.err, u.dismissed = true, 0, "", false
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		shown := -1
		err := r.install(ctx, func(done, total int64) {
			if total <= 0 {
				return
			}
			if pct := int(done * 100 / total); pct != shown { // a frame a percent, not a chunk
				shown = pct
				a.win.Update(func() { u.progress = float64(pct) / 100 })
			}
		})
		a.win.Update(func() {
			u.busy = false
			if err != nil {
				u.err = "更新没装上：" + humanErr(err)
				return
			}
			u.ready = true
			if u.dialogOpen {
				a.relaunchUpdated()
				return
			}
			a.toast("v" + r.Version + " 已下载好，点标题栏的重启按钮完成更新")
		})
	}()
}

// relaunchUpdated quits, saving what OnWillQuit saves, and starts the
// version installed with what the app was started with.
func (a *App) relaunchUpdated() {
	mygo.App.Relaunch(os.Args[1:]...)
}

// updateLabel names where updating is at, for the title bar's button.
func (u *updates) label() string {
	switch {
	case u.busy && u.progress < 1:
		return "正在下载 v" + u.found.Version + "（" + percent(u.progress) + "）"
	case u.busy:
		return "正在安装 v" + u.found.Version
	case u.ready:
		return "重启以完成更新到 v" + u.found.Version
	case u.err != "":
		return "更新失败"
	}
	return "有新版本 v" + u.found.Version
}

func percent(f float64) string { return fmt.Sprintf("%d%%", int(f*100)) }

// updateButton sits in the title bar while a newer version waits: a
// download arrow with a dot, a ring of progress as it downloads, a restart
// arrow once installed. It opens the dialog.
func (a *App) updateButton(c *ui.Context) {
	u := &a.upd
	if u.found == nil || (u.dismissed && !u.busy && !u.ready && u.err == "") {
		return
	}
	t := c.Theme()
	icon := iconUpdate
	if u.ready {
		icon = iconRestart
	}
	ui.Box(c.Key("update-btn")).Size(34, 34).Shrink(0).Children(func() {
		if iconPill(c.Key("update"), icon, u.label(), u.ready).Clicked() {
			if u.ready {
				a.relaunchUpdated()
				return
			}
			u.dialogOpen = !u.dialogOpen
		}
		switch {
		case u.busy:
			ui.Box(c).Absolute().Left(0).Right(0).Bottom(-1).Height(2).Radius(1).Background(t.Surface).Children(func() {
				ui.Box(c).Height(2).Radius(1).Width(34 * float32(u.progress)).Background(t.Accent)
			})
		case !u.ready:
			dot := colLive
			if u.err == "" {
				dot = t.Accent
			}
			ui.Box(c).Absolute().Top(1).Right(1).Size(8, 8).Radius(4).Background(dot).Border(1.5, t.Background)
		}
	})
}

// updateDialog shows the version found, its notes, the download's progress,
// and install / later.
func (a *App) updateDialog(c *ui.Context) {
	u := &a.upd
	if !u.dialogOpen || u.found == nil {
		u.dialogOpen = false
		return
	}
	t := c.Theme()
	r := u.found
	ui.DialogBase(c.Key("update-dialog"), &u.dialogOpen, func(back, panel ui.Element) {
		if panel.OverlayShortcut(0, ui.KeyEnter) && !u.busy {
			a.updatePrimary()
		}
		back.Background(ui.RGBA(0, 0, 0, 0.62))
		panel.Width(400).Gap(16).Padding(20).Radius(16).Background(sidePanelBg).Border(1, ui.RGBA(255, 255, 255, 0.06)).
			Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.5)).Label("发现新版本")
		panel.Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Start).Children(func() {
				ui.Column(c).Grow(1).Gap(4).Children(func() {
					title := "发现新版本 v" + r.Version
					switch {
					case u.busy && u.progress < 1:
						title = "正在下载 v" + r.Version
					case u.busy:
						title = "正在安装 v" + r.Version
					case u.ready:
						title = "v" + r.Version + " 已下载好"
					}
					ui.Text(c, title).FontSize(17).FontWeight(700)
					cur := appVersion()
					if mygo.App.Version() != "" {
						cur = "v" + cur
					}
					ui.Text(c, "当前 "+cur).FontSize(12).FontFeatures("tnum").TextColor(t.TextMuted)
				})
				if viewerButton(c, "update-close", iconClear, "关闭（Esc）").Clicked() {
					u.dialogOpen = false
				}
			})

			if lines := releaseNotes(r.Notes); len(lines) > 0 {
				ui.Scroll(c.Key("update-notes")).MaxHeight(200).Padding(12).Gap(8).Radius(12).Background(t.Surface).Children(func() {
					for i, line := range lines {
						ui.Row(c.Key(i)).Gap(8).AlignItems(ui.Start).Children(func() {
							ui.Box(c).Size(4, 4).Radius(2).Background(t.TextMuted).Margin(7, 0, 0, 0).Shrink(0)
							ui.Text(c, line).FontSize(13).Grow(1).Shrink(1).MinWidth(0)
						})
					}
				})
			} else {
				ui.Text(c, "包含功能改进与问题修复。").FontSize(13).TextColor(t.TextMuted)
			}

			switch {
			case u.ready:
				ui.Text(c, "重启后生效；不重启就在下次打开时生效。").FontSize(12).TextColor(t.TextMuted)
			case u.busy:
				ui.Column(c).Gap(6).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Children(func() {
						status, right := "正在下载，关掉这里也会在后台继续", percent(u.progress)
						if u.progress >= 1 {
							status, right = "正在安装", ""
						}
						ui.Text(c, status).FontSize(12).TextColor(t.TextMuted).Grow(1)
						ui.Text(c, right).FontSize(12).FontWeight(700).FontFeatures("tnum")
					})
					ui.Box(c).Height(4).Radius(2).Background(t.Surface).Children(func() {
						ui.Box(c).Height(4).Radius(2).Width(360 * float32(min(max(u.progress, 0), 1))).Background(t.Accent)
					})
				})
			case u.err != "":
				ui.Text(c, u.err).FontSize(12).TextColor(t.Danger).MaxLines(3)
			}

			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Spacer(c)
				later := "稍后再说"
				switch {
				case u.busy:
					later = "后台下载"
				case u.ready:
					later = "稍后重启"
				}
				if iconPill(c.Key("update-later"), iconSnooze, later, false).Clicked() {
					u.dialogOpen = false
					u.dismissed = !u.busy && !u.ready
				}
				label, icon := "下载并重启（回车）", iconUpdate
				switch {
				case u.busy:
					label = "正在更新"
				case u.ready:
					label, icon = "立即重启（回车）", iconRestart
				case u.err != "":
					label, icon = "重试（回车）", iconRefresh
				}
				ok := ui.ButtonBase(c.Key("update-install")).Size(44, 44).Radius(22).Shrink(0).Cursor(ui.CursorPointer).
					Label(label).Tooltip(label).Disabled(u.busy).Transition(hoverFade)
				bg := t.Accent
				switch {
				case u.busy:
					bg = t.Accent.Alpha(0.35)
				case ok.Pressed():
					bg = t.AccentPressed
				case ok.Hovered():
					bg = t.AccentHover
				}
				ok.Background(bg).TextColor(t.AccentText).Center().Children(func() {
					if u.busy {
						ui.Spinner(c).Size(18, 18)
						return
					}
					pressedIcon(c, ok, icon, 20)
				})
				if ok.Clicked() {
					a.updatePrimary()
				}
			})
		})
	})
}

// updatePrimary is the dialog's main button: install, or relaunch once
// installed.
func (a *App) updatePrimary() {
	if a.upd.ready {
		a.relaunchUpdated()
		return
	}
	a.installUpdate()
}

// updateSetting is 设置 › 关于's row for updates: check now, and whether
// the app checks by itself.
func (a *App) updateSetting(c *ui.Context) {
	u := &a.upd
	note := "启动时及每 6 小时检查一次"
	switch {
	case u.check == nil:
		note = "这个版本不能在应用内更新（开发版或由包管理器安装）"
	case u.checking:
		note = "正在检查…"
	case u.checkErr != "":
		note = u.checkErr
	case u.ready:
		note = "v" + u.found.Version + " 已下载好，重启后生效"
	case u.found != nil:
		note = "有新版本 v" + u.found.Version
	case u.latest:
		note = "已是最新版本"
	}
	settingRow(c, "about-update", "检查更新", note, func() {
		if u.check == nil {
			return
		}
		if u.found != nil && !u.checking {
			if iconPill(c.Key("about-update-open"), iconUpdate, "查看新版本", true).Clicked() {
				u.dialogOpen = true
			}
		} else if iconPill(c.Key("about-update-check"), iconRefresh, "检查更新", false).Clicked() {
			a.checkUpdate(true)
		}
		auto := u.auto
		ui.Switch(c.Key("about-update-auto"), &u.auto).Label("自动检查更新").Tooltip("自动检查更新")
		if u.auto != auto {
			a.savePrefs()
			if u.auto {
				a.checkUpdate(false)
			}
		}
	})
}

// releaseNotes is the notes' lines as points, without headings or bullets.
func releaseNotes(raw string) []string {
	var out []string
	for _, line := range strings.Split(raw, "\n") {
		s := strings.TrimSpace(line)
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		if s = strings.TrimSpace(strings.TrimLeft(s, "-*• ")); s != "" {
			out = append(out, s)
		}
	}
	return out
}
