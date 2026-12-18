package app

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/media"
	"myvideo/internal/site"
)

// fakeRecording is a room's recording span long, asked for its replays.
type fakeRecording struct {
	mu     sync.Mutex
	span   time.Duration
	asked  []time.Duration
	closed bool
	err    error
}

func (r *fakeRecording) Recording() bool     { return r.span > 0 && !r.closed }
func (r *fakeRecording) Span() time.Duration { return r.span }
func (r *fakeRecording) Close()              { r.closed = true }
func (r *fakeRecording) Err() error          { return r.err }
func (r *fakeRecording) URL(behind time.Duration) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.asked = append(r.asked, behind)
	return "http://127.0.0.1/s/replay/stream.m3u8", nil
}

// shiftWindow is a live room playing, with 直播回看 on and a minute
// recorded; its replays open as fake players.
func shiftWindow(t *testing.T) (*playerWindow, *fakeRecording, *mainQueue) {
	t.Helper()
	a := &App{timeshift: true, shiftDir: t.TempDir()}
	a.replayOpener = func(context.Context, string) (*streamPlayer, error) { return fakePlayer(false), nil }
	rec := &fakeRecording{span: time.Minute}
	q := &mainQueue{}
	pw := &playerWindow{app: a, key: "huya/1", site: hudSite{}, room: site.Room{ID: "1"}, volume: 1,
		player: fakePlayer(false), chat: newLiveDanmaku(&a.danmaku), shift: rec, post: q.update}
	t.Cleanup(pw.dropPending)
	return pw, rec, q
}

// ← goes back 5 s a press, the presses in a row as one replay; → comes
// nearer, and back to the room under shiftNear.
func TestTimeshiftKeysReplay(t *testing.T) {
	pw, rec, q := shiftWindow(t)
	for range 3 {
		pw.shiftBy(shiftStep)
	}
	if !pw.shiftPending || pw.shiftTarget != 15*time.Second || pw.bar.flashS != "回看 -0:15" {
		t.Fatalf("after ←←←: pending %v to %v, said %q", pw.shiftPending, pw.shiftTarget, pw.bar.flashS)
	}
	pw.applyShift()
	q.wait()
	if len(rec.asked) != 1 || rec.asked[0] != 15*time.Second {
		t.Fatalf("replays asked %v, want one at 15s", rec.asked)
	}
	if pw.player == nil || pw.behind != 15*time.Second || !pw.shifted() || pw.status != "" {
		t.Fatalf("playing %v behind %v status %q", pw.player != nil, pw.behind, pw.status)
	}
	if !strings.Contains(pw.state(), "回看 -0:15") {
		t.Fatalf("播放窗口 says %q", pw.state())
	}

	pw.shiftBy(-shiftStep)
	if pw.shiftTarget != 10*time.Second {
		t.Fatalf("→ went to %v, want 10s", pw.shiftTarget)
	}
	pw.shiftBy(-shiftStep)
	pw.shiftBy(-shiftStep)
	if pw.shiftTarget != 0 || pw.bar.flashS != "回到直播" {
		t.Fatalf("→→→ from 15 s: to %v, said %q; want the room", pw.shiftTarget, pw.bar.flashS)
	}
}

// ← goes no further back than what is recorded, nor than what is about
// to be dropped.
func TestTimeshiftKeysStopAtOldest(t *testing.T) {
	pw, rec, _ := shiftWindow(t)
	pw.behind = time.Minute
	pw.shiftBy(shiftStep)
	if pw.shiftPending || pw.bar.flashS != "已到最早" {
		t.Fatalf("past the oldest: pending %v, said %q", pw.shiftPending, pw.bar.flashS)
	}
	rec.span = media.ShiftMaxAge
	if got := pw.oldest(); got != media.ShiftMaxAge-shiftTrimRoom {
		t.Fatalf("oldest of a full recording %v, want %v", got, media.ShiftMaxAge-shiftTrimRoom)
	}
	pw.behind = 0
	pw.shiftBy(-shiftStep)
	if pw.shiftPending || pw.bar.flashS != "已是直播" {
		t.Fatalf("→ at the room: pending %v, said %q", pw.shiftPending, pw.bar.flashS)
	}
}

