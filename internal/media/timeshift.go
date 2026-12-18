package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// 直播回看: a Timeshift records a live room's stream to disk as the proxy
// cuts it into HLS (flv.go, flv_fmp4.go, ts_live.go), and serves it again as
// a live playlist some way behind the room, which every player plays as it
// plays the room itself: no player seeks in a live stream. Only the index
// stays in memory; the segments go to files of shiftChunk, the oldest
// dropped once older than ShiftMaxAge, or as every room's together pass
// shiftMaxBytes, so that many rooms at their best quality fill a bounded
// part of the disk, never the memory.

const (
	// ShiftMaxAge is how far back a room can be played again.
	ShiftMaxAge = 30 * time.Minute
	// shiftMaxBytes is what every room's recording may take on disk
	// together: 30 min of 4 rooms at 8 Mbps.
	shiftMaxBytes = 7 << 30
	shiftChunk    = 32 << 20 // a recording file: what is dropped at once
	// shiftHold is how much a view's first playlist lists from the
	// keyframe it starts at, for the player not to wait on its first.
	shiftHold = 3000 // ms
	// shiftQueueBytes is what may wait in memory to be written; past it
	// the newest are let go, as a disk that cannot keep up loses some.
	shiftQueueBytes = 64 << 20
	// shiftDiskReserve is the free space recording leaves on the disk: a
	// file more is made only with this much free besides, else a room's
	// oldest makes way, and with none it stops (errShiftDiskFull).
	shiftDiskReserve = 2 << 30
)

// shiftBytes is what every Timeshift has on disk.
var shiftBytes atomic.Int64

// errShiftClosed is a Timeshift used after Close.
var errShiftClosed = errors.New("media: timeshift closed")

// ErrShiftDiskFull is why a recording stopped: the disk is near full.
var ErrShiftDiskFull = errors.New("media: disk near full")

// diskFree is the space free for the user on the disk of dir; false if
// it cannot tell. Tests stand in for it.
var diskFree = platformDiskFree

// shiftKind is how a plan cuts its stream, which the playlists tell: a
// recording keeps to one, and starts over at another.
type shiftKind struct{ frag, hevcFMP4, avcRecovery, recoveryAudio bool }

func (p *flvPlan) shiftKind() shiftKind {
	return shiftKind{p.frag, p.hevcFMP4, p.avcRecovery, p.recoveryAudio}
}

// shiftEntry is a recorded segment: its bytes, then its audio's, in chunk.
type shiftEntry struct {
	seq       int
	at        time.Time // when it was recorded
	dur       int64     // ms
	disc, key bool
	init      int // of the Timeshift's inits, for fragments
	audioExt  string
	chunk     *shiftFile
	off       int64
	n, an     int
}

// shiftFile is a file of recorded segments.
type shiftFile struct {
	f    *os.File
	size int64
	refs int // entries in it
}

// shiftItem is a segment a plan cut, waiting to be written.
type shiftItem struct {
	plan *flvPlan
	seg  flvSeg
	init []byte // its init.mp4, for a fragment
	gap  bool   // segments before it were let go of (shiftQueueBytes)
}

// Timeshift is a room's recording (see the top of the file). Pass it in
// StreamOptions.Timeshift when opening the room's stream; every stream so
// opened goes on in it, a discontinuity between, until Close.
type Timeshift struct {
	base string // where its own folder is made
	now  func() time.Time

	mu       sync.Mutex
	dir      string
	kind     shiftKind
	segs     []shiftEntry
	inits    [][]byte
	files    []*shiftFile // oldest first; the last is written to
	dropDisc int          // discontinuities dropped with the oldest
	nextSeq  int
	plan     *flvPlan // the one recording
	detach   func()   // lets go of plan's route
	joined   bool     // the next segment is a newly attached plan's
	views    []string // proxy routes playing it
	closed   bool
	err      error // writing failed: it records no more

	// What the window asks each frame, kept as mu changes it so that a
	// frame never waits on mu, which a write may hold (publishLocked).
	live   atomic.Bool  // Recording
	oldest atomic.Int64 // UnixNano of the oldest segment; 0 for none

	qmu    sync.Mutex
	queue  []shiftItem
	queued int  // bytes in queue
	lost   bool // a segment was let go of: the next follows a gap
	wake   chan struct{}
	writes sync.WaitGroup // what is queued, for tests to wait on
	done   chan struct{}
}

