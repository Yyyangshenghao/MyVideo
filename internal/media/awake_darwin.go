package media

import (
	"log"
	"sync"

	"github.com/ebitengine/purego"
)

// setDisplayAwake holds or lets go of an IOKit power assertion that keeps
// the display from sleeping on idle, as QuickTime Player does while it plays.
var (
	pmOnce    sync.Once
	pmCreate  func(typ, level uintptr, name uintptr, id *uint32) int32
	pmRelease func(id uint32) int32
	pmType    uintptr
	pmName    uintptr
	pmID      uint32
)

func pmInit() {
	iokit, err := purego.Dlopen("/System/Library/Frameworks/IOKit.framework/IOKit", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		log.Printf("media: keep display awake: %v", err)
		return
	}
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		log.Printf("media: keep display awake: %v", err)
		return
	}
	var cfString func(alloc uintptr, s string, enc uint32) uintptr
	purego.RegisterLibFunc(&cfString, cf, "CFStringCreateWithCString")
	purego.RegisterLibFunc(&pmCreate, iokit, "IOPMAssertionCreateWithName")
	purego.RegisterLibFunc(&pmRelease, iokit, "IOPMAssertionRelease")
	const utf8 = 0x08000100 // kCFStringEncodingUTF8
	// Kept for the life of the process.
	pmType = cfString(0, "PreventUserIdleDisplaySleep", utf8)
	pmName = cfString(0, "MyVideo is playing video", utf8)
}

func setDisplayAwake(on bool) {
	pmOnce.Do(pmInit)
	if pmCreate == nil || pmType == 0 {
		return
	}
	if on {
		const levelOn = 255 // kIOPMAssertionLevelOn
		if r := pmCreate(pmType, levelOn, pmName, &pmID); r != 0 {
			log.Printf("media: keep display awake: IOReturn %#x", uint32(r))
			pmID = 0
		}
	} else if pmID != 0 {
		pmRelease(pmID)
		pmID = 0
	}
}
