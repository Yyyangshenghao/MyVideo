package devtools

import (
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/pprof"
	"runtime"
	rpprof "runtime/pprof"
	"time"
)

// defaultPprof is where pprof serves, when free.
const defaultPprof = "127.0.0.1:6060"

// servePprof serves net/http/pprof at addr, on the loopback only, from a
// mux of its own.
func (m *Monitor) servePprof(addr string) {
	if addr == "" {
		addr = defaultPprof
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil && addr == defaultPprof {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		log.Printf("devtools: pprof: %v", err)
		return
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	m.pprofAddr = ln.Addr().String()
	log.Printf("devtools: pprof at http://%s/debug/pprof/", m.pprofAddr)
	go func() {
		srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
		go func() { <-m.stop; srv.Close() }()
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("devtools: pprof: %v", err)
		}
	}()
}

// writeHeap writes a heap profile, after a collection, and returns its path.
func (m *Monitor) writeHeap() (string, error) {
	runtime.GC()
	f, err := m.create("heap", ".pprof")
	if err != nil {
		return "", err
	}
	werr := rpprof.Lookup("heap").WriteTo(f, 0)
	if err := f.Close(); werr == nil {
		werr = err
	}
	return f.Name(), werr
}

// WriteHeap writes a heap profile on a goroutine of its own, and says
// where.
func (m *Monitor) WriteHeap() {
	go func() {
		p, err := m.writeHeap()
		if err != nil {
			m.alert(Alert{Kind: "快照", Text: "堆快照没写成：" + err.Error()})
			return
		}
		m.alert(Alert{Kind: "快照", Text: "堆快照已写。看谁占着：go tool pprof -http=: " + p, File: p})
	}()
}

// WriteGoroutines writes every goroutine's stack, and says where.
func (m *Monitor) WriteGoroutines() {
	go func() {
		p, err := m.writeStacks("goroutines", "按下「写 goroutine 栈」时全部 goroutine 的栈。")
		if err != nil {
			m.alert(Alert{Kind: "快照", Text: "goroutine 栈没写成：" + err.Error()})
			return
		}
		m.alert(Alert{Kind: "快照", Text: fmt.Sprintf("%d 个 goroutine 的栈已写", runtime.NumGoroutine()), File: p})
	}()
}

// ProfileCPU profiles the CPU for d, and says where it wrote it.
func (m *Monitor) ProfileCPU(d time.Duration) {
	m.mu.Lock()
	if m.profiling {
		m.mu.Unlock()
		return
	}
	m.profiling = true
	m.mu.Unlock()
	m.changed()
	go func() {
		defer func() {
			m.mu.Lock()
			m.profiling = false
			m.mu.Unlock()
			m.changed()
		}()
		f, err := m.create("cpu", ".pprof")
		if err != nil {
			m.alert(Alert{Kind: "快照", Text: "CPU 采样没开始：" + err.Error()})
			return
		}
		if err := rpprof.StartCPUProfile(f); err != nil { // one is running, as pprof's own
			f.Close()
			m.alert(Alert{Kind: "快照", Text: "CPU 采样没开始：" + err.Error()})
			return
		}
		select {
		case <-time.After(d):
		case <-m.stop:
		}
		rpprof.StopCPUProfile()
		f.Close()
		m.alert(Alert{Kind: "快照", Text: fmt.Sprintf("CPU 采样 %d 秒已写。看热点：go tool pprof -http=: %s", int(d/time.Second), f.Name()), File: f.Name()})
	}()
}

// GC collects the garbage now, and says how much went.
func (m *Monitor) GC() {
	go func() {
		var before runtime.MemStats
		runtime.ReadMemStats(&before)
		after := settle()
		freed := uint64(0)
		if before.HeapAlloc > after {
			freed = before.HeapAlloc - after
		}
		m.alert(Alert{Kind: "快照", Text: fmt.Sprintf("GC 完成：Go 堆 %s → %s（回收 %s）", mb(before.HeapAlloc), mb(after), mb(freed))})
	}()
}