// NewTimeshift is a recording to be made in a folder of its own under base,
// once there is something to write.
func NewTimeshift(base string) *Timeshift {
	t := &Timeshift{base: base, now: time.Now, wake: make(chan struct{}, 1), done: make(chan struct{})}
	go t.write()
	return t
}

// attach has plan record into t from its next segment, letting go of the
// plan recording before; detach lets go of plan's route.
func (t *Timeshift) attach(plan *flvPlan, detach func()) {
	var once sync.Once
	let := detach
	detach = func() { once.Do(let) }
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		detach()
		return
	}
	old, oldDetach := t.plan, t.detach
	t.plan, t.detach, t.joined = plan, detach, true
	t.publishLocked()
	t.mu.Unlock()
	if old != nil {
		old.mu.Lock()
		old.shift = nil
		old.mu.Unlock()
		oldDetach()
	}
	plan.mu.Lock()
	plan.shift = t
	plan.mu.Unlock()
}

// push queues seg, which plan cut, to be written; plan's mu is held.
func (t *Timeshift) push(plan *flvPlan, seg flvSeg, init []byte) {
	n := len(seg.data) + len(seg.audio)
	t.qmu.Lock()
	if t.queued+n > shiftQueueBytes {
		t.lost = true
		t.qmu.Unlock()
		return
	}
	t.writes.Add(1)
	t.queue = append(t.queue, shiftItem{plan, seg, init, t.lost})
	t.queued += n
	t.lost = false
	t.qmu.Unlock()
	select {
	case t.wake <- struct{}{}:
	default:
	}
}

// write writes what push queued, until Close.
func (t *Timeshift) write() {
	for {
		select {
		case <-t.done:
			t.qmu.Lock()
			for range t.queue {
				t.writes.Done()
			}
			t.queue = nil
			t.qmu.Unlock()
			return
		case <-t.wake:
		}
		for {
			t.qmu.Lock()
			if len(t.queue) == 0 {
				t.qmu.Unlock()
				break
			}
			it := t.queue[0]
			t.queue[0] = shiftItem{}
			t.queue = t.queue[1:]
			t.queued -= len(it.seg.data) + len(it.seg.audio)
			t.qmu.Unlock()
			if err := t.recordSafe(it); err != nil {
				log.Printf("timeshift: %v", err)
				t.mu.Lock()
				t.err = err
				t.publishLocked()
				t.mu.Unlock()
			}
			t.writes.Done()
		}
	}
}

// recordSafe records it, a panic in it an error: the recording stops,
// the app goes on.
func (t *Timeshift) recordSafe(it shiftItem) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("record: panic: %v", r)
		}
	}()
	return t.record(it)
}

