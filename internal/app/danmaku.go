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
}

// stillKey is a top or bottom comment: its segment and index in it.
type stillKey struct{ seg, i int }

func newDanmakuLayer(ctx context.Context, p vod.Provider, partID string, style *danmakuPrefs, update func(func())) *danmakuLayer {
	return &danmakuLayer{ctx: ctx, p: p, partID: partID, segs: map[int][]vod.Danmaku{}, dups: map[int][]bool{}, loading: map[int]bool{}, still: map[stillKey]int{}, update: update, on: true, style: style}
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
	var dueKeys []stillKey // beside due; seg -1 for scrolling ones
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
			life, key := scroll, stillKey{-1, 0}
			if dm.Mode == 4 || dm.Mode == 5 {
				life, key = danmakuStill, stillKey{j, from + k}
			}
			if age < life {
				due = append(due, dm)
				dueKeys = append(dueKeys, key)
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
		if l, ok := d.still[k]; ok && k.seg >= 0 {
			kept[k], stillLane[n] = l, l
			used[[2]int{due[n].Mode, l}] = true
		}
	}
	for n, k := range dueKeys {
		if _, ok := kept[k]; ok || k.seg < 0 {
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
		for n, dm := range due {
			col := ui.RGBA(uint8(dm.Color>>16), uint8(dm.Color>>8), uint8(dm.Color), alpha)
			shadow := ui.RGBA(0, 0, 0, alpha/2)
			w := textWidth(dm.Text, size)
			var x, y float32
			switch dm.Mode {
			case 5: // top
				x, y = r.X+(r.W-w)/2, r.Y+4+float32(stillLane[n]%lanes)*laneH
			case 4: // bottom
				x, y = r.X+(r.W-w)/2, r.Y+r.H-laneH-4-float32(stillLane[n]%lanes)*laneH
			default:
				f := float32(pos-dm.At) / float32(scroll)
				x = r.X + r.W - f*(r.W+w)
				// A lane from the comment itself, so that it keeps it frame to frame.
				y = r.Y + 4 + float32(lane(dm, lanes))*laneH
			}
			p.Text(x+1, y+1, dm.Text, size, shadow)
			p.Text(x, y, dm.Text, size, col)
		}
	})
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

// lane is a stable lane for dm among n.
func lane(dm vod.Danmaku, n int) int {
	h := uint32(dm.At / time.Millisecond)
	for _, r := range dm.Text {
		h = h*31 + uint32(r)
	}
	return int(h % uint32(n))
}