// With 直播回看 off, which it is unless turned on, nothing records and ←
// tells where to turn it on; on, a line not recorded says so.
func TestTimeshiftOffByDefault(t *testing.T) {
	a := testApp(t)
	a.applyPrefs(loadPrefs(a.prefsFile))
	if a.timeshift {
		t.Fatal("直播回看 is on by default")
	}
	pw := &playerWindow{app: a, player: fakePlayer(false)}
	if pw.recorder() != nil || pw.shift != nil {
		t.Fatal("a room records with 直播回看 off")
	}
	pw.shiftBy(shiftStep)
	if pw.shiftPending || !strings.Contains(pw.bar.flashS, "开启直播回看") {
		t.Fatalf("← with it off: pending %v, said %q", pw.shiftPending, pw.bar.flashS)
	}
	a.timeshift = true
	pw.shift = &fakeRecording{} // nothing recorded: a live HLS line
	pw.shiftBy(shiftStep)
	if pw.shiftPending || pw.bar.flashS != "这条线路不支持回看" {
		t.Fatalf("← on a line not recorded: pending %v, said %q", pw.shiftPending, pw.bar.flashS)
	}
}

// The switch in 设置 › 播放 turns it on, and settings.json keeps it.
func TestTimeshiftSetting(t *testing.T) {
	a := testApp(t)
	a.applyPrefs(prefs{})
	a.openSettings(settingsPlayback)
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Box(c).Fill().Children(func() { a.settingsSheet(c) })
	}, 1280, 820)
	tt.Frame()
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleSwitch && info.Name == "直播回看" { // not the row's name, a text
			tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
		}
	}
	tt.Frame()
	if !a.timeshift {
		t.Fatal("the switch did not turn 直播回看 on")
	}
	if !loadPrefs(a.prefsFile).Shift {
		t.Fatal("settings.json did not keep 直播回看")
	}
}

// A pause with 直播回看 plays on from where it paused, as far back as
// is recorded; one at the room, or not recorded, plays the room.
func TestTimeshiftResumeWherePaused(t *testing.T) {
	pw, rec, _ := shiftWindow(t)
	pw.player, pw.paused = nil, true
	pw.pausedAt = time.Now().Add(-20 * time.Second)
	if at, ok := pw.resumeAt(); !ok || at < 20*time.Second || at > 21*time.Second {
		t.Fatalf("resume after a 20 s pause at the room: %v %v, want 20 s behind", at, ok)
	}
	pw.behind = 10 * time.Second // paused 10 s behind
	if at, _ := pw.resumeAt(); at < 30*time.Second || at > 31*time.Second {
		t.Fatalf("resume after a 20 s pause 10 s behind: %v, want 30 s", at)
	}
	pw.pausedAt = time.Now().Add(-time.Hour) // longer than is recorded
	if at, _ := pw.resumeAt(); at != rec.span {
		t.Fatalf("resume after an hour: %v, want the oldest, %v", at, rec.span)
	}
	pw.behind, pw.pausedAt = 0, time.Now().Add(-time.Second)
	if _, ok := pw.resumeAt(); ok {
		t.Fatal("a second's pause at the room replays")
	}
	pw.pausedAt = time.Time{} // paused with it off
	if _, ok := pw.resumeAt(); ok {
		t.Fatal("a pause not recorded replays")
	}
}

// Closing the window deletes its recording.
func TestTimeshiftDropRecording(t *testing.T) {
	pw, rec, _ := shiftWindow(t)
	pw.shiftBy(shiftStep)
	pw.dropRecording()
	if !rec.closed || pw.shift != nil || pw.shiftPending {
		t.Fatalf("closed %v shift %v pending %v", rec.closed, pw.shift, pw.shiftPending)
	}
}

