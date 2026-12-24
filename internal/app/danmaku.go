package app

import (
	"context"
	"math"
	"slices"
	"sort"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

const (
	danmakuScroll = 8 * time.Second // how long a scrolling comment crosses the picture
	danmakuStill  = 4 * time.Second // how long a top or bottom one stays
	danmakuSize   = 22
	danmakuLane   = 30
	// danmakuTop is the band along the top of the picture left clear, where
	// the HUD's title and buttons sit (hudTop), so a click meant for them
	// does not catch a comment instead.
	danmakuTop = 56
	danmakuGap = 16 // room left behind a scrolling comment before the next one in its lane
)

// danmakuPrefs is 设置's 弹幕, shared by every platform's live and video
// windows; the zero value is the default look.
type danmakuPrefs struct {
	Hide    bool     `json:"hide,omitempty"`    // new windows open with danmaku off
	Opacity float64  `json:"opacity,omitempty"` // 0 is 0.9
	Scale   float64  `json:"scale,omitempty"`   // font size against danmakuSize; 0 is 1
	Speed   float64  `json:"speed,omitempty"`   // against danmakuScroll; 0 is 1
	Area    float64  `json:"area,omitempty"`    // share of the picture scrolling ones use; 0 is 0.75
	Block   []string `json:"block,omitempty"`   // words whose danmaku are not shown (dmfilter.go)
	Merge   bool     `json:"merge,omitempty"`   // the same words within dmMergeWithin shown once
	Density float64  `json:"density,omitempty"` // scrolling ones on screen per lane at most; 0 is no limit
	Font    string   `json:"font,omitempty"`    // family; "" the app's
	Edge    float64  `json:"edge,omitempty"`    // 描边类型: edgeStroke, edgeHeavy or edgeShadow

	// 按类型屏蔽: the kinds not shown, as B 站's.
	HideScroll bool `json:"hideScroll,omitempty"`
	HideTop    bool `json:"hideTop,omitempty"`
	HideBottom bool `json:"hideBottom,omitempty"`
	HideColor  bool `json:"hideColor,omitempty"`

	NoSelect bool `json:"noSelect,omitempty"` // danmaku cannot be picked by the pointer (dmHover): it goes through to the picture
}

// 描边类型, as B 站's: what sets danmaku off the picture.
const (
	edgeStroke = 0 // 描边: an outline
	edgeHeavy  = 1 // 重墨: a thick outline in a heavy blurred shadow
	edgeShadow = 2 // 45°投影: a hard shadow down and to the right
)

// densityAll is 弹幕密度's 不限.
const densityAll = 9

// limit is how many scrolling ones may be on screen at once in lanes
// lanes, or 0 for any number.
func (s *danmakuPrefs) limit(lanes int) int {
	if s.Density <= 0 || s.Density >= densityAll {
		return 0
	}
	return lanes * int(s.Density)
}

// hidden reports whether 按类型屏蔽 hides a danmaku of mode (1 scrolls, 4
// bottom, 5 top; a live room's all scroll) in color.
func (s *danmakuPrefs) hidden(mode int, color uint32) bool {
	switch {
	case mode == 4 && s.HideBottom, mode == 5 && s.HideTop, mode != 4 && mode != 5 && s.HideScroll:
		return true
	}
	return s.HideColor && color != 0xFFFFFF && color != 0
}

func orDefault(v, def float64) float64 {
	if v <= 0 {
		return def
	}
	return v
}

func (s *danmakuPrefs) opacity() float32 { return float32(orDefault(s.Opacity, 0.9)) }
func (s *danmakuPrefs) size() float32    { return danmakuSize * float32(orDefault(s.Scale, 1)) }
func (s *danmakuPrefs) lane() float32    { return danmakuLane * float32(orDefault(s.Scale, 1)) }
func (s *danmakuPrefs) area() float32    { return float32(orDefault(s.Area, 0.75)) }

// scroll is how long a scrolling comment takes to cross the picture.
func (s *danmakuPrefs) scroll() time.Duration {
	return time.Duration(float64(danmakuScroll) / orDefault(s.Speed, 1))
}

// lanes is how many lanes of lane height fit in area of h below danmakuTop.
func (s *danmakuPrefs) lanes(h float32) int {
	return max(1, int(max(0, h-danmakuTop)*s.area()/s.lane()))
}

// laneY is where lane of lanes starts in r: below danmakuTop.
func (s *danmakuPrefs) laneY(r ui.Rect, lane, lanes int) float32 {
	return r.Y + danmakuTop + float32(lane%lanes)*s.lane()
}

// danmakuLayer flies a part's danmaku over the picture, reading its
// segments as playback reaches them.
type danmakuLayer struct {
	ctx     context.Context // its reads end with it, as its window closes
	p       vod.Provider
	partID  string
	segs    map[int][]vod.Danmaku // by segment index, sorted by time
	dups    map[int][]bool        // each of segs that repeats one before it (repeats)
	loading map[int]bool
	update  func(func()) // runs on the window's main thread
	on      bool
	style   *danmakuPrefs           // the App's, read each frame so 设置 shows at once
	still   map[stillKey]int        // the lane each showing top or bottom one took as it came
	scrolls map[stillKey]scrollSlot // where and when each flying scrolling one set off
	late    time.Duration           // the most any flying set off after it came, held a while maybe
	mine    map[vod.Danmaku]bool    // those sent from here, framed and never left out
	hov     dmHover
	fly     dmFly   // shows them over a player's layer
	clock   dmClock // how fast the video runs, for those
	paused  bool    // as last painted: the video stood still, and so do its danmaku, on whole pixels

	texts dmTexts         // the text of those showing, shaped
	filt  dmFilter        // what shown was worked out for
	shown map[int][]uint8 // whether each of segs shows, dmHidden…, by segment

	// Kept from frame to frame rather than made again in each.
	due             []vod.Danmaku
	dueKeys         []stillKey
	dueMine         []bool
	stillLane       []int
	stillNext       map[stillKey]int
	stillUsed       map[[2]int]bool
	slots, scrollAt []scrollSlot
	slotOf          []int
	scrollsNext     map[stillKey]scrollSlot
}

// stillKey is a comment: its segment and index in it.
type stillKey struct{ seg, i int }

func newDanmakuLayer(ctx context.Context, p vod.Provider, partID string, style *danmakuPrefs, update func(func())) *danmakuLayer {
	return &danmakuLayer{ctx: ctx, p: p, partID: partID, segs: map[int][]vod.Danmaku{}, dups: map[int][]bool{}, loading: map[int]bool{}, still: map[stillKey]int{}, scrolls: map[stillKey]scrollSlot{}, mine: map[vod.Danmaku]bool{}, update: update, on: true, style: style,
		shown: map[int][]uint8{}, stillNext: map[stillKey]int{}, stillUsed: map[[2]int]bool{}, scrollsNext: map[stillKey]scrollSlot{}}
}

// want reads segment i if it is not read or reading.
func (d *danmakuLayer) want(i int) {
	if i < 0 || d.loading[i] {
		return
	}
	if _, ok := d.segs[i]; ok {
		return
	}
	d.loading[i] = true
	p, part := d.p, d.partID
	go func() {
		ds, _ := p.DanmakuSegment(d.ctx, part, i)
		sort.Slice(ds, func(a, b int) bool { return ds[a].At < ds[b].At })
		dups := repeats(ds)
		d.update(func() {
			d.segs[i] = ds // a failed segment stays empty rather than asked again each frame
			d.dups[i] = dups
			d.loading[i] = false
		})
	}()
}

// dmClock is how fast a video's clock runs against the real one, as its
// danmaku see it: 0 while it waits, as when it loads, and as measured
// otherwise, the speed asked for not always being the one it plays at.
type dmClock struct {
	pos  time.Duration
	at   time.Time
	rate float32
}

// note tells the video stood at pos at now, playing or not.
func (k *dmClock) note(pos time.Duration, now time.Time, playing bool) {
	gap := now.Sub(k.at)
	if gap < flyEvery/2 && playing && k.rate > 0 {
		return // too close to the last to tell
	}
	moved := pos - k.pos
	last := k.rate
	k.pos, k.at = pos, now
	switch {
	case !playing:
		k.rate = 0
	case gap <= 0 || gap > 2*time.Second || moved < 0 || moved > 6*gap: // the first, or a seek
		k.rate = max(last, 0)
		if last == 0 && gap > 2*time.Second {
			k.rate = 1
		}
	default:
		r := float32(moved) / float32(gap)
		// The speeds there are, 0 among them, a look's jitter taken off.
		if near := float32(math.Round(float64(r)*4) / 4); r-near < 0.1 && near-r < 0.1 {
			r = near
		}
		k.rate = r
	}
}

// frameAsker is what asks for the next frame of a drawing that moves: a
// *ui.Painter.
type frameAsker interface {
	AnimationFrame()
	AnimationFrameRate(fps float32)
	Accelerated() bool
}

// dmMemoryFrameRate is how often danmaku are drawn where the frame draws in
// memory, without a GPU, where each frame costs the CPU.
const dmMemoryFrameRate = 60

// askDanmakuFrame asks for the frame after this one while danmaku fly: at
// each of the display's refreshes, 120 a second on ProMotion and most
// high-refresh displays, as browsers and danmaku engines draw theirs. Text
// the eye follows across the picture judders at fewer (60 a second moved
// them some 6 pixels a frame, which tires the eyes), and on a GPU a frame
// of them costs little. Drawn in memory, at dmMemoryFrameRate.
func askDanmakuFrame(p frameAsker) {
	if p.Accelerated() {
		p.AnimationFrame()
	} else {
		p.AnimationFrameRate(dmMemoryFrameRate)
	}
}

// view draws the comments due at the playing position over the whole of
// its parent; the one under the pointer stops, with its bar (dmHover).
// Only the layer is painted again as they fly (askDanmakuFrame), reading
// pos and playing as it paints: the window's view is not built again for
// them, so what it was built with may be out of date.
func (d *danmakuLayer) view(c *ui.Context, pos func() time.Duration, playing func() bool, host dmHost) {
	if !d.on {
		d.hov.release()
		d.fly.stop()
		return
	}
	st := d.style
	layer := ui.Box(c.Key("danmaku")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Clip()
	if released, key, at := d.hov.track(d.hov.catcher(c, layer, !st.NoSelect)); released {
		// Let go of, it sets off again from where it stopped.
		if sl, ok := d.scrolls[key]; ok && sl.lane >= 0 {
			f := resume(at.X, sl.w, d.hov.size.W)
			sl.start = pos() - time.Duration(float64(f)*float64(st.scroll()))
			d.scrolls[key] = sl
		}
	}
	look := func(p *ui.Painter, r ui.Rect) time.Duration {
		d.paused = !playing()
		at := pos()
		d.clock.note(at, time.Now(), !d.paused)
		return d.paint(p, r, at)
	}
	// Over a player's layer they fly by themselves, looked at between
	// frames; else each frame paints them.
	var tick func()
	tick = func() {
		if d.fly.box.W <= 0 {
			return // not laid out yet: the frame that is looks
		}
		wait := look(nil, d.fly.box)
		switch {
		case d.paused:
		case wait < 100*time.Millisecond:
			d.fly.wake(flyEvery)
		default:
			d.fly.wake(min(wait/4, time.Second)) // as below
		}
	}
	d.fly.over(host.surf, c.Zoom(), tick)
	layer.Draw(func(p *ui.Painter, r ui.Rect) {
		if d.fly.flying() {
			d.fly.box = r
			tick()
			return
		}
		wait := look(p, r)
		switch {
		case !playing():
		case wait < 100*time.Millisecond:
			askDanmakuFrame(p)
		default:
			// None flying: painted again as the next comes, a quarter of
			// the wait on (it is the video's time, which may run at 3×), or
			// to read the segment after, as nothing else may wake a quiet
			// window (nativeSurface.picture).
			p.After(min(wait/4, time.Second))
		}
	})
	d.hov.barView(c, host) // over the layer, which paints over what it holds
}

// dmFilter is what decides which danmaku show, as shown last worked it
// out: a change works it out again.
type dmFilter struct {
	block                                  []string
	merge, hideScroll, hideTop, hideBottom bool
	hideColor                              bool
	mine                                   int // how many were sent from here
}

func (f *dmFilter) same(st *danmakuPrefs, mine int) bool {
	return f.merge == st.Merge && f.hideScroll == st.HideScroll && f.hideTop == st.HideTop && f.hideBottom == st.HideBottom &&
		f.hideColor == st.HideColor && f.mine == mine && slices.Equal(f.block, st.Block)
}

// Whether a danmaku of a segment shows (dmFilter).
const (
	dmHidden = iota
	dmShown
	dmMine // sent from here: framed, and never left out
)

// shownIn is whether each of segment j's danmaku shows, worked out once
// for its danmaku and the filter.
func (d *danmakuLayer) shownIn(j int, st *danmakuPrefs) []uint8 {
	seg, dups := d.segs[j], d.dups[j]
	v := d.shown[j]
	if len(v) == len(seg) {
		return v
	}
	v = make([]uint8, len(seg))
	for k, dm := range seg {
		switch {
		case d.mine[dm]:
			v[k] = dmMine
		case st.Merge && k < len(dups) && dups[k], st.blocked(dm.Text, ""), st.hidden(dm.Mode, dm.Color):
			v[k] = dmHidden
		default:
			v[k] = dmShown
		}
	}
	d.shown[j] = v
	return v
}

// paint draws the comments due at pos in r, reporting how long until one
// shows: 0 while any is on screen or waiting for a lane.
func (d *danmakuLayer) paint(p *ui.Painter, r ui.Rect, pos time.Duration) time.Duration {
	st := d.style
	seg := d.p.DanmakuSegmentLength()
	i := int(pos / seg)
	d.want(i)
	if pos%seg > seg-30*time.Second {
		d.want(i + 1)
	}
	if !d.filt.same(st, len(d.mine)) {
		d.filt = dmFilter{block: slices.Clone(st.Block), merge: st.Merge, hideScroll: st.HideScroll, hideTop: st.HideTop,
			hideBottom: st.HideBottom, hideColor: st.HideColor, mine: len(d.mine)}
		clear(d.shown)
	}
	scroll, size, laneH, alpha := st.scroll(), st.size(), st.lane(), st.opacity()
	d.texts.begin(st, size, alpha)
	held := func(k stillKey) bool { return d.hov.on && d.hov.held == k }
	due, dueKeys, dueMine := d.due[:0], d.dueKeys[:0], d.dueMine[:0]
	back := max(scroll+max(danmakuWait(scroll), d.late), danmakuStill)
	for _, j := range []int{i - 1, i} {
		seg := d.segs[j]
		shown := d.shownIn(j, st)
		// Sorted by time: skip those long gone rather than walk them each frame.
		from := sort.Search(len(seg), func(k int) bool { return pos-seg[k].At < back })
		for k, dm := range seg[from:] {
			age := pos - dm.At
			if age < 0 {
				break
			}
			show := shown[from+k]
			if show == dmHidden {
				continue
			}
			key := stillKey{j, from + k}
			keep := age < danmakuStill
			if !isStill(dm) {
				keep = age < scroll+danmakuWait(scroll) // it may wait for a lane
				if sl, ok := d.scrolls[key]; ok && sl.lane >= 0 {
					keep = pos-sl.start < scroll
				}
			}
			if keep || held(key) {
				due = append(due, dm)
				dueKeys = append(dueKeys, key)
				dueMine = append(dueMine, show == dmMine)
			}
		}
	}
	d.due, d.dueKeys, d.dueMine = due, dueKeys, dueMine
	// A top or bottom one keeps the lane it came in on until it goes, so
	// those below do not move up as one above ends; a new one takes the
	// first lane free.
	stillLane := slices.Grow(d.stillLane[:0], len(due))[:len(due)]
	d.stillLane = stillLane
	kept := d.stillNext
	clear(kept)
	used := d.stillUsed
	clear(used)
	for n, k := range dueKeys {
		if l, ok := d.still[k]; ok && isStill(due[n]) {
			kept[k], stillLane[n] = l, l
			used[[2]int{due[n].Mode, l}] = true
		}
	}
	for n, k := range dueKeys {
		if _, ok := kept[k]; ok || !isStill(due[n]) {
			continue
		}
		l := 0
		for used[[2]int{due[n].Mode, l}] {
			l++
		}
		kept[k], stillLane[n] = l, l
		used[[2]int{due[n].Mode, l}] = true
	}
	d.still, d.stillNext = kept, d.still

	d.hov.hits = d.hov.hits[:0]
	lanes := st.lanes(r.H)
	// A scrolling one takes its lane, and when it sets off, as it comes
	// and keeps them.
	slots, slotOf := d.slots[:0], d.slotOf[:0] // slotOf: the index in due of each of slots
	for n, dm := range due {
		if isStill(dm) {
			continue
		}
		sl, ok := d.scrolls[dueKeys[n]]
		if !ok {
			sl = scrollSlot{at: dm.At, w: d.texts.get(dm.Text, dm.Color).w, lane: laneUnset, mine: dueMine[n]}
		}
		slots = append(slots, sl)
		slotOf = append(slotOf, n)
	}
	d.slots, d.slotOf = slots, slotOf
	placeScrolling(slots, lanes, r.W, scroll, st.limit(lanes))
	scrollAt := slices.Grow(d.scrollAt[:0], len(due))[:len(due)]
	d.scrollAt = scrollAt
	flying := d.scrollsNext
	clear(flying)
	d.late = 0
	for m, sl := range slots {
		scrollAt[slotOf[m]] = sl
		flying[dueKeys[slotOf[m]]] = sl
		d.late = max(d.late, sl.start-sl.at)
	}
	d.scrolls, d.scrollsNext = flying, d.scrolls
	for n, dm := range due {
		key := dueKeys[n]
		t := d.texts.get(dm.Text, dm.Color)
		w := t.w
		var x, y float32
		switch dm.Mode {
		case 5: // top
			x, y = r.X+(r.W-w)/2, st.laneY(r, stillLane[n], lanes)
		case 4: // bottom
			x, y = r.X+(r.W-w)/2, r.Y+r.H-laneH-4-float32(stillLane[n]%lanes)*laneH
		default:
			sl := scrollAt[n]
			f := float32(pos-sl.start) / float32(scroll)
			switch {
			case sl.lane < 0:
				continue // dropped
			case held(key):
				x = r.X + d.hov.r.X // stopped where the pointer caught it
			case f < 0 || f >= 1:
				continue // waiting for its lane, or gone
			default:
				x = r.X + r.W - f*(r.W+w)
			}
			y = st.laneY(r, sl.lane, lanes)
		}
		moving := !isStill(dm) && !held(key) && !d.paused
		var speed float32
		if d.fly.flying() {
			if moving {
				speed = (r.W + w) / float32(scroll.Seconds()) * d.clock.rate
			}
			d.fly.items = append(d.fly.items, dmDrawn{key: key, t: t, x: x - r.X, y: y - r.Y, speed: speed, alpha: alpha, mine: dueMine[n], held: held(key)})
		} else {
			drawDanmaku(p, x, y, t, alpha, dueMine[n], held(key), moving)
		}
		d.hov.draw(r, ui.Rect{X: x, Y: y, W: t.w, H: t.h}, speed, key, dm.Text, "")
	}
	if d.fly.flying() {
		d.fly.show(time.Now())
	}
	if len(due) > 0 {
		return 0
	}
	return d.next(pos)
}

// next is how long after pos the next comment comes, in its segment or
// the one after as read, or a long while for none.
func (d *danmakuLayer) next(pos time.Duration) time.Duration {
	i := int(pos / d.p.DanmakuSegmentLength())
	for _, seg := range [][]vod.Danmaku{d.segs[i], d.segs[i+1]} {
		k := sort.Search(len(seg), func(k int) bool { return seg[k].At >= pos })
		if k < len(seg) {
			return seg[k].At - pos
		}
	}
	return time.Hour
}

func isStill(dm vod.Danmaku) bool { return dm.Mode == 4 || dm.Mode == 5 }

const (
	laneUnset   = -1 // not yet given a lane
	laneDropped = -2 // every lane stayed busy past danmakuWait, so not shown
)

// danmakuWait is the longest a scrolling comment waits for a lane to clear
// before it is dropped: a quarter of its crossing, 2 s at the usual speed.
func danmakuWait(scroll time.Duration) time.Duration { return scroll / 4 }

// scrollSlot is a scrolling comment: when it came, its width, its lane and
// when it set off along it, which may be a little after it came.
type scrollSlot struct {
	at    time.Duration
	w     float32
	lane  int
	start time.Duration
	mine  bool // sent from here: never left out
}

// placeScrolling gives each of slots, in order of coming, that has no lane
// yet the first lane it can set off along at once without overlapping the
// last comment there, or catching it up before it leaves a picture width
// wide; when every lane is busy, the lane that clears soonest, setting off
// as it does, so long as that is within danmakuWait. Past that it is
// dropped rather than piled on another, as it is past 弹幕密度's limit (0
// for none; see crowded). One's own is never dropped: it sets
// off at once in the lane that clears soonest, over another if it must.
func placeScrolling(slots []scrollSlot, lanes int, width float32, scroll time.Duration, limit int) {
	tails := make([]*scrollSlot, lanes) // the last to set off along each lane
	for i := range slots {
		s := &slots[i]
		if s.lane == laneUnset {
			s.lane, s.start = laneDropped, s.at
			if limit > 0 && !s.mine && crowded(slots[:i], s.at, scroll, limit) {
				continue
			}
			best, bestAt := -1, time.Duration(0)
			for l, t := range tails {
				at := s.at
				if t != nil {
					at = max(at, clearAt(t, s.w, width, scroll))
				}
				if best < 0 || at < bestAt {
					best, bestAt = l, at
				}
				if at == s.at {
					break
				}
			}
			switch {
			case best >= 0 && bestAt-s.at <= danmakuWait(scroll):
				s.lane, s.start = best, bestAt
			case best >= 0 && s.mine:
				s.lane = best
			}
		}
		if s.lane >= 0 {
			if l := s.lane % lanes; tails[l] == nil || s.start >= tails[l].start {
				tails[l] = s
			}
		}
	}
}

// crowded reports whether one coming at at is past limit, given slots
// placed before it: limit on screen at once, and, so that a busy room does
// not fill the screen in a burst, leave nothing for a whole crossing and
// then fill it again as that burst leaves together, a quarter of limit
// setting off in any quarter of a crossing, spreading those kept evenly.
func crowded(slots []scrollSlot, at, scroll time.Duration, limit int) bool {
	window, burst := scroll/4, (limit+3)/4
	on, recent := 0, 0
	for _, s := range slots {
		if s.lane < 0 || s.start+scroll <= at {
			continue
		}
		on++
		if s.start > at-window {
			recent++
		}
	}
	return on >= limit || recent >= burst
}

// clearAt is the soonest one w wide may set off along the lane t set off
// along: once t has moved clear of the right edge, and late enough that,
// faster the wider it is, it does not reach the left edge before t leaves.
func clearAt(t *scrollSlot, w, width float32, scroll time.Duration) time.Duration {
	f := max((t.w+danmakuGap)/(width+t.w), w/(width+w))
	return t.start + time.Duration(float64(f)*float64(scroll))
}