// record writes a segment it, and drops what is now too old or too much.
func (t *Timeshift) record(it shiftItem) error {
	kind := it.plan.shiftKind()
	data, init := it.seg.data, it.init
	if kind.hevcFMP4 {
		// The plan remuxes HEVC as it serves a segment; a recording is
		// served without the plan, so is remuxed now.
		rp, err := it.plan.remuxPlan(it.plan.ctx)
		if err != nil {
			return nil // not yet: the next segment
		}
		if data, err = remuxTSToFMP4(data, uint32(it.seg.seq+1), rp); err != nil {
			return nil
		}
		init = rp.initMP4
	}
	if len(data) == 0 {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	defer t.publishLocked()
	if t.closed || t.err != nil || it.plan != t.plan {
		return nil
	}
	if len(t.segs) > 0 && kind != t.kind {
		// Cut another way, MPEG-TS against fMP4, which one playlist does
		// not mix: what was recorded plays no more with it. An HEVC
		// stream's new configs go on, as fragments' do, with an init of
		// their own (shiftView.playlist).
		t.dropLocked(len(t.segs))
		t.inits = nil
	}
	t.kind = kind
	if it.gap {
		t.joined = true // as after a reconnect: a discontinuity, from a keyframe
	}
	e := shiftEntry{seq: t.nextSeq, at: t.now(), dur: it.seg.dur, disc: it.seg.disc || t.joined && len(t.segs) > 0,
		key: !kind.frag || it.seg.key, audioExt: it.seg.audioExt}
	if init != nil {
		last := len(t.inits) - 1
		if last < 0 || !bytes.Equal(init, t.inits[last]) {
			t.inits = append(t.inits, init)
			e.disc = e.disc || len(t.segs) > 0
		}
		e.init = len(t.inits) - 1
	}
	if t.joined && kind.frag && !e.key {
		return nil // a new plan's fragments play from a keyframe on
	}
	f, err := t.fileFor(int64(len(data) + len(it.seg.audio)))
	if err != nil {
		return err
	}
	// Its place is taken, then it is written without mu, which the proxy
	// serving the views waits on: only this goroutine takes places or
	// drops files, and Close, which closes the file under the write.
	e.chunk, e.off, e.n, e.an = f, f.size, len(data), len(it.seg.audio)
	n := int64(e.n + e.an)
	f.size += n
	f.refs++
	shiftBytes.Add(n)
	t.mu.Unlock()
	_, werr := f.f.WriteAt(data, e.off)
	if werr == nil && e.an > 0 {
		_, werr = f.f.WriteAt(it.seg.audio, e.off+int64(e.n))
	}
	t.mu.Lock()
	if t.closed {
		return nil
	}
	if werr != nil {
		f.refs--
		return werr
	}
	t.segs = append(t.segs, e)
	t.nextSeq++
	t.joined = false
	t.trimLocked()
	return nil
}

// fileFor is the file the next n bytes go to: the last, or a new one once
// it holds shiftChunk.
func (t *Timeshift) fileFor(n int64) (*shiftFile, error) {
	if k := len(t.files); k > 0 && t.files[k-1].size+n <= shiftChunk {
		return t.files[k-1], nil
	}
	if t.dir == "" {
		if err := os.MkdirAll(t.base, 0o700); err != nil {
			return nil, err
		}
		dir, err := os.MkdirTemp(t.base, shiftRoomPrefix+"*")
		if err != nil {
			return nil, err
		}
		t.dir = dir
	}
	for {
		free, ok := diskFree(t.base)
		if !ok || free >= shiftDiskReserve+shiftChunk {
			break
		}
		if len(t.files) < 2 {
			// Its only file would go: the whole recording, for one as
			// short. It stops instead, and says why.
			return nil, ErrShiftDiskFull
		}
		// The oldest file goes, its segments with it, for this one: on
		// a disk staying near full a recording goes round its files.
		first, n := t.files[0], 0
		for n < len(t.segs) && t.segs[n].chunk == first {
			n++
		}
		t.dropLocked(n)
		break
	}
	f, err := os.CreateTemp(t.dir, "*"+shiftSegExt)
	if err != nil {
		return nil, err
	}
	sf := &shiftFile{f: f}
	t.files = append(t.files, sf)
	return sf, nil
}

// trimLocked drops the oldest segments, older than ShiftMaxAge, or while
// every room's recordings are more than shiftMaxBytes; the newest stays.
func (t *Timeshift) trimLocked() {
	now := t.now()
	n := 0
	for n < len(t.segs)-1 && now.Sub(t.segs[n].at) > ShiftMaxAge {
		n++
	}
	t.dropLocked(n)
	// A file goes once its last segment does: drop a file's worth at once.
	for shiftBytes.Load() > shiftMaxBytes && len(t.files) > 1 {
		first := t.files[0]
		n := 0
		for n < len(t.segs) && t.segs[n].chunk == first {
			n++
		}
		if n == len(t.segs) {
			break
		}
		t.dropLocked(n)
	}
}

// dropLocked drops the n oldest segments, and the files left with none.
func (t *Timeshift) dropLocked(n int) {
	if n <= 0 {
		return
	}
	for _, e := range t.segs[:n] {
		if e.disc {
			t.dropDisc++
		}
		e.chunk.refs--
	}
	t.segs = append(t.segs[:0:0], t.segs[n:]...)
	keep := t.files[:0]
	for i, f := range t.files {
		if f.refs > 0 || i == len(t.files)-1 && len(t.segs) > 0 {
			keep = append(keep, f)
			continue
		}
		f.drop()
	}
	clear(t.files[len(keep):])
	t.files = keep
}

func (f *shiftFile) drop() {
	f.f.Close()
	os.Remove(f.f.Name())
	shiftBytes.Add(-f.size)
}

// Err is why t stopped recording, as the disk is near full; nil while
// it records.
func (t *Timeshift) Err() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.err
}

