package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// shiftClock is a clock a test moves on.
type shiftClock struct{ t time.Time }

func (c *shiftClock) now() time.Time { return c.t }

// newTestShift is a Timeshift under a test's folder, on a clock of its own,
// recording a TS plan whose detach counts.
func newTestShift(t *testing.T) (*Timeshift, *flvPlan, *shiftClock, *atomic.Int32) {
	t.Helper()
	before := shiftBytes.Load()
	clock := &shiftClock{t: time.Unix(1_000_000, 0)}
	ts := NewTimeshift(t.TempDir())
	ts.now = clock.now
	t.Cleanup(func() {
		ts.Close()
		if got := shiftBytes.Load(); got != before {
			t.Errorf("bytes on disk after Close = %d, want %d", got, before)
		}
	})
	plan := &flvPlan{live: true, ctx: context.Background(), grew: make(chan struct{})}
	detached := &atomic.Int32{} // ended detaches on a goroutine of its own
	ts.attach(plan, func() { detached.Add(1) })
	return ts, plan, clock, detached
}

// cut has plan cut a 2 s segment of data, as addLiveSeg would, and waits
// for it to be written; the clock goes on 2 s.
func cut(ts *Timeshift, plan *flvPlan, clock *shiftClock, data string) {
	plan.mu.Lock()
	seg := flvSeg{seq: len(plan.segs), dur: 2000, data: []byte(data)}
	plan.segs = append(plan.segs, seg)
	plan.recordLocked(seg)
	plan.mu.Unlock()
	ts.writes.Wait()
	clock.t = clock.t.Add(2 * time.Second)
}

