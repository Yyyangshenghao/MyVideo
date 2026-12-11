// Package devtools watches a development build for what makes it slow or
// heavy: its memory, goroutines and garbage collection over time, the main
// thread held up, and what stays alive once nothing should be playing.
//
// Release builds leave it out. mygo build adds the mygo_noinspector tag,
// and only internal/app's devtools_on.go, built without it, imports this
// package; devtools_off.go stands in with hooks that do nothing.
//
// It is plain Go: the app lends it what it needs of the UI (Options), so
// that it can be tested without a window.
package devtools

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Options are what the app lends the monitor.
type Options struct {
	// Dir is where reports go: stacks, profiles, leak checks.
	Dir string
	// Idle names the count that, at zero, means nothing should play: as
	// it comes to zero, the monitor checks what stays alive.
	Idle string
	// Expected is how many of each count may stay alive while Idle is
	// zero, as a player the browser itself shows. It is called on the
	// monitor's goroutines; nil expects none.
	Expected func() map[string]int
	// OnMain runs fn on the main thread and waits for it: how long it
	// waits is how long the main thread was held up. Nil watches nothing.
	OnMain func(fn func())
	// Active reports, called through OnMain, whether the app is in front:
	// a hidden app's main thread may be throttled by the system, so that
	// its waits are not counted.
	Active func() bool
	// Notify is told each alert as it is raised, on any goroutine.
	Notify func(Alert)
	// Changed is called, on any goroutine, as what the panel shows changes.
	Changed func()
	// Pprof is the address net/http/pprof serves at: "" for
	// 127.0.0.1:6060 (or any free port when taken), "-" for none.
	Pprof string
}

// Alert is something the monitor found.
type Alert struct {
	At     time.Time
	Kind   string // 卡顿, 泄漏, CPU, 内存, 计数, 快照
	Text   string
	File   string // the report written for it, if any
	Severe bool   // worth interrupting for, rather than a result asked for
}

// The monitor's sizes and limits.
const (
	sampleEvery = time.Second
	history     = 300 // samples kept: five minutes
	maxAlerts   = 100
)

// Monitor is the running monitor.
type Monitor struct {
	opt   Options
	start time.Time
	stop  chan struct{}

	mu        sync.Mutex
	counts    map[string]int
	names     []string // the counts', in the order they were first given
	negative  map[string]bool
	frames    map[string]int     // frames since the last sample, by window kind
	fps       map[string]float64 // as of the last sample
	samples   []Sample
	alerts    []Alert
	lagMax    time.Duration // the longest wait for the main thread since the last sample
	lagLast   time.Duration
	base      *baseline
	checked   time.Time
	checkNote string
	idleTimer *time.Timer
	pprofAddr string
	profiling bool

	// The sampler's own, read and written only by it.
	lastAt  time.Time
	lastCPU time.Duration
	lastGC  uint32
	hotFor  int  // samples in a row with the CPU busy while idle
	hotSaid bool // that it was said, until it calms down
	bigSaid bool // that the memory went over memHigh, until it goes under memLow
}

// Start starts watching, and returns the monitor.
func Start(o Options) *Monitor {
	m := newMonitor(o)
	if o.Pprof != "-" {
		m.servePprof(o.Pprof)
	}
	go m.sampleLoop()
	if o.OnMain != nil {
		go m.watchMain()
	}
	return m
}

// newMonitor is a monitor that does not watch yet.
func newMonitor(o Options) *Monitor {
	return &Monitor{
		opt: o, start: time.Now(), stop: make(chan struct{}),
		counts: map[string]int{}, negative: map[string]bool{}, frames: map[string]int{}, fps: map[string]float64{},
	}
}

// Stop stops the monitor's goroutines.
func (m *Monitor) Stop() {
	select {
	case <-m.stop:
	default:
		close(m.stop)
	}
}

func (m *Monitor) stopped() bool {
	select {
	case <-m.stop:
		return true
	default:
		return false
	}
}

