package devtools

import (
	"encoding/binary"
	"os"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// proc_pid_rusage of libSystem, with RUSAGE_INFO_V2: its rusage_info_v2
// holds, after a 16-byte UUID, uint64s of which the 7th is the resident
// size and the 8th the physical footprint, what Activity Monitor shows as
// the process's memory.
const (
	rusageInfoV2    = 2
	residentOffset  = 16 + 6*8
	footprintOffset = 16 + 7*8
)

var (
	rusageOnce   sync.Once
	procPidUsage func(pid int32, flavor int32, buf unsafe.Pointer) int32
)

func processMemory() (resident, footprint uint64) {
	rusageOnce.Do(func() {
		lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		purego.RegisterLibFunc(&procPidUsage, lib, "proc_pid_rusage")
	})
	if procPidUsage == nil {
		return 0, 0
	}
	var buf [512]byte // more than any rusage_info flavor's
	if procPidUsage(int32(os.Getpid()), rusageInfoV2, unsafe.Pointer(&buf[0])) != 0 {
		return 0, 0
	}
	return binary.LittleEndian.Uint64(buf[residentOffset:]), binary.LittleEndian.Uint64(buf[footprintOffset:])
}

func processCPU() time.Duration {
	var ru syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &ru) != nil {
		return 0
	}
	return time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
}