func get(t *testing.T, u string) (int, string) {
	t.Helper()
	resp, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func listed(list string) []string {
	var out []string
	for _, l := range strings.Split(list, "\n") {
		if strings.HasPrefix(l, "flv/") {
			out = append(out, l)
		}
	}
	return out
}

// A view plays the recording behind the room: its playlist ends at what
// was recorded behind ago, and goes on as the room does, from disk.
func TestTimeshiftViewPlaysBehind(t *testing.T) {
	ts, plan, clock, _ := newTestShift(t)
	for i := range 30 { // a minute
		cut(ts, plan, clock, fmt.Sprintf("seg%02d", i))
	}
	if !ts.Recording() {
		t.Fatal("Recording() = false with segments written")
	}
	if got := ts.Span(); got != 60*time.Second {
		t.Fatalf("Span() = %v, want 1m", got)
	}
	u, err := ts.URL(20 * time.Second)
	if err != nil {
		t.Fatal(err)
	}
	code, list := get(t, u)
	if code != http.StatusOK {
		t.Fatalf("playlist: HTTP %d %s", code, list)
	}
	// Recorded at 0, 2, ... 58 s; now is 60 s; 20 s behind is 40 s: the
	// edge is segment 20, and the first playlist holds 3 s before it.
	segs := listed(list)
	if len(segs) == 0 || segs[len(segs)-1] != "flv/20.ts" || segs[0] != "flv/19.ts" {
		t.Fatalf("listed %v, want flv/19.ts to flv/20.ts\n%s", segs, list)
	}
	if !strings.Contains(list, "#EXT-X-MEDIA-SEQUENCE:19\n") || strings.Contains(list, "ENDLIST") {
		t.Fatalf("not a live playlist from 19:\n%s", list)
	}
	base := u[:strings.LastIndex(u, "/")+1]
	if code, body := get(t, base+"flv/19.ts"); code != http.StatusOK || body != "seg19" {
		t.Fatalf("segment 19: HTTP %d %q", code, body)
	}
	if code, _ := get(t, base+"flv/99.ts"); code != http.StatusNotFound {
		t.Fatalf("a segment not recorded: HTTP %d, want 404", code)
	}

	// Time goes on: the view's edge with it, still 20 s behind. Now 68 s:
	// the edge is what was recorded at 48 s.
	clock.t = clock.t.Add(6 * time.Second)
	cut(ts, plan, clock, "seg30")
	_, list = get(t, u)
	if segs := listed(list); segs[0] != "flv/19.ts" || segs[len(segs)-1] != "flv/24.ts" {
		t.Fatalf("after 8 s listed %v, want flv/19.ts to flv/24.ts", segs)
	}

	// The player opens it as it is, and its release lets go of it.
	got, release, err := localProxy.registerOptions(context.Background(), u, StreamOptions{}, false)
	if err != nil || got != u {
		t.Fatalf("registerOptions(view) = %q, %v; want it as it is", got, err)
	}
	release()
	if code, _ := get(t, u); code != http.StatusNotFound {
		t.Fatalf("after release: HTTP %d, want 404", code)
	}
}

// A new URL lets go of the one before: a window plays one view at a time.
func TestTimeshiftNewURLDropsOld(t *testing.T) {
	ts, plan, clock, _ := newTestShift(t)
	cut(ts, plan, clock, "a")
	first, _ := ts.URL(0)
	second, _ := ts.URL(0)
	if code, _ := get(t, first); code != http.StatusNotFound {
		t.Fatalf("first view after the second: HTTP %d, want 404", code)
	}
	if code, _ := get(t, second); code != http.StatusOK {
		t.Fatalf("second view: HTTP %d", code)
	}
}

// What is older than ShiftMaxAge goes, files and all.
func TestTimeshiftDropsOld(t *testing.T) {
	ts, plan, clock, _ := newTestShift(t)
	big := strings.Repeat("x", shiftChunk/4+1) // 3 to a file
	for range 7 {
		cut(ts, plan, clock, big)
	}
	ts.mu.Lock()
	files := len(ts.files)
	ts.mu.Unlock()
	if files != 3 {
		t.Fatalf("files = %d, want 3", files)
	}
	clock.t = clock.t.Add(ShiftMaxAge)
	cut(ts, plan, clock, "new")
	ts.mu.Lock()
	n, files, first := len(ts.segs), len(ts.files), ts.segs[0].seq
	ts.mu.Unlock()
	if n != 1 || first != 7 || files != 1 {
		t.Fatalf("after ShiftMaxAge: %d segments from %d in %d files, want only 7 in 1", n, first, files)
	}
	entries, _ := os.ReadDir(ts.dir)
	if len(entries) != 1 {
		t.Fatalf("%d files on disk, want 1", len(entries))
	}
}

// A stream opened again goes on in the recording after a discontinuity,
// letting go of the one before; Close lets go of the last and deletes all.
func TestTimeshiftReattachAndClose(t *testing.T) {
	ts, plan, clock, detached := newTestShift(t)
	cut(ts, plan, clock, "a")
	next := &flvPlan{live: true, ctx: context.Background(), grew: make(chan struct{})}
	nextDetached := 0
	ts.attach(next, func() { nextDetached++ })
	if detached.Load() != 1 || plan.shift != nil {
		t.Fatalf("old plan: detached %d times, shift %v; want once, nil", detached.Load(), plan.shift)
	}
	cut(ts, plan, clock, "late") // the old plan's last: not recorded
	cut(ts, next, clock, "b")
	u, _ := ts.URL(0)
	_, list := get(t, u)
	if segs := listed(list); len(segs) != 2 || !strings.Contains(list, "#EXT-X-DISCONTINUITY\n#EXTINF:2.000,\nflv/1.ts") {
		t.Fatalf("want a, then b after a discontinuity:\n%s", list)
	}
	dir := ts.dir
	ts.Close()
	ts.Close()
	if nextDetached != 1 {
		t.Fatalf("Close detached the plan %d times, want 1", nextDetached)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("folder after Close: %v", err)
	}
	if code, _ := get(t, u); code != http.StatusNotFound {
		t.Fatalf("view after Close: HTTP %d, want 404", code)
	}
	if _, err := ts.URL(0); err == nil {
		t.Fatal("URL after Close: no error")
	}
}

// Fragments play from a keyframe: a view starts at one, and a stream
// opened again is recorded from its first.
func TestTimeshiftFragmentsStartAtKeyframes(t *testing.T) {
	ts, _, clock, _ := newTestShift(t)
	plan := &flvPlan{live: true, frag: true, started: true, ctx: context.Background(), grew: make(chan struct{}), inits: [][]byte{[]byte("init")}}
	ts.attach(plan, func() {})
	seq := 0
	add := func(key bool) {
		plan.addFrag(flvSeg{seq: seq, dur: 400, key: key, data: []byte("f")}) // as fragCutter.close does
		seq++
		ts.writes.Wait()
		clock.t = clock.t.Add(400 * time.Millisecond)
	}
	add(false) // before the new plan's first keyframe: dropped
	for i := range 20 {
		add(i%10 == 0) // keyframes at 0 and 10
	}
	u, _ := ts.URL(0)
	_, list := get(t, u)
	segs := listed(list)
	// 20 recorded, the first a keyframe at seq 0; the newest keyframe, seq 10,
	// has 4 s after it, past shiftHold.
	if segs[0] != "flv/10.m4s" || !strings.Contains(list, "#EXT-X-MAP:URI=\"flv/init0.mp4\"") {
		t.Fatalf("want it to start at the keyframe 10 with its init:\n%s", list)
	}
	base := u[:strings.LastIndex(u, "/")+1]
	if code, body := get(t, base+"flv/init0.mp4"); code != http.StatusOK || body != "init" {
		t.Fatalf("init: HTTP %d %q", code, body)
	}
}

// Detach lets go of the stream recorded, once; what was recorded plays on.
func TestTimeshiftDetach(t *testing.T) {
	ts, plan, clock, detached := newTestShift(t)
	cut(ts, plan, clock, "a")
	ts.Detach()
	ts.Detach()
	if detached.Load() != 1 || plan.shift != nil || ts.Recording() {
		t.Fatalf("detached %d times, shift %v, recording %v; want once, nil, false", detached.Load(), plan.shift, ts.Recording())
	}
	cut(ts, plan, clock, "late")
	u, _ := ts.URL(0)
	if _, list := get(t, u); len(listed(list)) != 1 {
		t.Fatalf("after Detach: %v, want what was recorded only", listed(list))
	}
}

// A line it cannot record, a live HLS, lets go of the one it recorded:
// that one's stream does not go on in the background.
func TestTimeshiftLineNotRecordedLetsGo(t *testing.T) {
	ts, _, _, detached := newTestShift(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		io.WriteString(w, "#EXTM3U\n#EXT-X-TARGETDURATION:2\n#EXTINF:2,\na.ts\n")
	}))
	defer srv.Close()
	_, release, err := localProxy.registerOptions(context.Background(), srv.URL+"/live.m3u8", StreamOptions{Timeshift: ts}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if detached.Load() != 1 {
		t.Fatalf("the FLV line recorded before was let go of %d times, want once", detached.Load())
	}
}

