package devtools

import (
	"fmt"
	"runtime"
	"time"
)

// Sample is the process as it was at one moment.
type Sample struct {
	At         time.Time
	Heap       uint64        // Go's heap: the bytes of its objects
	GoSys      uint64        // what the Go runtime took from the system
	Resident   uint64        // the process's resident memory (RSS, the working set)
	Footprint  uint64        // what the system counts as its memory: macOS's physical footprint, Windows' private bytes; 0 elsewhere
	Goroutines int           //
	CPU        float64       // percent of one core since the sample before
	GCs        uint32        // collections since the sample before
	GCPause    time.Duration // the longest of their pauses
	Lag        time.Duration // the longest wait for the main thread since the sample before
}

// Memory is s's memory as the system counts it, the footprint when known.
func (s Sample) Memory() uint64 {
	if s.Footprint > 0 {
		return s.Footprint
	}
	return s.Resident
}

// When an idle process counts as busy, and how long before it is said.
const (
	hotCPU     = 25.0 // percent of a core
	hotSamples = 15
)

// When the memory is said to be high, and when it is no longer.
const (
	memHigh = 1536 << 20
	memLow  = 1200 << 20
)

// baselineAfter is how long after the start the first baseline is taken,
// once nothing plays: the first pages and covers have loaded by then.
const baselineAfter = 20 * time.Second

func (m *Monitor) sampleLoop() {
	t := time.NewTicker(sampleEvery)
	defer t.Stop()
	m.sample(time.Now())
	for {
		select {
		case <-m.stop:
			return
		case now := <-t.C:
			m.sample(now)
		}
	}
}

func (m *Monitor) sample(now time.Time) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	res, foot := processMemory()
	cpu := processCPU()
	s := Sample{At: now, Heap: ms.HeapAlloc, GoSys: ms.Sys, Resident: res, Footprint: foot, Goroutines: runtime.NumGoroutine()}
	if !m.lastAt.IsZero() {
		if dt := now.Sub(m.lastAt); dt > 0 {
			s.CPU = float64(cpu-m.lastCPU) / float64(dt) * 100
		}
		if ms.NumGC > m.lastGC {
			s.GCs = ms.NumGC - m.lastGC
			for i := uint32(0); i < min(s.GCs, 256); i++ {
				s.GCPause = max(s.GCPause, time.Duration(ms.PauseNs[(ms.NumGC-1-i)%256]))
			}
		}
	}
	dt := now.Sub(m.lastAt)
	m.lastAt, m.lastCPU, m.lastGC = now, cpu, ms.NumGC

	m.mu.Lock()
	s.Lag, m.lagMax = m.lagMax, 0
	for k, n := range m.frames {
		if dt > 0 && dt < time.Minute {
			m.fps[k] = float64(n) / dt.Seconds()
		}
		m.frames[k] = 0
	}
	m.samples = append(m.samples, s)
	if n := len(m.samples) - history; n > 0 {
		m.samples = append(m.samples[:0], m.samples[n:]...)
	}
	idle := m.idleLocked()
	needBase := m.base == nil && idle && now.Sub(m.start) >= baselineAfter
	m.mu.Unlock()

	// A busy CPU while nothing plays is most often a view drawn again and
	// again for nothing.
	if idle && s.CPU >= hotCPU {
		m.hotFor++
	} else {
		m.hotFor = 0
		if s.CPU < hotCPU/2 {
			m.hotSaid = false
		}
	}
	if m.hotFor >= hotSamples && !m.hotSaid {
		m.hotSaid = true
		m.alert(Alert{Kind: "CPU", Severe: true,
			Text: fmt.Sprintf("没在播放，CPU 却持续 %d 秒在 %.0f%% 以上：多半是界面在不停重绘，看「每秒帧数」", hotSamples, hotCPU)})
	}
	if mem := s.Memory(); mem >= memHigh && !m.bigSaid {
		m.bigSaid = true
		m.alert(Alert{Kind: "内存", Severe: true, Text: "进程内存超过 " + mb(mem) + "，可以写一份堆快照看看是谁"})
	} else if mem < memLow {
		m.bigSaid = false
	}
	if needBase {
		m.takeBaseline()
	}
	m.changed()
}

// idleLocked reports whether nothing should be playing, and nothing
// counted is alive: m.mu is held.
func (m *Monitor) idleLocked() bool {
	for _, n := range m.counts {
		if n > 0 {
			return false
		}
	}
	return true
}
