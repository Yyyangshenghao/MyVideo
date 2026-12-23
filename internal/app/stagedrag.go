package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// What the keys and the wheel do on the swipe page, a drag of the mouse on
// the picture does too, as a finger does on Douyin's app:
//   - up and down (↑ ↓, the wheel): the page follows the pointer, the video
//     above or below coming into view; let go past stageStepMin, that one
//     plays, else the page goes back;
//   - sideways (← →): a video seeks, the stage's width a stageSeekSpan's
//     worth (all of a shorter video), saying where it goes, and goes there
//     on the release; a 图文 post's pictures go along (albumOffset); a room
//     on air has nowhere to go.
//
// A press that does not move is still a click: pause; two of them, full
// screen, which two drags in quick succession are not.

// toggleStageFull is a double click's full screen: toggleFull, a test's own.
var toggleStageFull = (*videoWindow).toggleFull

// stageDrag is a press on the stage, dx dy from where it went down.
type stageDrag struct {
	on       bool
	axis     dragAxis
	x0, y0   float32
	dx, dy   float32
	scroll0  float32       // the swipe page's scroll at the press
	seekFrom time.Duration // where the video was at the press
	swiped   bool          // the last press dragged: its release is no click
	// afterDrag is that the press before this one dragged: this one is no
	// double click, though it comes as quickly.
	afterDrag bool
}

type dragAxis int

const (
	axisNone   dragAxis = iota
	axisSide            // ← →
	axisUpDown          // ↑ ↓
)

const (
	stageDragMin  = 6                // DIPs a press moves before it drags
	stageSeekSpan = 90 * time.Second // what a drag across the stage seeks
)

// stageStepMin is how far a drag up or down goes on to the next video: a
// seventh of the page, 60 DIPs at least.
func stageStepMin(h float32) float32 { return max(60, h/7) }

// stageInput takes a drag on the stage, w by h; a press that does not
// move is left to be a click.
func (vw *videoWindow) stageInput(ev ui.InputEvent, w, h float32) bool {
	d := &vw.drag
	switch ev.Kind {
	case ui.InputPointerDown:
		if ev.Button != 0 {
			return false
		}
		*d = stageDrag{on: true, x0: ev.X, y0: ev.Y, afterDrag: d.swiped}
		if sw := vw.pane(); sw != nil {
			d.scroll0 = sw.lastY
		}
		if pl := vw.player; pl != nil {
			d.seekFrom = pl.Position()
		}
		return false // a click still, unless it moves
	case ui.InputPointerMove:
		if !d.on {
			return false
		}
		if ev.Button < 0 {
			// No button is down: the press went to a control on the stage,
			// whose release the stage never had. It is over.
			vw.stageInput(ui.InputEvent{Kind: ui.InputPointerUp, Canceled: true}, w, h)
			return false
		}
		d.dx, d.dy = ev.X-d.x0, ev.Y-d.y0
		if sw := vw.pane(); sw != nil {
			d.dy -= sw.lastY - d.scroll0 // the page moved up under the pointer by as much
		}
		if d.axis == axisNone {
			ax, ay := abs32(d.dx), abs32(d.dy)
			switch {
			case ay > stageDragMin && ay >= ax && vw.swipe != nil:
				d.axis = axisUpDown
			case ax > stageDragMin && ax > ay:
				d.axis = axisSide
			default:
				return false
			}
			vw.hud.poke(time.Now())
			if vw.album != nil {
				vw.album.slide = albumSlide{}
			}
		}
		switch d.axis {
		case axisUpDown:
			vw.dragPage(d.dy)
		case axisSide:
			vw.dragSide(d.dx, w)
		}
		return true
	case ui.InputPointerUp:
		if !d.on {
			return false
		}
		axis, dx, dy := d.axis, d.dx, d.dy
		d.on, d.axis = false, axisNone
		if axis == axisNone {
			if ev.Clicks == 2 && !d.afterDrag && !ev.Canceled {
				toggleStageFull(vw)
			}
			return false // the click's
		}
		d.swiped = true
		if ev.Canceled {
			dx, dy = 0, 0 // back where it was
		}
		switch axis {
		case axisUpDown:
			vw.releasePage(dy, h)
		case axisSide:
			vw.releaseSide(dx, w)
		}
		return true
	}
	return false
}