// A view's first playlist lists from its keyframe, however long the GOP;
// those after slide as the room's do.
func TestTimeshiftFirstPlaylistKeepsKeyframe(t *testing.T) {
	ts, _, clock, _ := newTestShift(t)
	plan := &flvPlan{live: true, frag: true, started: true, ctx: context.Background(), grew: make(chan struct{}), inits: [][]byte{[]byte("init")}}
	ts.attach(plan, func() {})
	for i := range 60 { // a keyframe every 8 s
		plan.addFrag(flvSeg{seq: i, dur: 400, key: i%20 == 0, data: []byte("f")})
		ts.writes.Wait()
		clock.t = clock.t.Add(400 * time.Millisecond)
	}
	u, _ := ts.URL(0)
	_, list := get(t, u)
	if segs := listed(list); segs[0] != "flv/40.m4s" || segs[len(segs)-1] != "flv/59.m4s" {
		t.Fatalf("first playlist %v, want flv/40.m4s, the keyframe, to flv/59.m4s", segs)
	}
	_, list = get(t, u)
	if segs := listed(list); segs[0] != fmt.Sprintf("flv/%d.m4s", 60-fragWindow) {
		t.Fatalf("second playlist %v, want the room's window", segs)
	}
}

// A replay as far back as all that is recorded, or further, starts at the
// oldest segment, and goes on from it as time does.
func TestTimeshiftViewFromOldest(t *testing.T) {
	ts, plan, clock, _ := newTestShift(t)
	for i := range 3 {
		cut(ts, plan, clock, fmt.Sprintf("seg%d", i))
	}
	for _, behind := range []time.Duration{ts.Span(), time.Hour} {
		u, _ := ts.URL(behind)
		code, list := get(t, u)
		if segs := listed(list); code != http.StatusOK || len(segs) != 1 || segs[0] != "flv/0.ts" {
			t.Fatalf("%v behind: HTTP %d %v, want the oldest, flv/0.ts", behind, code, segs)
		}
	}
	u, _ := ts.URL(ts.Span())
	get(t, u)
	clock.t = clock.t.Add(2 * time.Second)
	if _, list := get(t, u); len(listed(list)) != 2 {
		t.Fatalf("2 s on: %v, want 0 and 1", listed(list))
	}
}

