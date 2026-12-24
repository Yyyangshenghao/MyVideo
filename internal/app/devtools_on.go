//go:build !mygo_noinspector

package app

// The development monitor (internal/devtools) and its panel, in the builds
// without the mygo_noinspector tag: mygo dev, go run, mygo build -debug.
// ⇧⌘M (Ctrl+Shift+M) opens and closes the panel, a window of its own.
// MYVIDEO_DEVTOOLS=off leaves the monitor off; =open opens the panel at
// the start. Release builds have devtools_off.go instead.

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"myvideo/internal/devtools"
)

var dev struct {
	m         *devtools.Monitor
	win       atomic.Pointer[mygo.Window] // the panel, while open
	pinned    bool                        // the panel stays on top
	lastToast time.Time
}

// devToastEvery is how often at most an alert interrupts in the browser.
const devToastEvery = 8 * time.Second

// startDev starts the monitor, before any window it counts opens.
func (a *App) startDev() {
	mode := os.Getenv("MYVIDEO_DEVTOOLS")
	if mode == "off" {
		return
	}
	dir := ""
	if d := logDir(); d != "" {
		dir = filepath.Join(d, "dev")
	}
	dev.m = devtools.Start(devtools.Options{
		Dir:  dir,
		Idle: devWindows,
		Expected: func() (m map[string]int) {
			mygo.RunOnMain(func() { m = a.devExpected() })
			return m
		},
		OnMain: mygo.RunOnMain,
		Active: mygo.App.IsActive,
		Notify: func(al devtools.Alert) {
			if al.Severe && a.win != nil {
				a.win.Update(func() { a.devToast(al) })
			}
		},
		Changed: func() {
			if w := dev.win.Load(); w != nil && !w.IsDestroyed() {
				w.Update(func() {})
			}
		},
	})
	log.Printf("devtools: %s 打开开发监控（报告在 %s）", cmdName("⇧M"), dir)
	if mode == "open" {
		a.toggleDevPanel()
	}
}

func devAdd(name string, delta int) {
	if dev.m != nil {
		dev.m.Add(name, delta)
	}
}

func devFrame(kind string) {
	if dev.m != nil {
		dev.m.Frame(kind)
	}
}

// devKeys are the panel's keys, in every window of the app: once a window.
func (a *App) devKeys(c *ui.Context) {
	c.OnWindowShortcut(ui.Cmd|ui.Shift, ui.KeyM, a.toggleDevPanel)
}

// devExpected is what may stay alive with no player window: the browser's
// swipe page's player, and those it opened ahead.
func (a *App) devExpected() map[string]int {
	m := map[string]int{}
	for _, st := range a.vods {
		sw := st.swipe
		if sw == nil {
			continue
		}
		if sw.first != nil { // opened before its page shows (openFirsts)
			sw.first.devCount(m)
		}
		if sw.vw == nil {
			continue
		}
		if p := sw.vw.player; p != nil && !p.closed {
			m[devPlayers]++
			if p.layer != nil {
				m[devLayers]++
			}
		}
		if q := sw.vw.swipe; q != nil {
			q.devCount(m)
		}
	}
	return m
}

// devCount adds the players q opened ahead to m.
func (q *swipeQueue) devCount(m map[string]int) {
	for _, r := range q.ready {
		if r.pl != nil && !r.pl.closed {
			m[devPlayers]++
			if r.pl.layer != nil { // made ahead (readyVideo.opened)
				m[devLayers]++
			}
		}
	}
}

// devToast shows a severe alert at the bottom of the browser, now and then.
func (a *App) devToast(al devtools.Alert) {
	if time.Since(dev.lastToast) < devToastEvery {
		return
	}
	dev.lastToast = time.Now()
	a.toast("开发监控 · " + al.Kind + "：" + al.Text + "（" + cmdName("⇧M") + " 查看）")
}

