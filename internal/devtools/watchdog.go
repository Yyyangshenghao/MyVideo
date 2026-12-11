package devtools

import (
	"fmt"
	"runtime"
	"sync"
	"time"
)

// The main thread's watch: it is asked to run nothing every pingEvery, and
// a wait over stallAfter is a stall, whose goroutines' stacks are written
// as it goes on, at most once every dumpEvery.
const (
	pingEvery   = 200 * time.Millisecond
	stallAfter  = 250 * time.Millisecond
	severeStall = 500 * time.Millisecond
	dumpEvery   = 10 * time.Second
)

// warmup is the start, the app making its windows, which is not watched.
// Tests shorten it.
var warmup = 3 * time.Second

func (m *Monitor) watchMain() {
	var (
		mu       sync.Mutex
		lastDump time.Time
		active   = true
	)
	for !m.stopped() {
		began := time.Now()
		wasActive := active && began.Sub(m.start) >= warmup
		var file string
		stall := time.AfterFunc(stallAfter, func() {
			// The main thread is held up now: what it does is in its stack.
			mu.Lock()
			defer mu.Unlock()
			if !wasActive || time.Since(lastDump) < dumpEvery {
				return
			}
			lastDump = time.Now()
			if p, err := m.writeStacks("stall", fmt.Sprintf("主线程超过 %v 没有响应时，全部 goroutine 的栈。主线程上跑的通常是 goroutine 1。", stallAfter)); err == nil {
				file = p
			}
		})
		var nowActive bool
		m.opt.OnMain(func() { nowActive = m.opt.Active == nil || m.opt.Active() })
		lag := time.Since(began)
		stall.Stop()
		mu.Lock()
		f := file
		mu.Unlock()

		m.mu.Lock()
		m.lagMax, m.lagLast = max(m.lagMax, lag), lag
		m.mu.Unlock()
		if lag >= stallAfter && wasActive {
			text := fmt.Sprintf("主线程卡住 %d ms", lag.Milliseconds())
			if f == "" {
				text += "（栈 10 秒内已写过一份，这次没写）"
			}
			m.alert(Alert{Kind: "卡顿", Text: text, File: f, Severe: lag >= severeStall})
		}
		active = nowActive

		select {
		case <-m.stop:
			return
		case <-time.After(pingEvery):
		}
	}
}

// writeStacks writes every goroutine's stack, under a line saying why, to
// a report named kind, and returns its path.
func (m *Monitor) writeStacks(kind, why string) (string, error) {
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) || len(buf) >= 64<<20 {
			buf = buf[:n]
			break
		}
		buf = make([]byte, len(buf)*2)
	}
	f, err := m.create(kind, ".txt")
	if err != nil {
		return "", err
	}
	fmt.Fprintf(f, "%s\n%s\n\n", why, time.Now().Format("2006-01-02 15:04:05.000"))
	_, werr := f.Write(buf)
	if err := f.Close(); werr == nil {
		werr = err
	}
	return f.Name(), werr
}
