package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"myvideo/internal/media"
)

// 直播回看 (设置 › 播放 › 直播): on, a live room's window records its
// stream to disk as it plays (media.Timeshift); ← plays it again further
// behind, → nearer, and a pause holds it where it paused. Off, which it is
// unless turned on, nothing is recorded.

const (
	shiftStep = 5 * time.Second
	// shiftSettle is how long keys pressed in a row wait to go as one,
	// each opening the stream anew.
	shiftSettle = 400 * time.Millisecond
	// shiftNear is how near the room a replay may come: nearer, it plays
	// the room itself.
	shiftNear = 3 * time.Second
	// shiftTrimRoom is how far from media.ShiftMaxAge a replay may start:
	// what is older is dropped, the replay's start with it, as it plays.
	shiftTrimRoom = 10 * time.Second
)

// recording is the window's media.Timeshift as it uses it; tests stand
// in for it.
type recording interface {
	Recording() bool
	Err() error
	Span() time.Duration
	URL(behind time.Duration) (string, error)
	Close()
}

// timeshiftDir is where rooms are recorded, the system's cache folder's,
// or a portable copy's own.
func timeshiftDir() string {
	if portableDir != "" {
		return filepath.Join(portableDir, "cache", "timeshift")
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "MyVideo", "timeshift")
}

// clearTimeshifts deletes what a run that did not close its windows left
// recorded, and nothing else (media.ClearTimeshifts). The single-instance
// lock is held: no other run records there.
func clearTimeshifts() {
	if dir := timeshiftDir(); dir != "" {
		media.ClearTimeshifts(dir)
	}
}

// recorder is the Timeshift the window's stream is to be opened with:
// made as 直播回看 is on, nil while it is off.
func (pw *playerWindow) recorder() *media.Timeshift {
	if !pw.app.timeshift || pw.closed {
		return nil
	}
	if pw.shift == nil {
		dir := pw.app.shiftDir
		if dir == "" {
			dir = timeshiftDir()
		}
		if dir == "" {
			return nil
		}
		pw.shift = media.NewTimeshift(dir)
	}
	ts, _ := pw.shift.(*media.Timeshift)
	return ts
}

// update runs f on the main thread.
func (pw *playerWindow) update(f func()) {
	if pw.post != nil {
		pw.post(f)
		return
	}
	if !pw.win.IsDestroyed() {
		pw.win.Update(f)
	}
}

// dropRecording stops recording and deletes what was.
func (pw *playerWindow) dropRecording() {
	pw.dropPending()
	if pw.shift != nil {
		pw.shift.Close()
		pw.shift = nil
	}
}

// canShift reports whether there is a recording to play again.
func (pw *playerWindow) canShift() bool {
	return pw.shift != nil && pw.shift.Recording()
}

// behindNow is how far behind the room what shows is: what plays, or
// where it paused, which falls behind as the pause goes on; 0 for the
// room itself.
func (pw *playerWindow) behindNow() time.Duration {
	b := pw.behind
	if pw.paused && !pw.pausedAt.IsZero() {
		b += time.Since(pw.pausedAt)
	}
	return b
}

// shifted reports whether what shows is a replay, playing or paused.
func (pw *playerWindow) shifted() bool {
	return pw.behind > 0 || pw.paused && !pw.pausedAt.IsZero()
}

// resumeAt is where a pause plays on from with 直播回看: where it paused,
// as far as that is recorded; false for the room itself.
func (pw *playerWindow) resumeAt() (time.Duration, bool) {
	behind := pw.behindNow()
	if !pw.shifted() || !pw.canShift() || behind < shiftNear {
		return 0, false
	}
	return min(behind, max(pw.oldest(), shiftNear)), true
}

// shiftBy goes d further behind the room, nearer for d < 0: keys pressed
// in a row add up, and play once they stop.
func (pw *playerWindow) shiftBy(d time.Duration) {
	icon := iconSeekBack
	if d < 0 {
		icon = iconSeekFwd
	}
	if !pw.canShift() {
		switch {
		case d < 0 && !pw.shifted():
			pw.bar.say(icon, "已是直播")
		case !pw.app.timeshift:
			pw.bar.say(icon, "在设置 › 播放里开启直播回看后可倒退")
		case pw.shift != nil && errors.Is(pw.shift.Err(), media.ErrShiftDiskFull):
			pw.bar.say(icon, "磁盘空间不足，直播回看已停止")
		default:
			pw.bar.say(icon, "这条线路不支持回看")
		}
		return
	}
	from := pw.behindNow()
	if pw.shiftPending {
		from = pw.shiftTarget
	}
	to := min(max(from+d, 0), pw.oldest())
	if d > 0 && to <= from {
		pw.bar.say(icon, "已到最早")
		return
	}
	if to < shiftNear {
		if d > 0 && !pw.shifted() { // too little recorded yet: ← would only reconnect the room
			pw.bar.say(icon, "刚开始录制，稍后可回看")
			return
		}
		to = 0
	}
	if d < 0 && to == 0 && !pw.shifted() {
		pw.bar.say(icon, "已是直播")
		return
	}
	pw.shiftTarget, pw.shiftPending = to, true
	if to == 0 {
		pw.bar.say(icon, "回到直播")
	} else {
		pw.bar.say(icon, "回看 -"+clock(to))
	}
	if pw.shiftTimer != nil {
		pw.shiftTimer.Stop()
	}
	pw.shiftTimer = time.AfterFunc(shiftSettle, func() { pw.update(pw.applyShift) })
}