// toggleDevPanel opens the panel, or closes it.
func (a *App) toggleDevPanel() {
	if dev.m == nil {
		a.toast("开发监控已被 MYVIDEO_DEVTOOLS=off 关掉")
		return
	}
	if w := dev.win.Load(); w != nil && !w.IsDestroyed() {
		w.Close()
		return
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:           "MyVideo 开发监控",
		BackgroundColor: themeBackground(),
		Width:           560,
		Height:          820,
		MinWidth:        420,
		MinHeight:       420,
		StateKey:        "devtools",
		AlwaysOnTop:     dev.pinned,
		Content:         ui.View(a.devView),
	})
	w.OnClosed(func() { dev.win.CompareAndSwap(w, nil) })
	dev.win.Store(w)
}

// devView is the panel.
func (a *App) devView(c *ui.Context) {
	c.SetTheme(appTheme)
	a.devKeys(c)
	t := c.Theme()
	st := dev.m.State()
	var cur devtools.Sample
	if n := len(st.Samples); n > 0 {
		cur = st.Samples[n-1]
	}
	ui.Scroll(c.Key("dev")).Fill().Padding(16, 20, 24).Gap(20).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "开发监控").FontSize(17).FontWeight(700)
			ui.Text(c, "release 构建里没有").FontSize(12).TextColor(t.TextMuted)
			ui.Spacer(c)
			if iconPill(c.Key("dev-pin"), iconPin, map[bool]string{false: "置顶", true: "取消置顶"}[dev.pinned], dev.pinned).Clicked() {
				dev.pinned = !dev.pinned
				if w := dev.win.Load(); w != nil {
					w.SetAlwaysOnTop(dev.pinned)
				}
			}
			if st.Dir != "" && iconPill(c.Key("dev-dir"), iconFolder, "打开报告文件夹", false).Clicked() {
				_ = os.MkdirAll(st.Dir, 0o755)
				_ = mygo.Shell.OpenPath(st.Dir)
			}
			if st.Pprof != "" && iconPill(c.Key("dev-pprof"), iconGlobe, "在浏览器打开 pprof（"+st.Pprof+"）", false).Clicked() {
				_ = mygo.Shell.OpenExternal("http://" + st.Pprof + "/debug/pprof/")
			}
		})

		minute := st.Samples[max(0, len(st.Samples)-60):]
		var lagMax, pauseMax time.Duration
		var gcs uint32
		for _, s := range minute {
			lagMax, pauseMax, gcs = max(lagMax, s.Lag), max(pauseMax, s.GCPause), gcs+s.GCs
		}
		ui.Row(c.Key("dev-stats")).Wrap().Gap(8).Children(func() {
			devStat(c, "进程内存", devMB(cur.Memory()), "常驻 "+devMB(cur.Resident))
			devStat(c, "Go 堆", devMB(cur.Heap), "Go 占用 "+devMB(cur.GoSys))
			devStat(c, "goroutine", fmt.Sprint(cur.Goroutines), "")
			devStat(c, "CPU", fmt.Sprintf("%.0f%%", cur.CPU), "一个核为 100%")
			devStat(c, "主线程延迟", devMS(st.Lag), "一分钟内最长 "+devMS(lagMax))
			devStat(c, "GC", fmt.Sprintf("%d 次/分", gcs), "最长停顿 "+devMS(pauseMax))
		})

		series := func(f func(devtools.Sample) float64) []float64 {
			out := make([]float64, len(st.Samples))
			for i, s := range st.Samples {
				out[i] = f(s)
			}
			return out
		}
		mem := series(func(s devtools.Sample) float64 { return float64(s.Memory()) / (1 << 20) })
		heap := series(func(s devtools.Sample) float64 { return float64(s.Heap) / (1 << 20) })
		devChart(c, "dev-mem", "进程内存 / Go 堆（MB，5 分钟）", [][]float64{mem, heap}, 64, 0)
		devChart(c, "dev-gor", "goroutine", [][]float64{series(func(s devtools.Sample) float64 { return float64(s.Goroutines) })}, 20, 0)
		devChart(c, "dev-cpu", "CPU（%）", [][]float64{series(func(s devtools.Sample) float64 { return s.CPU })}, 50, 0)
		devChart(c, "dev-lag", "主线程延迟（ms，红线 250）", [][]float64{series(func(s devtools.Sample) float64 { return float64(s.Lag) / float64(time.Millisecond) })}, 300, 250)

		devSection(c, "活着的对象", "最后一个播放窗口关掉 5 秒后，除了刷视频页自己的，其余都该是 0", func() {
			if len(st.Names) == 0 {
				ui.Text(c, "还没有打开过播放窗口").FontSize(13).TextColor(t.TextMuted)
			}
			for _, name := range st.Names {
				devLine(c, "dev-count-"+name, name, fmt.Sprint(st.Counts[name]))
			}
			kinds := make([]string, 0, len(st.FPS))
			for k := range st.FPS {
				kinds = append(kinds, k)
			}
			slices.Sort(kinds)
			for _, k := range kinds {
				devLine(c, "dev-fps-"+k, k+" 每秒帧数", fmt.Sprintf("%.0f", st.FPS[k]))
			}
		})

		devSection(c, "泄漏检查", "关窗后比基线多出来的 goroutine 和堆", func() {
			base := "还没有基线：开着播放窗口时不取"
			if b := st.Baseline; b != nil {
				base = fmt.Sprintf("%s，goroutine %d，Go 堆 %s", b.At.Format("15:04:05"), b.Goroutines, devMB(b.Heap))
			}
			devLine(c, "dev-base", "基线", base)
			last := "还没检查过"
			if !st.Checked.IsZero() {
				last = st.Checked.Format("15:04:05") + " " + st.CheckNote
			}
			devLine(c, "dev-check", "上次", last)
			ui.Row(c).Gap(8).Children(func() {
				if iconPill(c.Key("dev-check-now"), iconShield, "现在检查", true).Clicked() {
					dev.m.CheckLeaks()
				}
				if iconPill(c.Key("dev-base-now"), iconConfirm, "把现在设为基线", false).Clicked() {
					dev.m.SetBaseline()
				}
			})
		})

		devSection(c, "工具", "快照写进报告文件夹，用 go tool pprof 打开", func() {
			ui.Row(c).Gap(8).Children(func() {
				if iconPill(c.Key("dev-gc"), iconTrash, "立即 GC", false).Clicked() {
					dev.m.GC()
				}
				if iconPill(c.Key("dev-heap"), iconCamera, "写堆快照", false).Clicked() {
					dev.m.WriteHeap()
				}
				label := "CPU 采样 10 秒"
				if st.Profiling {
					label = "CPU 采样中…"
				}
				if iconPill(c.Key("dev-cpu-prof"), iconSpeed, label, st.Profiling).Clicked() && !st.Profiling {
					dev.m.ProfileCPU(10 * time.Second)
				}
				if iconPill(c.Key("dev-stacks"), iconExport, "写全部 goroutine 栈", false).Clicked() {
					dev.m.WriteGoroutines()
				}
			})
		})

		devSection(c, "告警", "卡顿、泄漏、空闲时 CPU 高、内存过高，以及快照结果", func() {
			if len(st.Alerts) == 0 {
				ui.Text(c, "暂时没有").FontSize(13).TextColor(t.TextMuted)
			}
			for i, al := range st.Alerts {
				devAlert(c, fmt.Sprintf("dev-alert-%d-%d", i, al.At.UnixNano()), al)
			}
		})
	})
}

