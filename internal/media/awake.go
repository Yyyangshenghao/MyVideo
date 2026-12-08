package media

import "sync"

// The display stays awake while any player plays: a film watched without
// touching the mouse would otherwise dim and sleep the screen. Each Live
// holds one count while it is open and not paused; the system is told
// only when the first starts and the last stops.
var (
	awakeMu sync.Mutex
	awakeN  int
)

// holdAwake sets *held to on, counting it in or out of the players that
// keep the display awake. The caller guards *held (a Live's mu).
func holdAwake(held *bool, on bool) {
	if *held == on {
		return
	}
	*held = on
	awakeMu.Lock()
	defer awakeMu.Unlock()
	if on {
		awakeN++
		if awakeN == 1 {
			setDisplayAwake(true)
		}
	} else {
		awakeN--
		if awakeN == 0 {
			setDisplayAwake(false)
		}
	}
}
