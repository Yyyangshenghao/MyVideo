package devtools

import (
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// alerts collects a monitor's alerts.
func alerts() (chan Alert, func(Alert)) {
	ch := make(chan Alert, 32)
	return ch, func(a Alert) { ch <- a }
}

func waitAlert(t *testing.T, ch chan Alert, kind string) Alert {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case a := <-ch:
			if a.Kind == kind {
				return a
			}
		case <-timeout:
			t.Fatalf("no %s alert", kind)
		}
	}
}

func TestProcessMemory(t *testing.T) {
	res, foot := processMemory()
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip("no reader here")
	}
	if res < 1<<20 || res > 64<<30 {
		t.Fatalf("resident %d bytes", res)
	}
	if runtime.GOOS == "darwin" && foot == 0 {
		t.Error("no footprint on macOS")
	}
	if runtime.GOOS == "windows" {
		return
	}
	// ps reads the resident size its own way: within a factor of two.
	out, err := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(os.Getpid())).Output()
	if err != nil {
		t.Skip("no ps")
	}
	kb, err := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		t.Skip("ps said", string(out))
	}
	if ps := kb << 10; res > ps*2 || res < ps/2 {
		t.Errorf("resident %d, ps says %d", res, ps)
	}
	if cpu := processCPU(); cpu <= 0 {
		t.Errorf("cpu %v", cpu)
	}
}

const profile = `goroutine profile: total 7
3 @ 0x1 0x2 0x3
#	0x1	runtime.gopark+0x10	/go/src/runtime/proc.go:400
#	0x2	myvideo/internal/app.(*playerWindow).startChat.func1+0x22	/src/app/livedanmaku.go:150
#	0x3	runtime.goexit+0x4	/go/src/runtime/asm.s:1

2 @ 0x1 0x4
#	0x1	runtime.gopark+0x10	/go/src/runtime/proc.go:400
#	0x4	net/http.(*persistConn).readLoop+0x99	/go/src/net/http/transport.go:2300

1 @ 0x1 0x5
#	0x1	runtime.gopark+0x10	/go/src/runtime/proc.go:400
#	0x5	time.Sleep+0x1	/go/src/runtime/time.go:300

1 @ 0x1 0x5
#	0x1	runtime.gopark+0x10	/go/src/runtime/proc.go:400
#	0x5	time.Sleep+0x1	/go/src/runtime/time.go:300
`

func TestParseStacks(t *testing.T) {
	gs := parseStacks([]byte(profile))
	if len(gs) != 3 {
		t.Fatalf("%d groups: %v", len(gs), gs)
	}
	var own, benignN, sleep int
	for _, g := range gs {
		switch {
		case g.own():
			own = g.n
			if g.top() != "myvideo/internal/app.(*playerWindow).startChat.func1" {
				t.Errorf("top %s", g.top())
			}
			if g.frames[0] != "runtime.gopark /go/src/runtime/proc.go:400" {
				t.Errorf("frame %q", g.frames[0])
			}
		case g.benign():
			benignN = g.n
		default:
			sleep = g.n
		}
	}
	if own != 3 || benignN != 2 || sleep != 2 { // the same stack twice adds up
		t.Errorf("own %d benign %d sleep %d", own, benignN, sleep)
	}

	before := parseStacks([]byte(strings.Replace(profile, "3 @", "1 @", 1)))
	o, other, b := growth(before, gs)
	if len(o) != 1 || o[0].more != 2 || len(other) != 0 || b != 0 {
		t.Errorf("growth own %v other %v benign %d", o, other, b)
	}
	o, other, b = growth(map[string]stackGroup{}, gs)
	if len(o) != 1 || len(other) != 1 || other[0].more != 2 || b != 2 {
		t.Errorf("from nothing: own %v other %v benign %d", o, other, b)
	}
}

