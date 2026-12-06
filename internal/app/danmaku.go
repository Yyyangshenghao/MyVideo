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

// danmakuLayer flies a part's danmaku over the picture, reading its
// segments as playback reaches them.
type danmakuLayer struct {
	p       vod.Provider
	partID  string
	segs    map[int][]vod.Danmaku // by segment index, sorted by time
	loading map[int]bool
	update  func(func()) // runs on the window's main thread
	on      bool
	opacity float64
}

func newDanmakuLayer(p vod.Provider, partID string, update func(func())) *danmakuLayer {
	return &danmakuLayer{p: p, partID: partID, segs: map[int][]vod.Danmaku{}, loading: map[int]bool{}, update: update, on: true, opacity: 0.9}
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
		ds, _ := p.DanmakuSegment(context.Background(), part, i)
		sort.Slice(ds, func(a, b int) bool { return ds[a].At < ds[b].At })
		d.update(func() {
			d.segs[i] = ds // a failed segment stays empty rather than asked again each frame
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
	var due []vod.Danmaku
	for _, j := range []int{i - 1, i} {
		for _, dm := range d.segs[j] {
			age := pos - dm.At
			if age < 0 {
				break
			}
			life := danmakuScroll
			if dm.Mode == 4 || dm.Mode == 5 {
				life = danmakuStill
			}
			if age < life {
				due = append(due, dm)
			}
		}
	}
	if playing {
		c.AnimationFrame()
	}
	alpha := float32(d.opacity)
	ui.Box(c.Key("danmaku")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().Clip().Draw(func(p *ui.Painter, r ui.Rect) {
		lanes := max(1, int(r.H*0.75/danmakuLane))
		var top, bottom int
		for _, dm := range due {
			col := ui.RGBA(uint8(dm.Color>>16), uint8(dm.Color>>8), uint8(dm.Color), alpha)
			shadow := ui.RGBA(0, 0, 0, alpha/2)
			w := textWidth(dm.Text, danmakuSize)
			var x, y float32
			switch dm.Mode {
			case 5: // top
				x, y = r.X+(r.W-w)/2, r.Y+4+float32(top%lanes)*danmakuLane
				top++
			case 4: // bottom
				x, y = r.X+(r.W-w)/2, r.Y+r.H-danmakuLane-4-float32(bottom%lanes)*danmakuLane
				bottom++
			default:
				f := float32(pos-dm.At) / float32(danmakuScroll)
				x = r.X + r.W - f*(r.W+w)
				// A lane from the comment itself, so that it keeps it frame to frame.
				y = r.Y + 4 + float32(lane(dm, lanes))*danmakuLane
			}
			p.Text(x+1, y+1, dm.Text, danmakuSize, shadow)
			p.Text(x, y, dm.Text, danmakuSize, col)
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
