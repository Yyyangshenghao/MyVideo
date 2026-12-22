package app

// MyVideo tells of a newer version and leaves installing it to the user:
// it reads the latest GitHub release at launch and every few hours, unless
// 设置 › 关于 turns that off, and when asked there; a newer version shows
// as a button in the title bar, which opens its notes, and 下载 hands the
// installer's link to the browser, which downloads it.
//
// The app never downloads nor runs an executable itself: an unsigned
// program that does (MyGo's self-update, in 0.2.2) is taken by Windows
// Defender for a trojan (Bearfoos.B!ml). A build of go build, which has no
// version, never checks.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	// updateEvery is how often the app checks again while it runs.
	updateEvery = 6 * time.Hour
	// releaseRepo is the GitHub repository whose releases are MyVideo's.
	releaseRepo = "Yyyangshenghao/MyVideo"
)

// release is a newer version, its notes, and where to get it: the
// installer of this platform, else the release's page.
type release struct {
	Version string
	Notes   string
	URL     string
}

// updates is where updating is at, on the main thread like the rest of App.
type updates struct {
	check      func(context.Context) (*release, error) // nil while the build has no version; a nil release when up to date
	auto       bool                                    // checking by itself (设置 › 关于)
	checking   bool
	latest     bool   // the last check found nothing newer
	checkErr   string // why the last check asked for in 设置 failed
	found      *release
	dialogOpen bool // the notes & download dialog is open
	dismissed  bool // 稍后 for the version found: the title bar leaves it out
}

var (
	iconUpdate  = svgIcon(`<path d="M12 4v11M7.5 10.5L12 15l4.5-4.5"/><path d="M5 19h14"/>`)
	iconSnooze  = svgIcon(`<circle cx="12" cy="12" r="8"/><path d="M12 8v4.5l3 2"/>`)
	iconRefresh = svgIcon(`<path d="M19.5 12a7.5 7.5 0 1 1-2.2-5.3L19.5 9"/><path d="M19.5 4.5V9H15"/>`)
)