// Recording reports whether t has something to play again.
func (t *Timeshift) Recording() bool { return t.live.Load() }

// publishLocked keeps what Recording and Span read as mu changes it.
func (t *Timeshift) publishLocked() {
	t.live.Store(!t.closed && t.err == nil && t.plan != nil && len(t.segs) > 0)
	if len(t.segs) > 0 {
		t.oldest.Store(t.segs[0].at.UnixNano())
	} else {
		t.oldest.Store(0)
	}
}

// Span is how far back t goes: since its oldest segment was recorded.
func (t *Timeshift) Span() time.Duration {
	oldest := t.oldest.Load()
	if oldest == 0 {
		return 0
	}
	return t.now().Sub(time.Unix(0, oldest))
}

// URL is a live playlist of t, behind the room by behind, for a player to
// open with any of the Open functions. It plays until the next URL or
// Close; the player's release lets go of it sooner.
func (t *Timeshift) URL(behind time.Duration) (string, error) {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return "", errShiftClosed
	}
	old := t.views
	t.views = nil
	t.mu.Unlock()
	for _, token := range old {
		localProxy.dropRoute(token)
	}
	u, token, err := localProxy.registerShift(&shiftView{t: t, behind: behind, start: -1})
	if err != nil {
		return "", err
	}
	t.mu.Lock()
	t.views = append(t.views, token)
	closed := t.closed
	t.mu.Unlock()
	if closed {
		localProxy.dropRoute(token)
		return "", errShiftClosed
	}
	return u, nil
}

// Detach stops recording, letting go of the stream it recorded unless a
// player still plays it: one opened on a line it cannot record, or one
// that failed. What it recorded plays on until Close.
func (t *Timeshift) Detach() { t.detachPlan(nil) }

// ended stops recording plan, whose stream ended (flvPlan.finish): no
// player plays it, the room's having let go of it, so nothing opens it
// again. What it recorded plays until Close; Recording says no more, for
// the window to play the room, not a recording that has stopped.
func (t *Timeshift) ended(plan *flvPlan) { t.detachPlan(plan) }

// detachPlan detaches the plan recording, if it is only, or any for nil.
func (t *Timeshift) detachPlan(only *flvPlan) {
	t.mu.Lock()
	plan, detach := t.plan, t.detach
	if plan == nil || only != nil && plan != only {
		t.mu.Unlock()
		return
	}
	t.plan, t.detach = nil, nil
	t.publishLocked()
	t.mu.Unlock()
	if plan != nil {
		plan.mu.Lock()
		plan.shift = nil
		plan.mu.Unlock()
		detach()
	}
}

// Close stops recording, lets go of the stream it recorded unless a player
// still plays it, and deletes what it wrote.
func (t *Timeshift) Close() {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return
	}
	t.closed = true
	views := t.views
	t.views = nil
	t.mu.Unlock()
	t.Detach()
	t.mu.Lock()
	t.dropLocked(len(t.segs))
	for _, f := range t.files {
		f.drop()
	}
	t.files = nil
	dir := t.dir
	t.publishLocked()
	t.mu.Unlock()
	close(t.done)
	for _, token := range views {
		localProxy.dropRoute(token)
	}
	if dir != "" {
		removeRoom(dir)
	}
}

// Deleting a recording deletes only what one writes: the *.seg files in
// a folder room-* of its own, and that folder once it is empty. Nothing
// else is touched, whatever is put there, and no link is followed.

