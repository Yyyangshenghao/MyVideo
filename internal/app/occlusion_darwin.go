package app

import (
	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo"
)

// windowOccluded is whether no part of w can be seen: covered whole by
// other windows, any app's, or on another Space. AppKit keeps it as the
// window's occlusionState, NSWindowOcclusionStateVisible (1<<1) clear.
func windowOccluded(w *mygo.Window) bool {
	ns := objc.ID(w.NativeHandle())
	if ns == 0 {
		return false
	}
	return objc.Send[uint](ns, objc.RegisterName("occlusionState"))&(1<<1) == 0
}