// Turning 直播回看 off while a replay is paused keeps it paused: it plays
// on, at the room, only when asked to.
func TestTimeshiftOffWhilePaused(t *testing.T) {
	pw, rec, _ := shiftWindow(t)
	pw.player, pw.paused, pw.behind, pw.pausedAt = nil, true, 15*time.Second, time.Now()
	pw.syncShift(false) // a goLive would need the window: it is not called
	if !pw.paused || pw.behind != 0 || !pw.pausedAt.IsZero() || pw.shift != nil || !rec.closed {
		t.Fatalf("paused %v behind %v pausedAt %v shift %v closed %v", pw.paused, pw.behind, pw.pausedAt, pw.shift, rec.closed)
	}
	if _, ok := pw.resumeAt(); ok {
		t.Fatal("playing on replays with 直播回看 off")
	}
}

// With a recording the live window has progress, full at the room; a
// seek on it plays that far behind, as far back as is recorded. Without
// one it has none.
func TestTimeshiftSeekBar(t *testing.T) {
	pw, rec, q := shiftWindow(t)
	if pos, dur, ok := pw.shiftBar(); !ok || dur != time.Minute || pos != dur {
		t.Fatalf("at the room: pos %v dur %v ok %v, want full", pos, dur, ok)
	}
	pw.shiftTo(time.Second) // the end, at the room already: nothing to do
	if len(rec.asked) != 0 {
		t.Fatalf("a seek to the end at the room replayed %v", rec.asked)
	}
	pw.shiftTo(20 * time.Second) // a drag to 0:40 of 1:00
	q.wait()
	if len(rec.asked) != 1 || rec.asked[0] != 20*time.Second || pw.behind != 20*time.Second {
		t.Fatalf("asked %v behind %v, want 20 s", rec.asked, pw.behind)
	}
	if pos, _, _ := pw.shiftBar(); pos != 40*time.Second {
		t.Fatalf("pos %v, want 40 s", pos)
	}
	pw.shiftTo(time.Hour) // the start: the oldest there is
	q.wait()
	if got := rec.asked[len(rec.asked)-1]; got != time.Minute {
		t.Fatalf("a seek to the start asked %v, want %v", got, time.Minute)
	}
	pw.shift = nil
	if _, _, ok := pw.shiftBar(); ok {
		t.Fatal("progress without a recording")
	}
}

// Just after the recording starts, a few seconds of it, the progress can
// be dragged back into them: a drag on the live window's 进度 plays there.
func TestTimeshiftSeekBarAtStart(t *testing.T) {
	pw, rec, q := shiftWindow(t)
	rec.span = 6 * time.Second
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		pw.stage(c)
	}, hudTestW, 720)
	tt.Frame()
	tt.Move(hudTestW/3, 360) // the HUD shows
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	r, ok := tt.Find("进度")
	if !ok {
		t.Fatal("no 进度 on the live window with a recording")
	}
	y := r.Y + r.H/2
	tt.Press(r.X+r.W-2, y)
	tt.Frame()
	tt.Move(r.X+r.W*0.1, y) // back to 0:00.6 of 0:06
	tt.Frame()
	tt.Release(r.X+r.W*0.1, y)
	tt.Frame()
	if len(rec.asked) == 0 {
		t.Fatalf("the drag back to 0:00.6 of 0:06 played nothing")
	}
	q.wait()
	if got := rec.asked[0]; got < 5*time.Second || got > 6*time.Second {
		t.Fatalf("played %v behind, want about 5.4 s", got)
	}
}

// snapLive is a fake live stream whose picture can be snapshotted.
type snapLive struct {
	fakeLive
	closed bool
}

func (l *snapLive) Snapshot() (*image.RGBA, error) {
	return image.NewRGBA(image.Rect(0, 0, 16, 9)), nil
}
func (l *snapLive) Close() error { l.closed = true; return nil }

// A pause stops at the picture it shows: the player, paused, until its
// snapshot stands for it and it is let go of; playing on drops the still.
func TestPauseKeepsPicture(t *testing.T) {
	pw, _, q := shiftWindow(t)
	live := &snapLive{}
	pw.player = &streamPlayer{live: live}
	p := pw.player
	pw.setPlaying(false) // 空格, or 播放窗口's pause
	if !pw.paused || pw.player != nil || pw.frozen != p || !p.paused || live.closed {
		t.Fatalf("paused: player %v frozen %v, want the player paused, kept", pw.player, pw.frozen)
	}
	q.wait()
	if pw.frozen != nil || pw.still == nil || !live.closed {
		t.Fatalf("after the snapshot: frozen %v still %v closed %v", pw.frozen, pw.still, live.closed)
	}
	pw.stop() // as playing on does
	if pw.still != nil {
		t.Fatal("the still stays once it plays on")
	}
}

