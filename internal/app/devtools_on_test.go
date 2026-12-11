//go:build !mygo_noinspector

package app

import (
	"image/png"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/devtools"
)

// TestDevPanel draws the panel with what the monitor counts and found.
// MYVIDEO_SHOT=<file.png> writes it, after a few seconds of samples.
func TestDevPanel(t *testing.T) {
	dev.m = devtools.Start(devtools.Options{Dir: t.TempDir(), Idle: devWindows, Pprof: "-"})
	defer func() { dev.m.Stop(); dev.m = nil }()
	devAdd(devWindows, 1)
	devAdd(devPlayers, 1)
	devAdd(devChats, 1)
	devAdd("测试", -1) // an alert: a count gone below zero
	devFrame("主窗口")
	shot := os.Getenv("MYVIDEO_SHOT")
	if shot != "" {
		dev.m.GC()
		time.Sleep(4 * time.Second)
	}
	a := &App{}
	tt := ui.NewTester(a.devView, 560, 1500)
	tt.Frame()
	for _, s := range []string{"开发监控", "进程内存", "goroutine", "主线程延迟", devPlayers, devChats, "泄漏检查", "「测试」的计数成了 -1：关掉的比打开的多，开关钩子没配对"} {
		if !tt.HasText(s) {
			t.Errorf("no %q in the panel: %v", s, tt.Texts())
		}
	}
	if shot != "" {
		f, err := os.Create(shot)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
}