// watchUpdates checks for a newer version now and every updateEvery, when
// the build has a version.
func (a *App) watchUpdates() {
	current := mygo.App.Version()
	if current == "" {
		return
	}
	a.upd.check = func(ctx context.Context) (*release, error) {
		return latestRelease(ctx, http.DefaultClient, "https://api.github.com/repos/"+releaseRepo+"/releases/latest", current, runtime.GOOS, runtime.GOARCH, portableDir != "")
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

// ghRelease is what latestRelease reads of GitHub's release.
type ghRelease struct {
	Tag    string `json:"tag_name"`
	Body   string `json:"body"`
	Page   string `json:"html_url"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

// latestRelease reads the release at api, and returns it when it is newer
// than current, with the download for goos/goarch, a portable copy's if so.
func latestRelease(ctx context.Context, client *http.Client, api, current, goos, goarch string, portable bool) (*release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, api, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub 返回 %s", resp.Status)
	}
	var gr ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&gr); err != nil {
		return nil, err
	}
	v := strings.TrimPrefix(gr.Tag, "v")
	if !newerVersion(v, current) {
		return nil, nil
	}
	r := &release{Version: v, Notes: strings.TrimSpace(gr.Body), URL: gr.Page}
	if want := installerName(v, goos, goarch, portable); want != "" {
		for _, as := range gr.Assets {
			if as.Name == want && as.URL != "" {
				r.URL = as.URL
			}
		}
	}
	return r, nil
}

// installerName is the file of version v that installs MyVideo on
// goos/goarch, as mygo build names it, or the zip a portable copy came in
// (scripts/package.sh); "" on Linux, whose user picks a package on the
// release's page.
func installerName(v, goos, goarch string, portable bool) string {
	switch goos {
	case "windows":
		if portable {
			return "myvideo-" + v + "-windows-" + goarch + "-portable.zip"
		}
		return "myvideo-setup-" + v + "-" + goarch + ".exe"
	case "darwin":
		return "myvideo-" + v + "-" + goarch + ".dmg"
	}
	return ""
}

// newerVersion reports whether version a comes after b, both as 1.2.3.
func newerVersion(a, b string) bool {
	pa, pb := versionParts(a), versionParts(b)
	if pa == nil || pb == nil {
		return false
	}
	for i := range max(len(pa), len(pb)) {
		x, y := 0, 0
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			return x > y
		}
	}
	return false
}

// versionParts is 1.2.3's numbers, leaving out a -suffix; nil when it is
// not a version.
func versionParts(v string) []int {
	v, _, _ = strings.Cut(strings.TrimPrefix(v, "v"), "-")
	var out []int
	for _, s := range strings.Split(v, ".") {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 {
			return nil
		}
		out = append(out, n)
	}
	return out
}

// checkUpdate asks whether there is a newer version. manual is 设置
// asking, which is told why it failed; the app's own check is quiet, the
// next one comes in updateEvery.
func (a *App) checkUpdate(manual bool) {
	u := &a.upd
	if u.check == nil || u.checking {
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
			default:
				prev := ""
				if u.found != nil {
					prev = u.found.Version
				}
				u.found, u.latest = r, false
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

// downloadUpdate hands the version found's installer to the browser.
func (a *App) downloadUpdate() {
	r := a.upd.found
	if r == nil {
		return
	}
	if err := mygo.Shell.OpenExternal(r.URL); err != nil {
		a.toast("没能打开浏览器：" + humanErr(err))
		return
	}
	a.upd.dialogOpen = false
	if strings.Contains(r.URL, "/releases/download/") {
		a.toast("正在浏览器中下载 v" + r.Version + "，" + updateHow(portableDir != "", "下载好后运行安装包完成更新", "下载好后退出 MyVideo，解压覆盖原文件夹"))
	} else {
		a.toast("已在浏览器中打开 v" + r.Version + " 的下载页")
	}
}

// updateHow says how to update: installed's, or, for a copy that is
// portable, portable's.
func updateHow(isPortable bool, installed, portable string) string {
	if isPortable {
		return portable
	}
	return installed
}

// updateButton sits in the title bar while a newer version waits: a
// download arrow with a dot. It opens the dialog.
func (a *App) updateButton(c *ui.Context) {
	u := &a.upd
	if u.found == nil || u.dismissed {
		return
	}
	t := c.Theme()
	ui.Box(c.Key("update-btn")).Size(34, 34).Shrink(0).Children(func() {
		if iconPill(c.Key("update"), iconUpdate, "有新版本 v"+u.found.Version, false).Clicked() {
			u.dialogOpen = !u.dialogOpen
		}
		ui.Box(c).Absolute().Top(1).Right(1).Size(8, 8).Radius(4).Background(t.Accent).Border(1.5, t.Background)
	})
}

// updateDialog shows the version found, its notes, and download / later.
func (a *App) updateDialog(c *ui.Context) {
	u := &a.upd
	if !u.dialogOpen || u.found == nil {
		u.dialogOpen = false
		return
	}
	t := c.Theme()
	r := u.found
	ui.DialogBase(c.Key("update-dialog"), &u.dialogOpen, func(back, panel ui.Element) {
		if panel.OverlayShortcut(0, ui.KeyEnter) {
			a.downloadUpdate()
		}
		back.Background(ui.RGBA(0, 0, 0, 0.62))
		panel.Width(400).Gap(16).Padding(20).Radius(16).Background(sidePanelBg).Border(1, ui.RGBA(255, 255, 255, 0.06)).
			Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.5)).Label("发现新版本")
		panel.Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Start).Children(func() {
				ui.Column(c).Grow(1).Gap(4).Children(func() {
					ui.Text(c, "发现新版本 v"+r.Version).FontSize(17).FontWeight(700)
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
			ui.Text(c, updateHow(portableDir != "", "安装包会在浏览器中下载，运行它即可覆盖安装，设置和登录都会保留。",
				"便携版 zip 会在浏览器中下载，退出 MyVideo 后解压覆盖原文件夹，data 里的设置和登录都会保留。")).FontSize(12).TextColor(t.TextMuted)

			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Spacer(c)
				if iconPill(c.Key("update-later"), iconSnooze, "稍后再说", false).Clicked() {
					u.dialogOpen = false
					u.dismissed = true
				}
				label := "下载新版本（回车）"
				ok := ui.ButtonBase(c.Key("update-download")).Size(44, 44).Radius(22).Shrink(0).Cursor(ui.CursorPointer).
					Label(label).Tooltip(label).Transition(hoverFade)
				bg := t.Accent
				switch {
				case ok.Pressed():
					bg = t.AccentPressed
				case ok.Hovered():
					bg = t.AccentHover
				}
				ok.Background(bg).TextColor(t.AccentText).Center().Children(func() {
					pressedIcon(c, ok, iconUpdate, 20)
				})
				if ok.Clicked() {
					a.downloadUpdate()
				}
			})
		})
	})
}

// updateSetting is 设置 › 关于's row for updates: check now, and whether
// the app checks by itself.
func (a *App) updateSetting(c *ui.Context) {
	u := &a.upd
	note := "启动时及每 6 小时检查一次"
	switch {
	case u.check == nil:
		note = "开发版不检查更新"
	case u.checking:
		note = "正在检查…"
	case u.checkErr != "":
		note = u.checkErr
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