// Playing on before the snapshot is taken: the frozen player is let go
// of, and the snapshot, come late, shows nothing.
func TestPauseSnapshotAfterPlayingOn(t *testing.T) {
	pw, _, q := shiftWindow(t)
	live := &snapLive{}
	pw.player = &streamPlayer{live: live}
	pw.pauseHere()
	pw.stop()
	if !live.closed {
		t.Fatal("the frozen player is not let go of on playing on")
	}
	q.wait()
	if pw.still != nil {
		t.Fatal("a late snapshot shows over what plays")
	}
}

// What a run killed or crashed left recorded goes as the next one starts
// (and as it quits).
func TestClearTimeshifts(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("LocalAppData", filepath.Join(home, "AppData", "Local"))
	dir := timeshiftDir()
	if dir == "" || !strings.HasPrefix(dir, home) {
		t.Fatalf("timeshiftDir() = %q, not under the test's home", dir)
	}
	left := filepath.Join(dir, "room-1", "a.seg")
	if err := os.MkdirAll(filepath.Dir(left), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(left, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	clearTimeshifts()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("left recorded after clearTimeshifts: %v", err)
	}
}

// A paused picture is kept at most stillMax wide: a 4K one is not held
// whole in each paused window.
func TestStillSize(t *testing.T) {
	got := stillSize(image.NewRGBA(image.Rect(0, 0, 3840, 2160)))
	if b := got.Bounds(); b.Dx() != stillMax || b.Dy() != 1080 {
		t.Fatalf("4K still kept at %v, want 1920x1080", b)
	}
	small := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	if stillSize(small) != small {
		t.Fatal("a picture already small is copied")
	}
}

// A recording stopped as the disk is near full says so on ←.
func TestTimeshiftDiskFullSays(t *testing.T) {
	pw, rec, _ := shiftWindow(t)
	rec.span, rec.err = 0, media.ErrShiftDiskFull
	pw.shiftBy(shiftStep)
	if pw.bar.flashS != "磁盘空间不足，直播回看已停止" {
		t.Fatalf("said %q", pw.bar.flashS)
	}
}

// ← with less recorded than shiftNear says so, and does not reconnect the
// room it plays.
func TestTimeshiftEarlyKeyKeepsRoom(t *testing.T) {
	pw, rec, _ := shiftWindow(t)
	rec.span = 2 * time.Second
	pw.shiftBy(shiftStep)
	if pw.shiftPending || pw.bar.flashS != "刚开始录制，稍后可回看" {
		t.Fatalf("pending %v to %v, said %q", pw.shiftPending, pw.shiftTarget, pw.bar.flashS)
	}
}

// 后台直播省流 does not take a replay back to the room to save it, and
// coming to the front, it keeps playing: the room comes back at the
// quality chosen when it goes live.
func TestSaverLeavesReplay(t *testing.T) {
	pw, _, _ := shiftWindow(t)
	pw.app.saver = true
	pw.qualities = []site.Quality{{Name: "原画"}, {Name: "流畅"}}
	pw.quality = "原画"
	if q, ok := pw.saveTo(); !ok || q != "流畅" {
		t.Fatalf("live behind: saveTo %q %v, want 流畅", q, ok)
	}
	pw.behind = 15 * time.Second
	if _, ok := pw.saveTo(); ok {
		t.Fatal("a replay saves, back at the room")
	}
	p := pw.player
	pw.quality, pw.chosenQuality, pw.saving = "流畅", "原画", true
	pw.unsave()
	if pw.player != p || pw.quality != "原画" || pw.saving {
		t.Fatalf("unsave of a replay: reloaded %v, quality %q saving %v", pw.player != p, pw.quality, pw.saving)
	}
}
