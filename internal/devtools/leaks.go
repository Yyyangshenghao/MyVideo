package devtools

import (
	"bufio"
	"bytes"
	"fmt"
	"runtime"
	"runtime/pprof"
	"slices"
	"strconv"
	"strings"
	"time"
)

// leakWait is how long after nothing plays any more the check runs: what
// closing let go of has been let go by then. Tests shorten it.
var leakWait = 5 * time.Second

// What a check counts as a leak: goroutines of the app's own code, or more
// than leakGoroutines others; Go's heap over the baseline's by more than
// leakHeap and half the baseline's.
const (
	leakGoroutines = 5
	leakHeap       = 64 << 20
)

// baseline is a Baseline with the goroutines' stacks.
type baseline struct {
	Baseline
	stacks map[string]stackGroup
}

// stackGroup is the goroutines sharing one stack.
type stackGroup struct {
	n      int
	frames []string // "func file:line", the innermost first
}

// benign are the frames of goroutines that come and go by themselves:
// HTTP connections kept for the next request, closed when idle a while.
var benign = []string{
	"net/http.(*persistConn).readLoop",
	"net/http.(*persistConn).writeLoop",
	"net/http.(*http2ClientConn).readLoop",
	"net/http.(*http2clientConnReadLoop).run",
	"golang.org/x/net/http2.(*ClientConn).readLoop",
	"golang.org/x/net/http2.(*clientConnReadLoop).run",
}

func (g stackGroup) benign() bool {
	for _, f := range g.frames {
		for _, b := range benign {
			if strings.HasPrefix(f, b+" ") {
				return true
			}
		}
	}
	return false
}

// monitor reports whether g is the monitor's own: its sampler, its watch,
// the check itself.
func (g stackGroup) monitor() bool {
	for _, f := range g.frames {
		if strings.HasPrefix(f, "myvideo/internal/devtools.(*Monitor)") {
			return true
		}
	}
	return false
}

// own reports whether the app's code is on g's stack.
func (g stackGroup) own() bool {
	for _, f := range g.frames {
		if strings.HasPrefix(f, "myvideo/") {
			return true
		}
	}
	return false
}

// top is the innermost frame of the app's code on g's stack, else the
// outermost: what started the goroutine.
func (g stackGroup) top() string {
	for _, f := range g.frames {
		if strings.HasPrefix(f, "myvideo/") {
			return strings.Fields(f)[0]
		}
	}
	if len(g.frames) == 0 {
		return "?"
	}
	return strings.Fields(g.frames[len(g.frames)-1])[0]
}

// goroutineStacks are the goroutines now, by stack.
func goroutineStacks() map[string]stackGroup {
	var b bytes.Buffer
	pprof.Lookup("goroutine").WriteTo(&b, 1)
	return parseStacks(b.Bytes())
}

// parseStacks reads a goroutine profile of debug=1: groups of
//
//	3 @ 0x1 0x2
//	#	0x1	pkg.fn+0x10	/path/file.go:12
//
// apart by blank lines.
func parseStacks(p []byte) map[string]stackGroup {
	out := map[string]stackGroup{}
	var cur *stackGroup
	end := func() {
		if cur != nil && len(cur.frames) > 0 {
			k := strings.Join(cur.frames, "\n")
			g := out[k]
			g.n += cur.n
			g.frames = cur.frames
			out[k] = g
		}
		cur = nil
	}
	sc := bufio.NewScanner(bytes.NewReader(p))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.TrimSpace(line) == "":
			end()
		case strings.HasPrefix(line, "#"):
			if cur == nil {
				continue
			}
			f := strings.Fields(line) // #, address, fn+offset, file:line
			if len(f) < 4 {
				continue
			}
			fn := f[2]
			if i := strings.LastIndex(fn, "+0x"); i > 0 {
				fn = fn[:i]
			}
			cur.frames = append(cur.frames, fn+" "+f[3])
		default:
			if n, _, ok := strings.Cut(line, " @ "); ok {
				end()
				if v, err := strconv.Atoi(n); err == nil {
					cur = &stackGroup{n: v}
				}
			}
		}
	}
	end()
	return out
}

// grown is how a group grew from before to now.
type grown struct {
	stackGroup
	more int
}

// growth is the groups of now with more goroutines than before: the
// app's own and the others, the most first, and the benign ones' count.
func growth(before, now map[string]stackGroup) (own, other []grown, benignN int) {
	for k, g := range now {
		d := g.n - before[k].n
		if d <= 0 {
			continue
		}
		switch {
		case g.monitor():
		case g.benign():
			benignN += d
		case g.own():
			own = append(own, grown{g, d})
		default:
			other = append(other, grown{g, d})
		}
	}
	most := func(a, b grown) int { return b.more - a.more }
	slices.SortFunc(own, most)
	slices.SortFunc(other, most)
	return
}

// settle collects the garbage, twice so that what finalizers let go of
// goes too, and returns Go's heap after it.
func settle() uint64 {
	runtime.GC()
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return ms.HeapAlloc
}

// takeBaseline makes now the baseline leak checks compare with.
func (m *Monitor) takeBaseline() {
	heap := settle()
	stacks := goroutineStacks()
	n := 0
	for _, g := range stacks {
		n += g.n
	}
	m.mu.Lock()
	m.base = &baseline{Baseline{At: time.Now(), Goroutines: n, Heap: heap}, stacks}
	m.mu.Unlock()
	m.changed()
}

