package app

import (
	"testing"

	"github.com/egoist/mygo"
)

// fakeManaged is a player window as the 播放窗口 panel controls it.
type fakeManaged struct {
	id           string
	canPause     bool
	plays, muted bool
	isLive       bool
	order        int
}

func (f *fakeManaged) window() *mygo.Window { return nil }
func (f *fakeManaged) platformID() string   { return "bilibili" }
func (f *fakeManaged) name() string         { return f.id }
func (f *fakeManaged) state() string        { return "" }
func (f *fakeManaged) pausable() bool       { return f.canPause }
func (f *fakeManaged) playing() bool        { return f.plays }
func (f *fakeManaged) setPlaying(on bool)   { f.plays = on }
func (f *fakeManaged) isMuted() bool        { return f.muted }
func (f *fakeManaged) setMute(m bool)       { f.muted = m }
func (f *fakeManaged) opened() int          { return f.order }
func (f *fakeManaged) live() bool           { return f.isLive }
func (f *fakeManaged) cover() string        { return "" }

// 全部暂停 pauses all while one plays, then plays them all on; a live room
// that cannot pause is left playing.
func TestTogglePlaying(t *testing.T) {
	video := &fakeManaged{id: "v", canPause: true, plays: true}
	paused := &fakeManaged{id: "p", canPause: true}
	room := &fakeManaged{id: "r", plays: true, isLive: true}
	ms := []managed{video, paused, room}
	a := &App{}

	a.togglePlaying(ms)
	if video.plays || paused.plays || !room.plays {
		t.Fatalf("pausing all: video %v, paused %v, room %v", video.plays, paused.plays, room.plays)
	}
	a.togglePlaying([]managed{video, paused})
	if !video.plays || !paused.plays {
		t.Fatalf("playing all on: video %v, paused %v", video.plays, paused.plays)
	}
	if !windowsPlaying(ms) || windowsPlaying([]managed{&fakeManaged{}}) || windowsPlaying(nil) {
		t.Error("windowsPlaying")
	}
}

// 全部静音 mutes all unless all are muted already, which lets them all be
// heard; muting all turns 声音独占 off, as all muted is none heard.
func TestToggleMuted(t *testing.T) {
	a, b := &fakeManaged{id: "a"}, &fakeManaged{id: "b", muted: true}
	ms := []managed{a, b}
	app := &App{soloAudio: true}

	app.toggleMuted(ms)
	if !a.muted || !b.muted {
		t.Fatalf("muting: a %v, b %v", a.muted, b.muted)
	}
	if app.soloAudio {
		t.Error("声音独占 still on with all muted")
	}
	app.toggleMuted(ms)
	if a.muted || b.muted {
		t.Fatalf("unmuting: a %v, b %v", a.muted, b.muted)
	}
	app.toggleMuted(nil) // nothing open: nothing to do
	if !windowsMuted(nil) || windowsMuted(ms) {
		t.Error("windowsMuted")
	}
}