// What waits to be written is bounded in bytes: a disk that cannot keep
// up loses segments, not the memory; the next one written follows a gap.
func TestTimeshiftQueueBounded(t *testing.T) {
	ts, plan, clock, _ := newTestShift(t)
	big := strings.Repeat("x", 20<<20)
	ts.mu.Lock() // the writer waits, as on a stalled disk
	for i := range 5 {
		plan.mu.Lock()
		plan.recordLocked(flvSeg{seq: i, dur: 2000, data: []byte(big)})
		plan.mu.Unlock()
	}
	ts.qmu.Lock()
	queued := ts.queued
	ts.qmu.Unlock()
	ts.mu.Unlock()
	if queued > shiftQueueBytes {
		t.Fatalf("%d bytes waiting, past %d", queued, shiftQueueBytes)
	}
	ts.writes.Wait()
	cut(ts, plan, clock, "after")
	ts.mu.Lock()
	last := ts.segs[len(ts.segs)-1]
	n := len(ts.segs)
	ts.mu.Unlock()
	if n >= 6 || !last.disc {
		t.Fatalf("%d recorded, the last disc %v; want some let go of and a discontinuity after", n, last.disc)
	}
}

// Near a full disk, a room's oldest file makes way for each new one; with
// none to give, recording stops with ErrShiftDiskFull, and nothing crashes.
func TestTimeshiftDiskNearFull(t *testing.T) {
	defer func(f func(string) (int64, bool)) { diskFree = f }(diskFree)
	ts, plan, clock, _ := newTestShift(t)
	big := strings.Repeat("x", shiftChunk/2+1) // a file each
	for range 3 {
		cut(ts, plan, clock, big)
	}
	diskFree = func(string) (int64, bool) { return shiftDiskReserve, true } // less than a file more
	for range 3 {
		cut(ts, plan, clock, big)
	}
	ts.mu.Lock()
	files := len(ts.files)
	ts.mu.Unlock()
	if files != 3 || ts.Err() != nil {
		t.Fatalf("near full: %d files, err %v; want 3 as the oldest make way", files, ts.Err())
	}

	empty, plan2, clock2, _ := newTestShift(t)
	cut(empty, plan2, clock2, "a")
	if !errors.Is(empty.Err(), ErrShiftDiskFull) || empty.Recording() {
		t.Fatalf("nothing to give: err %v recording %v, want ErrShiftDiskFull", empty.Err(), empty.Recording())
	}
}

// A panic recording is an error: the recording stops, the app goes on.
func TestTimeshiftPanicStopsRecording(t *testing.T) {
	ts, _, _, _ := newTestShift(t)
	if err := ts.recordSafe(shiftItem{}); err == nil { // no plan: record panics
		t.Fatal("no error from a panic")
	}
}

// Clearing recordings deletes only what a recording writes: the *.seg
// files of folders room-*, and those folders once empty. Files of other
// names, folders of other names, a folder within, and a link to elsewhere
// stay, as what they point to does.
func TestClearTimeshiftsOnlyItsOwn(t *testing.T) {
	base := filepath.Join(t.TempDir(), "timeshift")
	outside := t.TempDir()
	write := func(path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ours := filepath.Join(base, "room-1", "a.seg")
	write(ours)
	innocent := []string{
		filepath.Join(base, "notes.txt"),
		filepath.Join(base, "other", "a.seg"),
		filepath.Join(base, "room-2", "notes.txt"),
		filepath.Join(base, "room-3", "sub", "b.seg"),
		filepath.Join(outside, "c.seg"),
	}
	for _, p := range innocent {
		write(p)
	}
	write(filepath.Join(base, "room-2", "d.seg")) // ours, beside one not
	if err := os.Symlink(outside, filepath.Join(base, "room-link")); err != nil {
		t.Fatal(err)
	}
	ClearTimeshifts(base)
	for _, p := range []string{ours, filepath.Join(base, "room-2", "d.seg")} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s stays: %v", p, err)
		}
	}
	if _, err := os.Stat(filepath.Dir(ours)); !os.IsNotExist(err) {
		t.Errorf("the emptied room-1 stays: %v", err)
	}
	for _, p := range innocent {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s deleted: %v", p, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(base, "room-link")); err != nil {
		t.Errorf("the link deleted: %v", err)
	}
}