// shiftRoomPrefix and shiftSegExt name a recording's folder and files.
const (
	shiftRoomPrefix = "room-"
	shiftSegExt     = ".seg"
)

// removeRoom deletes a recording's folder dir: its *.seg files, then it
// if nothing else is left in it.
func removeRoom(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasSuffix(e.Name(), shiftSegExt) {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
	os.Remove(dir) // fails, and leaves it, unless empty
}

// ClearTimeshifts deletes the recordings under base that a run killed or
// crashed left, as removeRoom does each: only folders room-* (not links),
// and base itself once empty.
func ClearTimeshifts(base string) {
	entries, err := os.ReadDir(base)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), shiftRoomPrefix) {
			removeRoom(filepath.Join(base, e.Name()))
		}
	}
	os.Remove(base)
}

// read is entry seq's bytes, or its audio's.
func (t *Timeshift) read(seq int, audio bool) ([]byte, string, bool) {
	t.mu.Lock()
	i := t.indexLocked(seq)
	if i < 0 {
		t.mu.Unlock()
		return nil, "", false
	}
	e := t.segs[i]
	t.mu.Unlock()
	off, n := e.off, e.n
	if audio {
		off, n = e.off+int64(e.n), e.an
	}
	buf := make([]byte, n)
	if _, err := e.chunk.f.ReadAt(buf, off); err != nil {
		return nil, "", false // dropped since
	}
	return buf, e.audioExt, true
}

func (t *Timeshift) indexLocked(seq int) int {
	if len(t.segs) == 0 {
		return -1
	}
	i := seq - t.segs[0].seq // the sequences go on one by one
	if i < 0 || i >= len(t.segs) {
		return -1
	}
	return i
}

// shiftView is a playlist of a Timeshift behind the room by behind, as the
// proxy serves it.
type shiftView struct {
	t      *Timeshift
	behind time.Duration

	mu     sync.Mutex
	start  int  // the sequence the first playlist started at; -1 before it
	listed bool // the first playlist went out
}

// playlist is the view's HLS now: up to its edge, the newest segment
// recorded behind ago, a window as long as the room's own.
func (v *shiftView) playlist(audio bool) (string, bool) {
	t := v.t
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed || len(t.segs) == 0 {
		return "", false
	}
	edgeAt := t.now().Add(-v.behind)
	edge := sort.Search(len(t.segs), func(i int) bool { return t.segs[i].at.After(edgeAt) }) - 1
	edge = max(edge, 0)
	v.mu.Lock()
	first := t.indexLocked(v.start)
	if v.start < 0 {
		first = startAt(t.segs[:edge+1])
		v.start = t.segs[first].seq
	}
	slide := v.listed // the first lists all from its keyframe on, as addFrag keeps it
	v.listed = true
	v.mu.Unlock()
	if first < 0 || first > edge { // dropped since, or ahead: what there is
		first = min(max(first, 0), edge)
	}
	window := flvLiveWindow
	if t.kind.frag {
		window = fragWindow
	}
	if slide {
		first = max(first, edge-window+1)
	}
	// HEVC remuxed lists as fragments do: an init each time its configs
	// change, where the room's own lists the one it started with.
	fake := &flvPlan{live: true, frag: t.kind.frag || t.kind.hevcFMP4, avcRecovery: t.kind.avcRecovery,
		recoveryAudio: t.kind.recoveryAudio, dropDisc: t.dropDisc}
	for i, e := range t.segs[:edge+1] {
		if i < first {
			if e.disc {
				fake.dropDisc++
			}
			continue
		}
		s := flvSeg{seq: e.seq, dur: e.dur, disc: e.disc, key: e.key, init: e.init, audioExt: e.audioExt}
		if e.an > 0 {
			s.audio = shiftAudioMark
		}
		fake.segs = append(fake.segs, s)
	}
	return fake.playlist(audio), true
}

// shiftAudioMark stands, in the segments a view lists, for the audio there
// is of a segment, whose bytes stay on disk.
var shiftAudioMark = []byte{0}