func devMB(n uint64) string { return fmt.Sprintf("%.0f MB", float64(n)/(1<<20)) }

func devMS(d time.Duration) string { return fmt.Sprintf("%d ms", d.Milliseconds()) }

// devStat is a figure of the panel's first row.
func devStat(c *ui.Context, name, value, note string) {
	t := c.Theme()
	ui.Column(c.Key("dev-stat-"+name)).Width(160).Grow(1).Gap(2).Padding(10, 12).Radius(10).Background(t.Surface).Children(func() {
		ui.Text(c, name).FontSize(12).TextColor(t.TextMuted)
		ui.Text(c, value).FontSize(20).FontWeight(700).FontFeatures("tnum").SingleLine()
		if note != "" {
			ui.Text(c, note).FontSize(11).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
		}
	})
}

// devChart draws lines, the first in ink and the next muted, over the last
// five minutes, scaled to their peak but at least floor; limit, if not 0,
// is a red line.
func devChart(c *ui.Context, key, title string, lines [][]float64, floor, limit float64) {
	t := c.Theme()
	peak := floor
	for _, l := range lines {
		for _, v := range l {
			peak = max(peak, v)
		}
	}
	peak *= 1.1
	last := 0.0
	if len(lines) > 0 && len(lines[0]) > 0 {
		last = lines[0][len(lines[0])-1]
	}
	ui.Column(c.Key(key)).Gap(6).Children(func() {
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, title).FontSize(12).TextColor(t.TextMuted)
			ui.Spacer(c)
			ui.Text(c, fmt.Sprintf("现在 %.0f · 峰值 %.0f", last, peak/1.1)).FontSize(12).TextColor(t.TextMuted).FontFeatures("tnum")
		})
		colors := []ui.Color{t.Text, t.TextMuted}
		ui.Box(c).Height(64).Radius(8).Background(t.Surface).Draw(func(p *ui.Painter, r ui.Rect) {
			y := func(v float64) float32 { return r.Y + r.H - 4 - float32(v/peak)*(r.H-8) }
			if limit > 0 && limit < peak {
				p.Line(r.X+4, y(limit), r.X+r.W-4, y(limit), 1, t.Danger.Alpha(0.6))
			}
			for i, l := range lines {
				if len(l) < 2 {
					continue
				}
				step := (r.W - 8) / float32(300-1)
				x0 := r.X + r.W - 4 - step*float32(len(l)-1)
				pts := make([][2]float32, len(l))
				for j, v := range l {
					pts[j] = [2]float32{x0 + step*float32(j), y(v)}
				}
				p.StrokePolyline(pts, 1.5, colors[min(i, len(colors)-1)])
			}
		})
	})
}