// Add changes the count of name, a kind of object alive, by delta: +1 as
// one is made, -1 as it goes.
func (m *Monitor) Add(name string, delta int) {
	m.mu.Lock()
	if _, ok := m.counts[name]; !ok {
		m.names = append(m.names, name)
	}
	m.counts[name] += delta
	n := m.counts[name]
	neg := n < 0 && !m.negative[name]
	if neg {
		m.negative[name] = true
	}
	m.mu.Unlock()
	if neg {
		m.alert(Alert{Kind: "计数", Severe: true,
			Text: fmt.Sprintf("「%s」的计数成了 %d：关掉的比打开的多，开关钩子没配对", name, n)})
	}
	if name == m.opt.Idle {
		m.idleChanged(n)
	}
	m.changed()
}

// Frame counts a frame of a window of kind, for the frames a second.
func (m *Monitor) Frame(kind string) {
	m.mu.Lock()
	m.frames[kind]++
	m.mu.Unlock()
}

// State is what the panel shows: a copy, the monitor's own going on.
type State struct {
	Samples   []Sample // the oldest first
	Names     []string
	Counts    map[string]int
	FPS       map[string]float64
	Alerts    []Alert // the latest first
	Lag       time.Duration
	Baseline  *Baseline
	Checked   time.Time // the last leak check
	CheckNote string    // what it found
	Pprof     string    // where pprof serves, "" if nowhere
	Dir       string
	Profiling bool // a CPU profile is being taken
}

// Baseline is what a leak check compares with.
type Baseline struct {
	At         time.Time
	Goroutines int
	Heap       uint64
}

// State is the monitor as it is now.
func (m *Monitor) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := State{
		Samples: append([]Sample(nil), m.samples...), Names: append([]string(nil), m.names...),
		Counts: make(map[string]int, len(m.counts)), FPS: make(map[string]float64, len(m.fps)),
		Lag: m.lagLast, Checked: m.checked, CheckNote: m.checkNote, Pprof: m.pprofAddr, Dir: m.opt.Dir, Profiling: m.profiling,
	}
	for k, v := range m.counts {
		s.Counts[k] = v
	}
	for k, v := range m.fps {
		s.FPS[k] = v
	}
	for i := len(m.alerts) - 1; i >= 0; i-- {
		s.Alerts = append(s.Alerts, m.alerts[i])
	}
	if m.base != nil {
		b := m.base.Baseline
		s.Baseline = &b
	}
	return s
}

// alert keeps a and tells the app.
func (m *Monitor) alert(a Alert) {
	if a.At.IsZero() {
		a.At = time.Now()
	}
	m.mu.Lock()
	m.alerts = append(m.alerts, a)
	if n := len(m.alerts) - maxAlerts; n > 0 {
		m.alerts = append(m.alerts[:0], m.alerts[n:]...)
	}
	m.mu.Unlock()
	if a.File != "" {
		log.Printf("devtools: %s：%s（%s）", a.Kind, a.Text, a.File)
	} else {
		log.Printf("devtools: %s：%s", a.Kind, a.Text)
	}
	if m.opt.Notify != nil {
		m.opt.Notify(a)
	}
	m.changed()
}

func (m *Monitor) changed() {
	if m.opt.Changed != nil {
		m.opt.Changed()
	}
}

// create makes a report file named kind-<time><ext> in the monitor's
// folder.
func (m *Monitor) create(kind, ext string) (*os.File, error) {
	dir := m.opt.Dir
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "myvideo-dev")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	name := fmt.Sprintf("%s-%s%s", kind, time.Now().Format("20060102-150405.000"), ext)
	return os.Create(filepath.Join(dir, name))
}

// mb is n bytes in megabytes, as the panel and the alerts write them.
func mb(n uint64) string { return fmt.Sprintf("%.1f MB", float64(n)/(1<<20)) }