// startAt is where a view's first playlist starts in segs, which end at its
// edge: the newest keyframe with shiftHold after it, else the oldest.
func startAt(segs []shiftEntry) int {
	var after int64
	start := -1
	for i := len(segs) - 1; i >= 0; i-- {
		after += segs[i].dur
		if segs[i].key {
			start = i
			if after >= shiftHold {
				break
			}
		}
	}
	return max(start, 0)
}

// serve serves the view's playlists and segments, as flvPlan.serve does
// the room's.
func (v *shiftView) serve(w http.ResponseWriter, r *http.Request, leaf string) {
	t := v.t
	t.mu.Lock()
	kind, closed := t.kind, t.closed
	t.mu.Unlock()
	if closed {
		http.NotFound(w, r)
		return
	}
	if kind.recoveryAudio && leaf == "stream.m3u8" {
		serveBytesWithRange(w, r, "application/vnd.apple.mpegurl", []byte(avcRecoveryMaster))
		return
	}
	audio := kind.recoveryAudio && leaf == "audio.m3u8"
	if leaf == "stream.m3u8" || kind.recoveryAudio && leaf == "video.m3u8" || audio {
		list, ok := v.playlist(audio)
		if !ok {
			http.Error(w, "media: nothing recorded", http.StatusBadGateway)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		serveBytesWithRange(w, r, "application/vnd.apple.mpegurl", []byte(list))
		return
	}
	if n, ok := initLeaf(leaf); ok || leaf == "flv/init.mp4" && kind.hevcFMP4 {
		t.mu.Lock()
		var init []byte
		if n < len(t.inits) {
			init = t.inits[n]
		}
		t.mu.Unlock()
		if init == nil {
			http.NotFound(w, r)
			return
		}
		serveBytesWithRange(w, r, "video/mp4", init)
		return
	}
	name, ok := strings.CutPrefix(leaf, "flv/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	ext, wantAudio := ".ts", false
	if kind.hevcFMP4 || kind.frag || kind.avcRecovery {
		ext = ".m4s"
	}
	for _, suffix := range []string{recoveryAudioTS, recoveryAudioMP2} {
		if kind.recoveryAudio && strings.HasSuffix(name, suffix) {
			ext, wantAudio = suffix, true
		}
	}
	name, ok = strings.CutSuffix(name, ext)
	seq, err := strconv.Atoi(name)
	if !ok || err != nil || seq < 0 {
		http.NotFound(w, r)
		return
	}
	data, audioExt, found := t.read(seq, wantAudio)
	if !found || len(data) == 0 || wantAudio && audioExt != ext {
		http.NotFound(w, r)
		return
	}
	ct := "video/mp2t"
	switch {
	case ext == recoveryAudioMP2:
		ct = "audio/mpeg"
	case ext == ".m4s":
		ct = "video/mp4"
	}
	serveBytesWithRange(w, r, ct, data)
}

// registerShift serves v at a route of its own.
func (p *streamProxy) registerShift(v *shiftView) (string, string, error) {
	if err := p.ensureStarted(); err != nil {
		return "", "", err
	}
	token, err := newRouteToken()
	if err != nil {
		return "", "", err
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.mu.Lock()
	p.routes[token] = &proxyRoute{addr: p.addr, ctx: ctx, cancel: cancel, shift: v}
	p.mu.Unlock()
	return fmt.Sprintf("http://%s/s/%s/stream.m3u8", p.addr, token), token, nil
}

// dropRoute takes route token away.
func (p *streamProxy) dropRoute(token string) {
	p.mu.Lock()
	r := p.routes[token]
	delete(p.routes, token)
	p.mu.Unlock()
	if r != nil {
		r.cancel()
	}
}

// shiftRoute is the token of the view source names, a URL of a
// Timeshift's, which a player opens as it is.
func (p *streamProxy) shiftRoute(source string) (string, bool) {
	r := p.routeOf(source)
	if r == nil || r.shift == nil {
		return "", false
	}
	u, err := url.Parse(source)
	if err != nil {
		return "", false
	}
	token, _, _ := strings.Cut(strings.TrimPrefix(u.Path, "/s/"), "/")
	return token, true
}