// oldest is the furthest behind a replay may start: all that is recorded,
// a recording just started too (a view starts at its oldest segment),
// short of what is about to be dropped.
func (pw *playerWindow) oldest() time.Duration {
	return min(pw.shift.Span(), media.ShiftMaxAge-shiftTrimRoom)
}

// shiftBar is the progress 直播回看 shows: the recording, dur long, and
// where in it what shows is, at its end for the room itself; false with
// nothing recorded.
func (pw *playerWindow) shiftBar() (pos, dur time.Duration, ok bool) {
	if !pw.canShift() {
		return 0, 0, false
	}
	dur = pw.shift.Span()
	behind := pw.behindNow()
	if pw.shiftPending {
		behind = pw.shiftTarget
	}
	return max(dur-behind, 0), dur, dur > 0
}

// shiftTo plays behind the room by behind, as far back as is recorded;
// under shiftNear, the room itself.
func (pw *playerWindow) shiftTo(behind time.Duration) {
	if !pw.canShift() {
		return
	}
	pw.dropPending()
	behind = min(behind, pw.oldest())
	if behind < shiftNear {
		if pw.shifted() || pw.player == nil {
			pw.goLive()
		}
		return
	}
	pw.playBehind(behind)
}

// dropPending forgets keys pressed that have not played yet.
func (pw *playerWindow) dropPending() {
	if pw.shiftTimer != nil {
		pw.shiftTimer.Stop()
		pw.shiftTimer = nil
	}
	pw.shiftPending = false
}

// applyShift plays where the keys pressed went.
func (pw *playerWindow) applyShift() {
	if !pw.shiftPending || pw.closed {
		return
	}
	pw.shiftPending, pw.shiftTimer = false, nil
	if pw.shiftTarget == 0 {
		pw.goLive()
		return
	}
	pw.playBehind(pw.shiftTarget)
}

// goLive plays the room itself again, on fresh lines: the ones it played
// may have expired in a replay or a pause as long as the recording (they
// are signed for a while), or be of the quality 后台直播省流 left it at.
func (pw *playerWindow) goLive() {
	pw.load(-1)
}

// playBehind plays the recording behind the room by behind, a live
// playlist of its own (media.Timeshift.URL) that the stream's players play
// as they play the room. One that fails goes back to the room.
func (pw *playerWindow) playBehind(behind time.Duration) {
	shift := pw.shift
	if shift == nil {
		pw.goLive()
		return
	}
	pw.stop()
	ctx, cancel := context.WithCancel(context.Background())
	pw.cancel = cancel
	pw.err, pw.paused, pw.offline = nil, false, false
	pw.behind, pw.pausedAt = behind, time.Time{}
	pw.status = "正在回看 -" + clock(behind) + "…"
	go func() {
		u, err := shift.URL(behind)
		var p *streamPlayer
		if err == nil {
			p, err = pw.app.openReplay(ctx, u)
		}
		if ctx.Err() != nil {
			if p != nil {
				p.Close()
			}
			return
		}
		pw.update(func() {
			if ctx.Err() != nil {
				if p != nil {
					p.Close()
				}
				return
			}
			if err != nil {
				pw.bar.say(iconSeekBack, "回看失败，回到直播")
				pw.goLive()
				return
			}
			p.SetMuted(pw.muted)
			p.SetVolume(pw.volume)
			p.Play()
			pw.player, pw.status = p, ""
			pw.playedAt = time.Now()
		})
	}()
}

// openReplay opens a replay's playlist; tests stand in for it.
func (a *App) openReplay(ctx context.Context, u string) (*streamPlayer, error) {
	if a.replayOpener != nil {
		return a.replayOpener(ctx, u)
	}
	return openMedia(ctx, u, media.StreamOptions{}, false, true)
}

// syncTimeshift applies 直播回看 turned on or off to the open rooms: on,
// a room playing is opened again to record; off, the recordings go, and a
// replay goes back to the room.
func (a *App) syncTimeshift() {
	for _, pw := range a.players {
		if pw.win != nil && !pw.win.IsDestroyed() {
			pw.syncShift(a.timeshift)
		}
	}
}

// syncShift applies 直播回看 turned on or off to the window: on, a room
// playing or loading is opened again to record; off, its recording goes,
// a replay goes back to the room, and a pause plays on at the room.
func (pw *playerWindow) syncShift(on bool) {
	switch {
	case pw.closed:
	case on && pw.shift == nil && !pw.paused && !pw.offline && pw.err == nil:
		pw.goLive()
	case !on && pw.shift != nil:
		replay := pw.behind > 0 && !pw.paused
		pw.dropRecording()
		if pw.paused {
			pw.behind, pw.pausedAt = 0, time.Time{}
		}
		if replay {
			pw.goLive()
		}
	}
}
