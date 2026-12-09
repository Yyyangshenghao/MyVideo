package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	watchLogMax = 200              // entries kept, the oldest dropped
	watchedTail = 10 * time.Second // this near the end, a video counts as watched through
)

// watchEntry is one room or video watched, as 观看记录 lists it.
type watchEntry struct {
	Live     bool          `json:"live,omitempty"`
	Platform string        `json:"platform"`
	ID       string        `json:"id"` // the room's, or the video's
	Title    string        `json:"title,omitempty"`
	Cover    string        `json:"cover,omitempty"`
	User     string        `json:"user,omitempty"`
	UserID   string        `json:"userId,omitempty"`
	Avatar   string        `json:"avatar,omitempty"`
	Part     string        `json:"part,omitempty"` // the part of a video last watched
	Pos      time.Duration `json:"pos,omitempty"`
	Dur      time.Duration `json:"dur,omitempty"`
	At       time.Time     `json:"at"`
}

func (e watchEntry) key() string {
	k := "v/"
	if e.Live {
		k = "l/"
	}
	return k + e.Platform + "/" + e.ID
}

// done is whether the video was watched to its end.
func (e watchEntry) done() bool {
	return !e.Live && e.Dur > 0 && e.Pos >= e.Dur-watchedTail
}

// watchLog is what was watched on every platform, latest first, kept in
// history.json. A nil *watchLog keeps nothing.
type watchLog struct {
	mu      sync.Mutex
	path    string // "" keeps it in memory
	list    []watchEntry
	gen     int    // changes, for the writes to land in order
	changed func() // after each change, on the caller's thread
	saveMu  sync.Mutex
	saveGen int
}

func loadWatchLog(path string) *watchLog {
	l := &watchLog{path: path}
	if path != "" {
		if b, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(b, &l.list)
		}
	}
	return l
}

// note puts e at the top, keeping what it does not say (where the video
// was left, its cover) from the entry it replaces.
func (l *watchLog) note(e watchEntry) {
	if l == nil || e.ID == "" {
		return
	}
	if e.At.IsZero() {
		e.At = time.Now()
	}
	l.mu.Lock()
	k := e.key()
	for i, o := range l.list {
		if o.key() != k {
			continue
		}
		if e.Title == "" {
			e.Title = o.Title
		}
		if e.Cover == "" {
			e.Cover = o.Cover
		}
		if e.User == "" {
			e.User, e.UserID, e.Avatar = o.User, o.UserID, o.Avatar
		}
		if e.Part == "" {
			e.Part, e.Pos, e.Dur = o.Part, o.Pos, o.Dur
		}
		l.list = append(l.list[:i], l.list[i+1:]...)
		break
	}
	l.list = append([]watchEntry{e}, l.list...)
	if len(l.list) > watchLogMax {
		l.list = l.list[:watchLogMax]
	}
	l.changedLocked()
}

// resume is where the video was left: its part and the position in it,
// or "" and 0 when it was never watched or watched through.
func (l *watchLog) resume(platform, id string) (part string, pos time.Duration) {
	if l == nil {
		return "", 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	k := watchEntry{Platform: platform, ID: id}.key()
	for _, e := range l.list {
		if e.key() == k {
			if e.done() {
				return "", 0
			}
			return e.Part, e.Pos
		}
	}
	return "", 0
}

func (l *watchLog) entries() []watchEntry {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]watchEntry(nil), l.list...)
}

func (l *watchLog) remove(key string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	for i, e := range l.list {
		if e.key() == key {
			l.list = append(l.list[:i], l.list[i+1:]...)
			break
		}
	}
	l.changedLocked()
}

func (l *watchLog) clear() {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.list = nil
	l.changedLocked()
}

// changedLocked writes the list out, off the caller's thread, and unlocks
// l.mu. Writes land in the order of the changes.
func (l *watchLog) changedLocked() {
	l.gen++
	gen := l.gen
	b, err := json.Marshal(l.list)
	changed := l.changed
	l.mu.Unlock()
	if changed != nil {
		changed()
	}
	if l.path == "" || err != nil {
		return
	}
	go func() {
		l.saveMu.Lock()
		defer l.saveMu.Unlock()
		if gen <= l.saveGen {
			return // a later change was written already
		}
		l.saveGen = gen
		tmp := l.path + ".tmp"
		if os.WriteFile(tmp, b, 0o600) == nil {
			_ = os.Rename(tmp, l.path)
		}
	}()
}

func watchLogPath() string {
	dir := dataDir("")
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "history.json")
}
