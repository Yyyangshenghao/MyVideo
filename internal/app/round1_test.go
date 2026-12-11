package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"myvideo/internal/site"
	"myvideo/internal/vod"
)

func TestHumanErr(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{
		{fmt.Errorf("site: api.huya.com/x: HTTP 412"), "平台拒绝了这次访问（412）"},
		{fmt.Errorf("site: x: HTTP 404"), "内容不存在或已删除"},
		{fmt.Errorf("site: x: HTTP 503"), "平台服务暂时不可用（503）"},
		{fmt.Errorf("get: %w", context.DeadlineExceeded), "网络超时"},
		{&net.DNSError{Err: "no such host", Name: "api.huya.com"}, "连不上网络"},
		{fmt.Errorf("x: %w", vod.ErrLoginRequired), "需要登录"},
		{site.ErrOffline, "主播未开播"},
		{errors.New("bili: 该剧集受 DRM 版权保护，暂不支持播放"), "该剧集受 DRM 版权保护，暂不支持播放"},
		{errors.New("huya: login: 请先登录虎牙"), "请先登录虎牙"},
		{errors.New("unexpected thing happened"), "加载失败，稍后重试"},
	} {
		if got := humanErr(c.err); !strings.HasPrefix(got, c.want) {
			t.Errorf("humanErr(%v) = %q, want prefix %q", c.err, got, c.want)
		}
	}
	if humanErr(nil) != "" {
		t.Error("nil error has words")
	}
}

func TestReadJSONMovesBrokenAside(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte(`{"platform": "hu`), 0o600); err != nil {
		t.Fatal(err)
	}
	var pr prefs
	if readJSON(path, &pr) == nil {
		t.Fatal("broken file decoded")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("broken file left in place")
	}
	aside, _ := filepath.Glob(path + ".broken-*")
	if len(aside) != 1 {
		t.Errorf("moved aside as %v", aside)
	}
	if err := readJSON(filepath.Join(dir, "none.json"), &pr); err != nil {
		t.Errorf("missing file: %v", err)
	}
}

func TestWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history.json")
	for _, s := range []string{"[1]", "[1,2]"} {
		if err := writeFileAtomic(path, []byte(s)); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(path); string(b) != s {
			t.Errorf("read %q, want %q", b, s)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(left) > 0 {
		t.Errorf("temp files left: %v", left)
	}
}

func TestPrefsKeepSound(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	a := &App{prefsFile: path}
	a.platforms = []*platform{{id: "huya", name: "虎牙"}}
	a.applyPrefs(prefs{})
	a.rememberSound(true, 0.35)
	a.rememberSpeed(1.5)
	a.liveQuality["huya"] = "超清"
	a.saveTimer.Stop()
	a.savePrefs()

	b := &App{prefsFile: path}
	b.platforms = []*platform{{id: "huya", name: "虎牙"}}
	b.applyPrefs(loadPrefs(path))
	if b.volume() != 0.35 || !b.sound.Muted || b.speed() != 1.5 {
		t.Errorf("sound = %v %v %v", b.volume(), b.sound.Muted, b.speed())
	}
	if b.liveQualityFor("huya") != "超清" {
		t.Errorf("live quality = %q", b.liveQualityFor("huya"))
	}
	if (&App{}).volume() != 1 {
		t.Error("a fresh install is not at full volume")
	}
}

func TestPickLiveQuality(t *testing.T) {
	huya := []site.Quality{{Name: "蓝光10M"}, {Name: "蓝光4M"}, {Name: "超清"}, {Name: "流畅"}}
	bili := []site.Quality{{Name: "原画"}, {Name: "蓝光"}, {Name: "超清"}, {Name: "高清"}}
	for _, c := range []struct {
		qs         []site.Quality
		pref, want string
	}{
		{huya, "最高", "蓝光10M"},
		{huya, "蓝光", "蓝光10M"},
		{huya, "超清", "超清"},
		{huya, "流畅", "流畅"},
		{bili, "蓝光", "蓝光"},
		{bili, "超清", "超清"},
		{bili, "流畅", "高清"},
		{[]site.Quality{{Name: "原画"}}, "超清", "原画"},
	} {
		if got := pickLiveQuality(c.qs, c.pref); got != c.want {
			t.Errorf("pickLiveQuality(%v, %s) = %s, want %s", c.qs, c.pref, got, c.want)
		}
	}
}

func TestCount(t *testing.T) {
	for n, want := range map[int64]string{
		9999: "9999", 10000: "1万", 12345: "1.2万", 99990000: "9999万",
		99999999: "1亿", 123456789: "1.2亿", 2000000000: "20亿",
	} {
		if got := count(n); got != want {
			t.Errorf("count(%d) = %s, want %s", n, got, want)
		}
	}
}

func TestReconnectWait(t *testing.T) {
	want := []time.Duration{0, 0, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 30 * time.Second, 30 * time.Second}
	for i, w := range want {
		if got := reconnectWait(i + 1); got != w {
			t.Errorf("reconnectWait(%d) = %v, want %v", i+1, got, w)
		}
	}
}

func TestBackupRoundTrip(t *testing.T) {
	pr := prefs{Platform: "bilibili", Disabled: []string{"douyin"}, Autoplay: autoplayStop,
		Danmaku: danmakuPrefs{Block: []string{"剧透"}}, Special: []*specialFollow{{Platform: "huya", ID: "1", User: "a"}}}
	b, err := encodeBackup(pr)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeBackup(b)
	if err != nil || got.Platform != "bilibili" || got.Autoplay != autoplayStop || len(got.Special) != 1 || got.Danmaku.Block[0] != "剧透" {
		t.Fatalf("decoded %+v, %v", got, err)
	}
	if _, err := decodeBackup([]byte(`{"platform":"huya"}`)); err == nil {
		t.Error("a settings.json not exported taken for a backup")
	}
}

func TestOverlayOneAtATime(t *testing.T) {
	a := &App{}
	a.toggleOverlay(overlayFollows)
	a.toggleOverlay(overlayWindows) // ⇧⌘P over 关注: 关注 goes
	if !a.shows(overlayWindows) || a.shows(overlayFollows) {
		t.Fatalf("overlay %d", a.overlay)
	}
	a.closeOverlay(overlayFollows) // not showing: nothing changes
	if !a.shows(overlayWindows) {
		t.Fatal("closing what does not show closed another")
	}
	a.toggleOverlay(overlayWindows)
	if a.overlay != overlayNone {
		t.Fatalf("overlay %d", a.overlay)
	}
}
