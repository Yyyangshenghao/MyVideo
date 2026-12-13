package app

import (
	"context"
	"sort"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

const (
	danmakuScroll = 8 * time.Second // how long a scrolling comment crosses the picture
	danmakuStill  = 4 * time.Second // how long a top or bottom one stays
	danmakuSize   = 22
	danmakuLane   = 30
	danmakuGap    = 16 // room left behind a scrolling comment before the next one in its lane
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

// lanes is how many lanes of lane height fit in area of h.
func (s *danmakuPrefs) lanes(h float32) int { return max(1, int(h*s.area()/s.lane())) }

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
	style   *danmakuPrefs    // the App's, read each frame so 设置 shows at once
	still   map[stillKey]int // the lane each showing top or bottom one took as it came
	scrolls map[stillKey]int // the lane each flying scrolling one took, or laneDropped
}

// stillKey is a comment: its segment and index in it.
type stillKey struct{ seg, i int }

func newDanmakuLayer(ctx context.Context, p vod.Provider, partID string, style *danmakuPrefs, update func(func())) *danmakuLayer {
	return &danmakuLayer{ctx: ctx, p: p, partID: partID, segs: map[int][]vod.Danmaku{}, dups: map[int][]bool{}, loading: map[int]bool{}, still: map[stillKey]int{}, scrolls: map[stillKey]int{}, update: update, on: true, style: style}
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

// view draws the comments due at pos over the whole of its parent.
func (d *danmakuLayer) view(c *ui.Context, pos time.Duration, playing bool) {
	if !d.on {
		return
	}
	seg := d.p.DanmakuSegmentLength()
	i := int(pos / seg)
	d.want(i)
	if pos%seg > seg-30*time.Second {
		d.want(i + 1)
	}
	st := d.style
	scroll, size, laneH := st.scroll(), st.size(), st.lane()
	var due []vod.Danmaku
	var dueKeys []stillKey // beside due
	for _, j := range []int{i - 1, i} {
		seg, dups := d.segs[j], d.dups[j]
		// Sorted by time: skip those long gone rather than walk them each frame.
		from := sort.Search(len(seg), func(k int) bool { return pos-seg[k].At < max(scroll, danmakuStill) })
		for k, dm := range seg[from:] {
			age := pos - dm.At
			if age < 0 {
				break
			}
			if st.Merge && from+k < len(dups) && dups[from+k] || st.blocked(dm.Text, "") {
				continue
			}
			life := scroll
			if isStill(dm) {
				life = danmakuStill
			}
			if age < life {
				due = append(due, dm)
				dueKeys = append(dueKeys, stillKey{j, from + k})
			}
		}
	}
	// A top or bottom one keeps the lane it came in on until it goes, so
	// those below do not move up as one above ends; a new one takes the
	// first lane free.
	stillLane := make([]int, len(due))
	kept := map[stillKey]int{}
	used := map[[2]int]bool{} // mode, lane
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
	d.still = kept
	if playing {
		c.AnimationFrame()
	}
	alpha := st.opacity()
	ui.Box(c.Key("danmaku")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().Clip().Draw(func(p *ui.Painter, r ui.Rect) {
		lanes := st.lanes(r.H)
		// A scrolling one takes its lane as it sets off and keeps it.
		var slots []scrollSlot
		var slotOf []int // the index in due of each of slots
		for n, dm := range due {
			if isStill(dm) {
				continue
			}
			l, ok := d.scrolls[dueKeys[n]]
			if !ok {
				l = laneUnset
			}
			slots = append(slots, scrollSlot{at: dm.At, w: textWidth(dm.Text, size), lane: l})
			slotOf = append(slotOf, n)
		}
		placeScrolling(slots, lanes, r.W, scroll)
		scrollLane := make([]int, len(due))
		flying := make(map[stillKey]int, len(slots))
		for m, sl := range slots {
			scrollLane[slotOf[m]] = sl.lane
			flying[dueKeys[slotOf[m]]] = sl.lane
		}
		d.scrolls = flying
		for n, dm := range due {
			w := textWidth(dm.Text, size)
			var x, y float32
			switch dm.Mode {
			case 5: // top
				x, y = r.X+(r.W-w)/2, r.Y+4+float32(stillLane[n]%lanes)*laneH
			case 4: // bottom
				x, y = r.X+(r.W-w)/2, r.Y+r.H-laneH-4-float32(stillLane[n]%lanes)*laneH
			default:
				if scrollLane[n] < 0 {
					continue // every lane was busy as it came
				}
				f := float32(pos-dm.At) / float32(scroll)
				x = r.X + r.W - f*(r.W+w)
				y = r.Y + 4 + float32(scrollLane[n]%lanes)*laneH
			}
			drawDanmaku(p, x, y, dm.Text, size, dm.Color, alpha)
		}
	})
}

func isStill(dm vod.Danmaku) bool { return dm.Mode == 4 || dm.Mode == 5 }

// drawDanmaku draws s at (x, y) in color 0xRRGGBB, outlined so that it
// reads over any picture: dark around light text, light around dark.
func drawDanmaku(p *ui.Painter, x, y float32, s string, size float32, color uint32, alpha float32) {
	r, g, b := uint8(color>>16), uint8(color>>8), uint8(color)
	edge := ui.RGBA(0, 0, 0, alpha*0.85)
	if 299*int(r)+587*int(g)+114*int(b) < 60000 { // under about a quarter bright
		edge = ui.RGBA(255, 255, 255, alpha*0.85)
	}
	p.RichText(x, y, 0, ui.Span{Text: s, Size: size, Color: ui.RGBA(r, g, b, alpha), Stroke: ui.NewTextStroke(max(1, size*0.07), edge)})
}

const (
	laneUnset   = -1 // not yet given a lane
	laneDropped = -2 // came when every lane was busy, so not shown
)

// scrollSlot is a scrolling comment: when it set off, its width, and its lane.
type scrollSlot struct {
	at   time.Duration
	w    float32
	lane int
}

// placeScrolling gives each of slots, in order of setting off, that has no
// lane yet the first lane where it neither overlaps the last comment there
// nor catches it up before it leaves a picture width wide; when there is
// none it is dropped rather than piled on another.
func placeScrolling(slots []scrollSlot, lanes int, width float32, scroll time.Duration) {
	type tail struct {
		at  time.Duration
		w   float32
		set bool
	}
	tails := make([]tail, lanes)
	for i := range slots {
		s := &slots[i]
		if s.lane == laneUnset {
			s.lane = laneDropped
			for l, t := range tails {
				if !t.set || follows(t.at, t.w, s.at, s.w, width, scroll) {
					s.lane = l
					break
				}
			}
		}
		if s.lane >= 0 {
			tails[s.lane%lanes] = tail{s.at, s.w, true}
		}
	}
}

// follows reports whether a comment w1 wide setting off at at1 can go in
// the lane of one w0 wide that set off at at0: the first has moved clear
// of the right edge, and the second, faster the wider it is, does not
// reach the left edge before the first has left it.
func follows(at0 time.Duration, w0 float32, at1 time.Duration, w1, width float32, scroll time.Duration) bool {
	f := float32(at1-at0) / float32(scroll)
	if f >= 1 {
		return true
	}
	if f*(width+w0) < w0+danmakuGap {
		return false
	}
	return (1-f)*(width+w1) <= width
}

// textWidth estimates s's width at size: wide for CJK, narrow for Latin.
func textWidth(s string, size float32) float32 {
	var w float32
	for _, r := range s {
		if r < 0x2E80 {
			w += size * 0.55
		} else {
			w += size
		}
	}
	if w == 0 {
		w = float32(utf8.RuneCountInString(s)) * size
	}
	return w
}
