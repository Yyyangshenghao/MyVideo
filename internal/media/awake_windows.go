package media

import (
	"log"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// setDisplayAwake sets or clears a display-required power request, which
// unlike SetThreadExecutionState belongs to no thread.
var (
	powerOnce    sync.Once
	powerRequest windows.Handle

	kernel32          = windows.NewLazySystemDLL("kernel32.dll")
	procPowerCreate   = kernel32.NewProc("PowerCreateRequest")
	procPowerSet      = kernel32.NewProc("PowerSetRequest")
	procPowerClear    = kernel32.NewProc("PowerClearRequest")
	powerReasonString = windows.StringToUTF16Ptr("MyVideo is playing video")
)

// reasonContext is REASON_CONTEXT with POWER_REQUEST_CONTEXT_SIMPLE_STRING.
type reasonContext struct {
	version uint32
	flags   uint32
	reason  *uint16
}

const powerRequestDisplayRequired = 0

func powerInit() {
	ctx := reasonContext{flags: 1, reason: powerReasonString}
	h, _, err := procPowerCreate.Call(uintptr(unsafe.Pointer(&ctx)))
	if windows.Handle(h) == windows.InvalidHandle || h == 0 {
		log.Printf("media: keep display awake: %v", err)
		return
	}
	powerRequest = windows.Handle(h)
}

func setDisplayAwake(on bool) {
	powerOnce.Do(powerInit)
	if powerRequest == 0 {
		return
	}
	proc := procPowerClear
	if on {
		proc = procPowerSet
	}
	if r, _, err := proc.Call(uintptr(powerRequest), powerRequestDisplayRequired); r == 0 {
		log.Printf("media: keep display awake: %v", err)
	}
}
