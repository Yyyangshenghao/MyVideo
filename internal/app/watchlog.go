package app

import (
	"encoding/json"
	"log"
	"path/filepath"
	"slices"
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
	changed func()     // after each change, on the caller's thread
	pending []byte     // the list to write, nil when written
	writing bool       // a writer runs: it writes pending until there is none
	wmu     sync.Mutex // held while a list is taken and written, for the writes to land in order
}

func loadWatchLog(path string) *watchLog {
	l := &watchLog{path: path}
	if readJSON(path, &l.list) != nil {
		l.list = nil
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

// restore puts back es, taken away before: an entry watched again since
// stays as it is now.
func (l *watchLog) restore(es []watchEntry) {
	if l == nil {
		return
	}
	l.mu.Lock()
	have := map[string]bool{}
	for _, e := range l.list {
		have[e.key()] = true
	}
	for _, e := range es {
		if !have[e.key()] {
			l.list = append(l.list, e)
		}
	}
	slices.SortStableFunc(l.list, func(a, b watchEntry) int { return b.At.Compare(a.At) })
	if len(l.list) > watchLogMax {
		l.list = l.list[:watchLogMax]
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
// l.mu. One writer at a time writes the latest list, so that a burst of
// changes is written once or twice, not once each.
func (l *watchLog) changedLocked() {
	b, err := json.Marshal(l.list)
	start := false
	if l.path != "" && err == nil {
		l.pending = b
		start, l.writing = !l.writing, true
	}
	changed := l.changed
	l.mu.Unlock()
	if changed != nil {
		changed()
	}
	if start {
		go l.write()
	}
}

// write writes l.pending until there is none left.
func (l *watchLog) write() {
	for l.writePending(true) {
	}
}

// writePending writes what is pending, reporting whether there was any;
// the last call of the writer (last) lets another start.
func (l *watchLog) writePending(last bool) bool {
	l.wmu.Lock()
	defer l.wmu.Unlock()
	l.mu.Lock()
	b := l.pending
	l.pending = nil
	if b == nil && last {
		l.writing = false
	}
	l.mu.Unlock()
	if b == nil {
		return false
	}
	if err := writeFileAtomic(l.path, b); err != nil {
		log.Printf("myvideo: history: %v", err)
	}
	return true
}

// flush writes what is pending now, as the app quits.
func (l *watchLog) flush() {
	if l != nil {
		l.writePending(false)
	}
}

func watchLogPath() string {
	dir := dataDir("")
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "history.json")
}