// SetBaseline makes now the baseline, on a goroutine of its own.
func (m *Monitor) SetBaseline() { go m.takeBaseline() }

// CheckLeaks checks now, on a goroutine of its own, what stays alive
// against the baseline.
func (m *Monitor) CheckLeaks() { go m.checkLeaks(false) }

// idleChanged follows the Idle count: at zero the check is due a while
// later, unless something opens again by then.
func (m *Monitor) idleChanged(n int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.idleTimer != nil {
		m.idleTimer.Stop()
		m.idleTimer = nil
	}
	if n == 0 {
		m.idleTimer = time.AfterFunc(leakWait, func() { m.checkLeaks(true) })
	}
}

// checkLeaks compares what is alive with what should be, and the
// goroutines and heap with the baseline's. auto tells that the last of
// Idle closed, rather than the panel asking.
func (m *Monitor) checkLeaks(auto bool) {
	var expected map[string]int
	if m.opt.Expected != nil {
		expected = m.opt.Expected()
	}
	m.mu.Lock()
	if auto && m.counts[m.opt.Idle] > 0 { // opened again meanwhile
		m.mu.Unlock()
		return
	}
	var left []string
	for _, name := range m.names {
		if name == m.opt.Idle {
			continue
		}
		if n, want := m.counts[name], expected[name]; n > want {
			left = append(left, fmt.Sprintf("%s 还剩 %d 个（应为 %d）", name, n, want))
		}
	}
	base := m.base
	m.mu.Unlock()

	heap := settle()
	stacks := goroutineStacks()
	total := 0
	for _, g := range stacks {
		total += g.n
	}
	if base == nil { // the first time nothing plays: it is the baseline
		m.mu.Lock()
		m.base = &baseline{Baseline{At: time.Now(), Goroutines: total, Heap: heap}, stacks}
		m.mu.Unlock()
		base = m.base
		if len(left) == 0 {
			m.noteCheck("没有基线，这次的状态记为基线")
			return
		}
	}
	own, other, benignN := growth(base.stacks, stacks)
	otherN := 0
	for _, g := range other {
		otherN += g.more
	}
	var found []string
	found = append(found, left...)
	if len(own) > 0 || otherN > leakGoroutines {
		n := otherN
		var tops []string
		for _, g := range own {
			n += g.more
			if len(tops) < 2 {
				tops = append(tops, g.top())
			}
		}
		for _, g := range other {
			if len(tops) < 2 {
				tops = append(tops, g.top())
			}
		}
		found = append(found, fmt.Sprintf("比基线多了 %d 个 goroutine（%s 等）", n, strings.Join(tops, "、")))
	}
	heapGrew := heap > base.Heap+max(leakHeap, base.Heap/2)
	if heapGrew {
		found = append(found, "Go 堆比基线多 "+mb(heap-base.Heap))
	}
	if len(found) == 0 {
		note := fmt.Sprintf("正常：goroutine %d（基线 %d），Go 堆 %s", total, base.Goroutines, mb(heap))
		if benignN > 0 {
			note += fmt.Sprintf("，另有 %d 个空闲 HTTP 连接的 goroutine，会自己回收", benignN)
		}
		m.noteCheck(note)
		if total < base.Goroutines { // a lower point: the next check compares with it
			m.takeBaseline()
		}
		return
	}

	var r strings.Builder
	fmt.Fprintf(&r, "MyVideo 开发监控：泄漏检查 %s\n", time.Now().Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&r, "基线：%s，goroutine %d，Go 堆 %s\n", base.At.Format("15:04:05"), base.Goroutines, mb(base.Heap))
	fmt.Fprintf(&r, "现在：goroutine %d，Go 堆 %s\n\n", total, mb(heap))
	for _, s := range found {
		fmt.Fprintf(&r, "- %s\n", s)
	}
	section := func(title string, gs []grown) {
		if len(gs) == 0 {
			return
		}
		fmt.Fprintf(&r, "\n%s\n", title)
		for _, g := range gs {
			fmt.Fprintf(&r, "\n+%d（现在 %d）\n", g.more, g.n)
			for _, f := range g.frames {
				fmt.Fprintf(&r, "    %s\n", f)
			}
		}
	}
	section("多出来的 goroutine，有 MyVideo 自己的代码：", own)
	section("多出来的其他 goroutine：", other)
	if benignN > 0 {
		fmt.Fprintf(&r, "\n另有 %d 个空闲 HTTP 连接的 goroutine（net/http），空闲一阵后自己回收，不算泄漏。\n", benignN)
	}
	if heapGrew {
		if p, err := m.writeHeap(); err == nil {
			fmt.Fprintf(&r, "\n堆快照：%s\n看谁占着：go tool pprof -sample_index=inuse_space -top %s\n", p, p)
		}
	}
	file := ""
	if f, err := m.create("leak", ".txt"); err == nil {
		f.WriteString(r.String())
		f.Close()
		file = f.Name()
	}
	what := "关掉播放窗口后"
	if !auto {
		what = "检查"
	}
	m.noteCheck("有问题：" + strings.Join(found, "；"))
	m.alert(Alert{Kind: "泄漏", Severe: true, Text: what + "：" + strings.Join(found, "；"), File: file})
}

func (m *Monitor) noteCheck(note string) {
	m.mu.Lock()
	m.checked, m.checkNote = time.Now(), note
	m.mu.Unlock()
	m.changed()
}
