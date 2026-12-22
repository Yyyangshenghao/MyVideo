package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A newer version shows as a button in the title bar, which opens its notes;
// 稍后再说 takes the button away until the next version.
func TestUpdateButtonAndDialog(t *testing.T) {
	a := &App{}
	a.upd.found = &release{Version: "9.9.9", Notes: "## 9.9.9\n\n- 应用内检查更新\n* 修复若干问题"}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Height(52).Children(func() { a.updateButton(c) })
		a.updateDialog(c)
	}, 900, 600)
	tt.Frame()
	if err := tt.Click("有新版本 v9.9.9"); err != nil {
		t.Fatalf("title bar button: %v", err)
	}
	tt.Frame()
	if !a.upd.dialogOpen || !tt.HasText("发现新版本 v9.9.9") || !tt.HasText("应用内检查更新") || !tt.HasText("修复若干问题") {
		t.Fatalf("dialog: open %v, texts %q", a.upd.dialogOpen, tt.Texts())
	}
	shotTo(t, tt, "update-dialog.png")
	if err := tt.Click("稍后再说"); err != nil {
		t.Fatalf("later: %v", err)
	}
	tt.Frame()
	if a.upd.dialogOpen || !a.upd.dismissed {
		t.Fatalf("later: open %v, dismissed %v", a.upd.dialogOpen, a.upd.dismissed)
	}
	if _, ok := tt.Find("有新版本 v9.9.9"); ok {
		t.Fatal("dismissed version still in the title bar")
	}

}

// 自动检查更新 is on unless settings.json turns it off.
func TestAutoUpdatePref(t *testing.T) {
	a := &App{platforms: []*platform{{id: "huya", name: "虎牙"}}}
	a.applyPrefs(prefs{})
	if !a.upd.auto || a.currentPrefs().NoUpdate {
		t.Fatal("auto update should default on")
	}
	a.applyPrefs(prefs{NoUpdate: true})
	if a.upd.auto || !a.currentPrefs().NoUpdate {
		t.Fatal("auto update off did not round-trip")
	}
}

func TestReleaseNotes(t *testing.T) {
	got := releaseNotes("## 0.3.0\n\n- 一\n  * 二\n\n• 三\n")
	if len(got) != 3 || got[0] != "一" || got[1] != "二" || got[2] != "三" {
		t.Fatalf("got %q", got)
	}
}

// The latest release is newer only past the version running, and links
// this platform's installer, else the release's page.
func TestLatestRelease(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"tag_name":"v0.3.0","body":"- 新功能","html_url":"https://github.com/o/r/releases/tag/v0.3.0","assets":[
			{"name":"myvideo-0.3.0-windows-amd64-portable.zip","browser_download_url":"https://github.com/o/r/releases/download/v0.3.0/myvideo-0.3.0-windows-amd64-portable.zip"},
			{"name":"myvideo-setup-0.3.0-amd64.exe","browser_download_url":"https://github.com/o/r/releases/download/v0.3.0/myvideo-setup-0.3.0-amd64.exe"},
			{"name":"myvideo-setup-0.3.0-arm64.exe","browser_download_url":"https://github.com/o/r/releases/download/v0.3.0/myvideo-setup-0.3.0-arm64.exe"},
			{"name":"myvideo-0.3.0-arm64.dmg","browser_download_url":"https://github.com/o/r/releases/download/v0.3.0/myvideo-0.3.0-arm64.dmg"},
			{"name":"myvideo-0.3.0-amd64.dmg","browser_download_url":"https://github.com/o/r/releases/download/v0.3.0/myvideo-0.3.0-amd64.dmg"}]}`))
	}))
	defer srv.Close()
	ctx := context.Background()
	for _, tc := range []struct{ current, goos, goarch, url string }{
		{"0.2.2", "windows", "amd64", "https://github.com/o/r/releases/download/v0.3.0/myvideo-setup-0.3.0-amd64.exe"},
		{"0.2.2", "darwin", "arm64", "https://github.com/o/r/releases/download/v0.3.0/myvideo-0.3.0-arm64.dmg"},
		{"0.2.2", "linux", "amd64", "https://github.com/o/r/releases/tag/v0.3.0"},
		{"0.2.2", "darwin", "amd64", "https://github.com/o/r/releases/download/v0.3.0/myvideo-0.3.0-amd64.dmg"},
		{"0.2.2", "windows", "arm64", "https://github.com/o/r/releases/download/v0.3.0/myvideo-setup-0.3.0-arm64.exe"},
		{"0.2.2", "linux", "arm64", "https://github.com/o/r/releases/tag/v0.3.0"},
		{"0.2.2", "windows", "386", "https://github.com/o/r/releases/tag/v0.3.0"},
		{"0.3.0", "windows", "amd64", ""},
		{"0.10.0", "windows", "amd64", ""},
	} {
		r, err := latestRelease(ctx, srv.Client(), srv.URL, tc.current, tc.goos, tc.goarch, false)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		if r != nil {
			got = r.URL
			if r.Version != "0.3.0" || r.Notes != "- 新功能" {
				t.Errorf("%+v", r)
			}
		}
		if got != tc.url {
			t.Errorf("%s on %s/%s: %q, want %q", tc.current, tc.goos, tc.goarch, got, tc.url)
		}
	}
}

func TestNewerVersion(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"0.2.3", "0.2.2", true}, {"0.10.0", "0.9.9", true}, {"1.0", "0.9.9", true},
		{"0.2.2", "0.2.2", false}, {"0.2.1", "0.2.2", false}, {"0.3.0-beta", "0.2.2", true},
		{"", "0.2.2", false}, {"x", "0.2.2", false},
	} {
		if got := newerVersion(tc.a, tc.b); got != tc.want {
			t.Errorf("newerVersion(%q, %q) = %v", tc.a, tc.b, got)
		}
	}
}

// A portable copy is offered the portable zip, not the installer.
func TestLatestReleasePortable(t *testing.T) {
	const url = "https://github.com/o/r/releases/download/v0.3.0/"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"tag_name":"v0.3.0","html_url":"https://github.com/o/r/releases/tag/v0.3.0","assets":[
			{"name":"myvideo-setup-0.3.0-arm64.exe","browser_download_url":"` + url + `myvideo-setup-0.3.0-arm64.exe"},
			{"name":"myvideo-0.3.0-windows-arm64-portable.zip","browser_download_url":"` + url + `myvideo-0.3.0-windows-arm64-portable.zip"}]}`))
	}))
	defer srv.Close()
	r, err := latestRelease(context.Background(), srv.Client(), srv.URL, "0.2.10", "windows", "arm64", true)
	if err != nil {
		t.Fatal(err)
	}
	if want := url + "myvideo-0.3.0-windows-arm64-portable.zip"; r == nil || r.URL != want {
		t.Errorf("got %+v, want %s", r, want)
	}
}
