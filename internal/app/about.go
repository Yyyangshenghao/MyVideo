package app

// 设置 › 关于: the version, what a report needs (诊断信息, the logs), the
// picture cache, and the settings backed up to a file and back.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	netimage "myvideo/internal/pics"
)

var iconInfo = chromeIcon(`<circle cx="12" cy="12" r="8.5"/><path d="M12 11v5.5M12 7.8v.4"/>`)

// backup is the file 导出设置 writes and 导入设置 reads: settings.json's
// prefs under a mark, so that another JSON file is not taken for one.
type backup struct {
	App     string    `json:"app"` // "MyVideo"
	Version string    `json:"version,omitempty"`
	At      time.Time `json:"at"`
	Prefs   prefs     `json:"settings"`
}

const backupMark = "MyVideo"

// encodeBackup is pr as a backup file.
func encodeBackup(pr prefs) ([]byte, error) {
	return json.MarshalIndent(backup{App: backupMark, Version: appVersion(), At: time.Now(), Prefs: pr}, "", "  ")
}

// decodeBackup is the prefs of a backup file.
func decodeBackup(b []byte) (prefs, error) {
	var bk backup
	d := json.NewDecoder(bytes.NewReader(b))
	if err := d.Decode(&bk); err != nil || bk.App != backupMark {
		return prefs{}, errors.New("这不是 MyVideo 导出的设置文件")
	}
	return bk.Prefs, nil
}

// importPrefs makes pr the app's settings, as if it had started with them.
func (a *App) importPrefs(pr prefs) {
	for _, p := range a.platforms {
		p.off = false
	}
	a.applyPrefs(pr)
	a.applyTheme()
	for _, p := range a.shownPlatforms() {
		a.wake(p)
	}
	a.registerHotkeys()
	a.economize()
	a.syncTray()
	a.savePrefs()
}

// importOver is importPrefs, keeping the settings it replaces for 撤销导入.
func (a *App) importOver(pr prefs) {
	var was prefs // a copy: the app's maps change with pr
	if b, err := json.Marshal(a.currentPrefs()); err == nil && json.Unmarshal(b, &was) == nil {
		a.importedOver = &was
	}
	a.importPrefs(pr)
}

// undoImport puts back the settings an import replaced.
func (a *App) undoImport() {
	was := a.importedOver
	if was == nil {
		return
	}
	a.importedOver = nil
	a.importPrefs(*was)
}

func (a *App) exportSettings() {
	b, err := encodeBackup(a.currentPrefs())
	if err != nil {
		a.toast("导出失败：" + humanErr(err))
		return
	}
	name := "MyVideo 设置 " + time.Now().Format("2006-01-02") + ".json"
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.win, Title: "导出设置", DefaultPath: name,
			Filters: []mygo.FileFilter{{Name: "MyVideo 设置", Extensions: []string{"json"}}}})
		if err == nil && path != "" {
			err = os.WriteFile(path, b, 0o600)
		}
		a.win.Update(func() {
			switch {
			case err != nil:
				a.toast("导出失败：" + humanErr(err))
			case path != "":
				a.toast("设置已导出到 " + filepath.Base(path))
			}
		})
	}()
}

func (a *App) importSettings() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "导入设置",
			Filters: []mygo.FileFilter{{Name: "MyVideo 设置", Extensions: []string{"json"}}}})
		if err != nil || len(paths) == 0 {
			if err != nil {
				a.win.Update(func() { a.toast("导入失败：" + humanErr(err)) })
			}
			return
		}
		b, err := os.ReadFile(paths[0])
		var pr prefs
		if err == nil {
			pr, err = decodeBackup(b)
		}
		a.win.Update(func() {
			if err != nil {
				a.toast("导入失败：" + humanErr(err))
				return
			}
			a.importOver(pr)
			a.toast("设置已导入")
		})
	}()
}

// aboutSection is 关于 in 设置.
func (a *App) aboutSection(c *ui.Context) {
	settingRow(c, "about-version", "MyVideo "+appVersion(), "虎牙、哔哩哔哩、抖音的直播与视频", func() {})
	a.updateSetting(c)
	settingRow(c, "about-diag", "诊断信息", "版本、系统、最近日志和上次闪退，反馈问题时附上", func() {
		if iconPill(c.Key("about-diag-copy"), iconCopy, "复制诊断信息", false).Clicked() {
			mygo.Clipboard.WriteText(a.diagnostics())
			a.toast("诊断信息已复制")
		}
		if dir := logDir(); dir != "" {
			if iconPill(c.Key("about-logs"), iconFolder, "打开日志文件夹", false).Clicked() {
				_ = mygo.Shell.OpenPath(dir)
			}
		}
	})
	settingRow(c, "about-cache", "图片缓存", "封面、头像存在本机，最多 256 MB；清空后会重新下载", func() {
		if iconPill(c.Key("about-cache-clear"), iconTrash, "清空图片缓存", false).Clicked() {
			netimage.Clear()
			a.toast("图片缓存已清空")
		}
	})
	settingRow(c, "about-backup", "设置备份", "平台、快捷键、播放、弹幕和特别关注；导入会替换现在的设置，关闭设置前可以撤销", func() {
		if a.importedOver != nil && iconPill(c.Key("about-import-undo"), iconUndo, "撤销导入", true).Clicked() {
			a.undoImport()
			a.toast("已恢复导入前的设置")
		}
		if iconPill(c.Key("about-export"), iconExport, "导出设置", false).Clicked() {
			a.exportSettings()
		}
		if iconPill(c.Key("about-import"), iconImport, "导入设置", false).Clicked() {
			a.importSettings()
		}
	})
	if dir := dataDir(""); dir != "" {
		settingRow(c, "about-data", "数据文件夹", fmt.Sprintf("登录状态、设置和观看记录：%s", redactLog(dir)), func() {
			if iconPill(c.Key("about-data-open"), iconFolder, "打开数据文件夹", false).Clicked() {
				_ = mygo.Shell.OpenPath(dir)
			}
		})
	}
}

var (
	iconCopy   = chromeIcon(`<rect x="8.5" y="8.5" width="11" height="11" rx="2"/><path d="M15.5 8.5V6.5a2 2 0 0 0-2-2h-7a2 2 0 0 0-2 2v7a2 2 0 0 0 2 2h2"/>`)
	iconFolder = chromeIcon(`<path d="M4 7.5a2 2 0 0 1 2-2h3.5l2 2H18a2 2 0 0 1 2 2V17a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2z"/>`)
	iconTrash  = chromeIcon(`<path d="M5 7h14M10 7V5h4v2M7 7l1 12h8l1-12"/>`)
	iconExport = chromeIcon(`<path d="M12 15V4M8 8l4-4 4 4M5 14v4a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2v-4"/>`)
	iconImport = chromeIcon(`<path d="M12 4v11M8 11l4 4 4-4M5 14v4a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2v-4"/>`)
)