func TestLeakCheck(t *testing.T) {
	old := leakWait
	leakWait = 20 * time.Millisecond
	defer func() { leakWait = old }()
	ch, notify := alerts()
	m := Start(Options{Dir: t.TempDir(), Idle: "窗口", Pprof: "-", Notify: notify})
	defer m.Stop()
	m.takeBaseline()

	m.Add("窗口", 1)
	m.Add("播放器", 1)
	quit := make(chan struct{})
	for range 2 {
		go func() { <-quit }() // a goroutine of the app's own code that never ends
	}
	m.Add("窗口", -1)
	a := waitAlert(t, ch, "泄漏")
	if !strings.Contains(a.Text, "播放器 还剩 1 个（应为 0）") || !strings.Contains(a.Text, "比基线多了") || !strings.Contains(a.Text, "TestLeakCheck.func") {
		t.Errorf("alert %q", a.Text)
	}
	b, err := os.ReadFile(a.File)
	if err != nil || !strings.Contains(string(b), "myvideo/internal/devtools.TestLeakCheck.func") {
		t.Errorf("report %s: %v\n%s", a.File, err, b)
	}

	// Let go of, and expected: the check passes.
	close(quit)
	time.Sleep(50 * time.Millisecond)
	m.opt.Expected = func() map[string]int { return map[string]int{"播放器": 1} }
	m.checkLeaks(false)
	if st := m.State(); !strings.HasPrefix(st.CheckNote, "正常") {
		t.Errorf("note %q", st.CheckNote)
	}
}

func TestReopenedBeforeCheck(t *testing.T) {
	old := leakWait
	leakWait = 50 * time.Millisecond
	defer func() { leakWait = old }()
	ch, notify := alerts()
	m := Start(Options{Dir: t.TempDir(), Idle: "窗口", Pprof: "-", Notify: notify})
	defer m.Stop()
	m.takeBaseline()
	m.Add("窗口", 1)
	m.Add("播放器", 1)
	m.Add("窗口", -1)
	m.Add("窗口", 1) // opened again: no check
	time.Sleep(150 * time.Millisecond)
	select {
	case a := <-ch:
		t.Errorf("alert %+v", a)
	default:
	}
}

func TestNegativeCount(t *testing.T) {
	ch, notify := alerts()
	m := Start(Options{Pprof: "-", Notify: notify})
	defer m.Stop()
	m.Add("播放器", -1)
	if a := waitAlert(t, ch, "计数"); !strings.Contains(a.Text, "「播放器」的计数成了 -1") {
		t.Errorf("alert %q", a.Text)
	}
	m.Add("播放器", -1) // said once
	select {
	case a := <-ch:
		if a.Kind == "计数" {
			t.Errorf("said again: %q", a.Text)
		}
	case <-time.After(50 * time.Millisecond):
	}
}

func TestWatchdog(t *testing.T) {
	old := warmup
	warmup = 0
	defer func() { warmup = old }()
	ch, notify := alerts()
	var calls atomic.Int32
	m := Start(Options{Dir: t.TempDir(), Pprof: "-", Notify: notify, OnMain: func(fn func()) {
		if calls.Add(1) == 2 {
			time.Sleep(400 * time.Millisecond) // the main thread held up
		}
		fn()
	}})
	defer m.Stop()
	a := waitAlert(t, ch, "卡顿")
	if !strings.HasPrefix(a.Text, "主线程卡住 4") || a.Severe {
		t.Errorf("alert %+v", a)
	}
	b, err := os.ReadFile(a.File)
	if err != nil || !strings.Contains(string(b), "TestWatchdog") {
		t.Errorf("stacks %s: %v", a.File, err)
	}
	if st := m.State(); st.Lag <= 0 {
		t.Errorf("lag %v", st.Lag)
	}
}

func TestSampleAndState(t *testing.T) {
	m := newMonitor(Options{Pprof: "-"}) // its sampler is the test
	now := time.Now()
	m.sample(now)
	m.Frame("主窗口")
	m.Frame("主窗口")
	m.sample(now.Add(time.Second))
	st := m.State()
	if len(st.Samples) < 2 {
		t.Fatalf("%d samples", len(st.Samples))
	}
	s := st.Samples[len(st.Samples)-1]
	if s.Heap == 0 || s.Goroutines == 0 || s.Memory() == 0 && runtime.GOOS == "darwin" {
		t.Errorf("sample %+v", s)
	}
	if st.FPS["主窗口"] <= 0 {
		t.Errorf("fps %v", st.FPS)
	}
	st.Counts["x"] = 1 // a copy
	if m.State().Counts["x"] != 0 {
		t.Error("state shares the monitor's map")
	}
}

func TestPprof(t *testing.T) {
	m := Start(Options{Pprof: "127.0.0.1:0"})
	defer m.Stop()
	addr := m.State().Pprof
	if !strings.HasPrefix(addr, "127.0.0.1:") {
		t.Fatalf("addr %q", addr)
	}
	c := &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 5 * time.Second}
	resp, err := c.Get("http://" + addr + "/debug/pprof/goroutine?debug=1")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || !strings.Contains(string(b), "goroutine profile:") {
		t.Errorf("%d %.200s", resp.StatusCode, b)
	}
}