// sideways reports whether a drag sideways is on.
func (d *stageDrag) sideways() bool { return d.on && d.axis == axisSide }

// clicked is a click on the stage that was not the release of a drag.
func (vw *videoWindow) clicked(f func()) func() {
	return func() {
		if !vw.drag.swiped {
			f()
		}
	}
}

// dragPage moves the swipe page dy with the pointer: as far as the video
// above or below, giving as a rubber band past the list's ends.
func (vw *videoWindow) dragPage(dy float32) {
	sw, q := vw.pane(), vw.swipe
	if sw == nil || q == nil || sw.h <= 0 {
		return
	}
	pages := len(q.list.items)
	if q.list.more() || q.list.err != nil {
		pages++ // the page that loads more
	}
	base := float32(q.idx) * sw.h
	y := base - dy
	switch {
	case y < 0:
		y *= 0.3
	case y > float32(pages-1)*sw.h:
		end := float32(pages-1) * sw.h
		y = end + (y-end)*0.3
	}
	sw.dragging = true
	sw.scroll.Y = min(max(y, base-sw.h), base+sw.h)
}

// releasePage ends a drag dy up or down on a stage h tall: past
// stageStepMin, the video it pulled in plays; else the page goes back.
func (vw *videoWindow) releasePage(dy, h float32) {
	sw, q := vw.pane(), vw.swipe
	if sw != nil {
		sw.dragging = false
	}
	if q == nil {
		return
	}
	switch {
	case dy < -stageStepMin(h) && vw.step(1):
	case dy > stageStepMin(h) && vw.step(-1):
	default:
		if sw != nil {
			sw.scrollTo(q.idx)
		}
	}
}

// dragSide goes along with a drag dx across the stage, w wide: a video
// says where it would seek to.
func (vw *videoWindow) dragSide(dx, w float32) {
	if at, ok := vw.dragSeek(dx, w); ok {
		vw.saySeek(at)
	}
}

// releaseSide ends a drag dx across the stage: a 图文 post's picture slides
// in or back, a video seeks.
func (vw *videoWindow) releaseSide(dx, w float32) {
	if vw.album != nil {
		vw.releaseDrag(dx, w)
		return
	}
	if at, ok := vw.dragSeek(dx, w); ok && dx != 0 {
		vw.player.Seek(at)
		vw.saySeek(at)
	}
}

// dragSeek is where a drag dx across the stage, w wide, seeks the video
// to; ok is false where there is none to seek (a room, a picture post).
func (vw *videoWindow) dragSeek(dx, w float32) (time.Duration, bool) {
	pl := vw.player
	if pl == nil || vw.room != nil || vw.album != nil || w <= 0 {
		return 0, false
	}
	dur := pl.Duration()
	if dur <= 0 {
		return 0, false
	}
	span := min(stageSeekSpan, dur)
	at := vw.drag.seekFrom + time.Duration(float64(span)*float64(dx/w))
	return min(max(at, 0), dur), true
}

// saySeek flashes where a drag seeks to, and by how much.
func (vw *videoWindow) saySeek(at time.Duration) {
	by := at - vw.drag.seekFrom
	icon, sign := iconSeekFwd, "+"
	if by < 0 {
		icon, sign, by = iconSeekBack, "−", -by
	}
	dur := time.Duration(0)
	if vw.player != nil {
		dur = vw.player.Duration()
	}
	vw.bar.say(icon, fmt.Sprintf("%s%d 秒  %s / %s", sign, int(by/time.Second), clock(at), clock(dur)))
}

// stagePicture makes pic, what plays, take a click to pause, a double
// click to full screen and a drag (stageInput).
func (vw *videoWindow) stagePicture(pic ui.Element) {
	b := pic.Bounds()
	pic.HandleInput(func(ev ui.InputEvent) bool { return vw.stageInput(ev, b.W, b.H) }).OnClick(vw.clicked(vw.togglePlay))
}