// devSection is a titled part of the panel.
func devSection(c *ui.Context, title, note string, body func()) {
	t := c.Theme()
	ui.Column(c.Key("dev-sec-" + title)).Gap(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Baseline).Children(func() {
			ui.Text(c, title).FontSize(15).FontWeight(700)
			ui.Text(c, note).FontSize(12).TextColor(t.TextMuted).Shrink(1).MaxLines(2)
		})
		body()
	})
}

// devLine is a name and its value, a row of a section.
func devLine(c *ui.Context, key, name, value string) {
	t := c.Theme()
	ui.Row(c.Key(key)).Gap(12).Children(func() {
		ui.Text(c, name).FontSize(13).TextColor(t.TextMuted).Width(140).Shrink(0)
		ui.Text(c, value).FontSize(13).FontFeatures("tnum").Grow(1).Shrink(1)
	})
}

// devAlert is an alert's row: a click opens the report written for it.
func devAlert(c *ui.Context, key string, al devtools.Alert) {
	t := c.Theme()
	row := ui.Row(c.Key(key)).Gap(10).Padding(8, 10).Radius(8).AlignItems(ui.Start)
	if al.File != "" {
		row.Cursor(ui.CursorPointer).Label("打开报告 " + filepath.Base(al.File)).Tooltip(filepath.Base(al.File))
		if row.Hovered() {
			row.Background(t.SurfaceHover)
		}
		if row.Clicked() {
			_ = mygo.Shell.OpenPath(al.File)
		}
	}
	kind := t.TextMuted
	if al.Severe {
		kind = t.Danger
	}
	row.Children(func() {
		ui.Text(c, al.At.Format("15:04:05")).FontSize(12).TextColor(t.TextMuted).FontFeatures("tnum").Shrink(0)
		ui.Text(c, al.Kind).FontSize(12).FontWeight(700).TextColor(kind).Shrink(0)
		ui.Text(c, al.Text).FontSize(13).Grow(1).Shrink(1)
		if al.File != "" {
			ui.Icon(c, iconOpenPage).Size(16, 16).TextColor(t.TextMuted).Shrink(0)
		}
	})
}