// Close deletes the recording's own files and folder, and only those.
func TestTimeshiftCloseOnlyItsOwn(t *testing.T) {
	ts, plan, clock, _ := newTestShift(t)
	cut(ts, plan, clock, "a")
	stray := filepath.Join(ts.dir, "notes.txt")
	if err := os.WriteFile(stray, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	ts.Close()
	if _, err := os.Stat(stray); err != nil {
		t.Fatalf("a file not the recording's deleted: %v", err)
	}
	entries, _ := os.ReadDir(ts.dir)
	if len(entries) != 1 {
		t.Fatalf("left %d entries, want the stray only", len(entries))
	}
}

// The stream recorded ending (the CDN closed it, reconnects failed) stops
// the recording: Recording says no more, for the window to play the room.
func TestTimeshiftEndsWithItsStream(t *testing.T) {
	ts, plan, clock, detached := newTestShift(t)
	cut(ts, plan, clock, "a")
	plan.finish(io.EOF)
	for end := time.Now().Add(2 * time.Second); (ts.Recording() || detached.Load() == 0) && time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
	}
	if ts.Recording() || detached.Load() != 1 {
		t.Fatalf("after its stream ended: recording %v, detached %d", ts.Recording(), detached.Load())
	}
}

// The GOP cache a CDN sends on connecting, before a fragmented stream
// catches up, is not recorded: after a reconnect it is what was recorded.
func TestTimeshiftSkipsGOPCache(t *testing.T) {
	ts, _, clock, _ := newTestShift(t)
	plan := &flvPlan{live: true, frag: true, ctx: context.Background(), grew: make(chan struct{}), inits: [][]byte{[]byte("init")}}
	ts.attach(plan, func() {})
	plan.addFrag(flvSeg{seq: 0, dur: 400, key: true, data: []byte("cached")})
	ts.writes.Wait()
	if ts.Recording() {
		t.Fatal("the GOP cache was recorded")
	}
	plan.mu.Lock()
	plan.caught = true
	plan.mu.Unlock()
	plan.addFrag(flvSeg{seq: 1, dur: 400, key: true, data: []byte("live")})
	ts.writes.Wait()
	clock.t = clock.t.Add(time.Second)
	if !ts.Recording() {
		t.Fatal("caught up, nothing recorded")
	}
}

// HEVC whose configs change goes on, as fragments do, an init each: what
// was recorded before stays.
func TestTimeshiftHEVCInitsGoOn(t *testing.T) {
	ts, plan, clock, _ := newTestShift(t)
	cut(ts, plan, clock, "a")
	cut(ts, plan, clock, "b")
	ts.mu.Lock()
	ts.kind = shiftKind{hevcFMP4: true}
	ts.inits = [][]byte{[]byte("i0"), []byte("i1")}
	ts.segs[1].init, ts.segs[1].disc = 1, true
	ts.mu.Unlock()
	u, _ := ts.URL(0)
	_, list := get(t, u)
	if !strings.Contains(list, "#EXT-X-MAP:URI=\"flv/init0.mp4\"\n#EXTINF:2.000,\nflv/0.m4s\n#EXT-X-DISCONTINUITY\n#EXT-X-MAP:URI=\"flv/init1.mp4\"") {
		t.Fatalf("want an init each, the second after a discontinuity:\n%s", list)
	}
}

// Near a full disk, a recording of one file stops rather than delete the
// whole of it; what it recorded stays.
func TestTimeshiftDiskFullKeepsOnlyFile(t *testing.T) {
	defer func(f func(string) (int64, bool)) { diskFree = f }(diskFree)
	ts, plan, clock, _ := newTestShift(t)
	big := strings.Repeat("x", shiftChunk/2+1)
	cut(ts, plan, clock, big)
	diskFree = func(string) (int64, bool) { return 0, true }
	cut(ts, plan, clock, big)
	ts.mu.Lock()
	n := len(ts.segs)
	ts.mu.Unlock()
	if !errors.Is(ts.Err(), ErrShiftDiskFull) || n != 1 {
		t.Fatalf("err %v, %d segments; want ErrShiftDiskFull and the one kept", ts.Err(), n)
	}
}

// What the window asks each frame does not wait on a write holding mu.
func TestTimeshiftFrameNeverWaits(t *testing.T) {
	ts, plan, clock, _ := newTestShift(t)
	cut(ts, plan, clock, "a")
	ts.mu.Lock() // a write under way
	defer ts.mu.Unlock()
	done := make(chan bool)
	go func() { done <- ts.Recording() && ts.Span() > 0 }()
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("Recording or Span wrong")
		}
	case <-time.After(time.Second):
		t.Fatal("Recording and Span wait on mu")
	}
}
