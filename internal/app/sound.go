package app

import "time"

// soundPrefs is how the last player was left — its volume, whether it
// was muted, its speed — which the next one opens with.
type soundPrefs struct {
	Volume *float64 `json:"volume,omitempty"` // nil is full
	Muted  bool     `json:"muted,omitempty"`
	Speed  float64  `json:"speed,omitempty"` // a video's; 0 is 1
}

// volume is the volume a player opens at.
func (a *App) volume() float64 {
	if v := a.sound.Volume; v != nil {
		return min(max(*v, 0), 1)
	}
	return 1
}

// speed is the speed a video opens at.
func (a *App) speed() float64 { return orDefault(a.sound.Speed, 1) }

// rememberSound keeps muted and volume, as set in a player, for the next.
func (a *App) rememberSound(muted bool, volume float64) {
	if a.sound.Muted == muted && a.sound.Volume != nil && *a.sound.Volume == volume {
		return
	}
	a.sound.Muted, a.sound.Volume = muted, &volume
	a.savePrefsSoon()
}

// rememberSpeed keeps s, a video's speed chosen, for the next.
func (a *App) rememberSpeed(s float64) {
	if a.sound.Speed == s {
		return
	}
	a.sound.Speed = s
	a.savePrefsSoon()
}

// savePrefsSoon saves the prefs once they stop changing a while, as the
// volume does while its slider is dragged; flushPrefs saves what waits.
func (a *App) savePrefsSoon() {
	if a.saveTimer != nil {
		a.saveTimer.Stop()
	}
	a.saveTimer = time.AfterFunc(600*time.Millisecond, func() {
		if a.win != nil && !a.win.IsDestroyed() {
			a.win.Update(a.flushPrefs)
		}
	})
}

// flushPrefs saves the prefs savePrefsSoon waits to.
func (a *App) flushPrefs() {
	if a.saveTimer != nil {
		a.saveTimer.Stop()
		a.saveTimer = nil
		a.savePrefs()
	}
}
