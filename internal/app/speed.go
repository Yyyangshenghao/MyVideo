package app

import (
	"math"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
)

// speedSteps are the speeds a video may play at: [ ] and the bar's menu
// go through all of them, ↑ ↓ through those past 1× while → is held.
var speedSteps = []float64{0.5, 0.75, 1, 1.1, 1.2, 1.3, 1.4, 1.5, 1.6, 1.7, 1.8, 1.9, 2, 2.5, 3}

const boostDefault = 2.0 // how fast → held plays, until ↑ ↓ pick another

// speedLabel writes a speed as 1.0, 1.5, 0.75.
func speedLabel(s float64) string {
	if s == math.Trunc(s*10)/10 {
		return strconv.FormatFloat(s, 'f', 1, 64)
	}
	return strconv.FormatFloat(s, 'f', -1, 64)
}

// speedList is the steps the video can play at, those past 1× for → held.
func (vw *videoWindow) speedList(boost bool) []float64 {
	top := vw.maxSpeed()
	var l []float64
	for _, s := range speedSteps {
		if s <= top && (!boost || s > 1) {
			l = append(l, s)
		}
	}
	return l
}

// maxSpeed is the fastest the video plays at: 2× for a Bilibili one, whose
// HLS AVPlayer cannot fast forward.
func (vw *videoWindow) maxSpeed() float64 {
	if pl := vw.player; pl != nil {
		return pl.MaxSpeed()
	}
	return speedSteps[len(speedSteps)-1]
}

// nearest is the index in l of the step nearest s.
func nearest(l []float64, s float64) int {
	best := 0
	for i, v := range l {
		if math.Abs(v-s) < math.Abs(l[best]-s) {
			best = i
		}
	}
	return best
}

// curSpeed is how fast the video plays now: the boost while → is held.
func (vw *videoWindow) curSpeed() float64 {
	s := vw.speed
	if vw.boost {
		s = vw.boostSpeed
	}
	return min(s, vw.maxSpeed())
}

// applySpeed hands the player the speed it should play at now.
func (vw *videoWindow) applySpeed() {
	if pl := vw.player; pl != nil {
		pl.SetSpeed(vw.curSpeed())
	}
}

// startBoost plays fast while → is held.
func (vw *videoWindow) startBoost() {
	l := vw.speedList(true)
	if len(l) == 0 {
		return
	}
	vw.boost = true
	i := nearest(l, vw.boostSpeed)
	vw.boostSpeed = l[i]
	vw.wheel.jump(true, i)
	vw.applySpeed()
}

func (vw *videoWindow) stopBoost() {
	vw.boost = false
	vw.wheel.shownAt = time.Time{} // the wheel goes as → is let go of
	vw.applySpeed()
}

// stepSpeed goes d steps along the speeds, the boost's while → is held,
// stopping at either end, the wheel turning to it.
func (vw *videoWindow) stepSpeed(d int) {
	vw.hud.poke(time.Now())
	l := vw.speedList(vw.boost)
	if len(l) == 0 {
		return
	}
	cur := &vw.speed
	if vw.boost {
		cur = &vw.boostSpeed
	}
	from := nearest(l, *cur)
	to := max(0, min(len(l)-1, from+d))
	*cur = l[to]
	vw.wheel.turn(vw.boost, from, to)
	vw.applySpeed()
}

// setSpeed plays at s, chosen from the menu or reset by =.
func (vw *videoWindow) setSpeed(s float64, noted bool) {
	l := vw.speedList(false)
	from := nearest(l, vw.speed)
	vw.speed = s
	vw.app.rememberSpeed(s)
	if noted && len(l) > 0 {
		vw.hud.poke(time.Now())
		vw.wheel.turn(false, from, nearest(l, s))
	}
	vw.applySpeed()
}

// speedWheel is the speeds as a wheel at the top of the picture: the one
// played large, its neighbours small and faint above and below, turning
// as ↑ ↓ or [ ] step along them.
type speedWheel struct {
	boost    bool    // it shows the boost's speeds, not all of them
	from, to float32 // where it turns from and to, as indexes of the list
	at       time.Time
	shownAt  time.Time // when it last turned; it fades a while after, unless → is held
}

const (
	wheelTurn = 220 * time.Millisecond
	wheelStay = 1200 * time.Millisecond
	wheelRow  = float32(22) // between the speeds; the wheel shows half of each neighbour
)

func (w *speedWheel) pos(now time.Time) float32 {
	k := float32(now.Sub(w.at)) / float32(wheelTurn)
	if k >= 1 {
		return w.to
	}
	k = 1 - (1-k)*(1-k)*(1-k) // ease out
	return w.from + (w.to-w.from)*k
}

// jump shows step i of the list, at once.
func (w *speedWheel) jump(boost bool, i int) {
	now := time.Now()
	w.boost, w.from, w.to, w.at, w.shownAt = boost, float32(i), float32(i), now, now
}

// turn turns the wheel to step to, from where it is, or from step from
// when it was not showing that list.
func (w *speedWheel) turn(boost bool, from, to int) {
	now := time.Now()
	start := float32(from)
	if w.boost == boost && now.Sub(w.shownAt) < wheelStay {
		start = w.pos(now)
	}
	w.boost, w.from, w.to, w.at, w.shownAt = boost, start, float32(to), now, now
}

// speedView is the wheel, under the title in the middle of the picture,
// while → is held or a while after the speed changed: the speed large, the
// halves of its neighbours fading above and below, and while → is held
// chevrons flowing beside it.
func (vw *videoWindow) speedView(c *ui.Context) {
	w := &vw.wheel
	now := c.Now()
	op := float32(1)
	switch {
	case vw.boost:
		c.After(16 * time.Millisecond) // the chevrons flow
	case w.shownAt.IsZero() || now.Sub(w.shownAt) >= wheelStay:
		return
	default:
		op = min(1, float32(wheelStay-now.Sub(w.shownAt))/float32(300*time.Millisecond)) // fades out at the end
		c.After(16 * time.Millisecond)
	}
	l := vw.speedList(w.boost)
	pos := w.pos(now)
	black := ui.RGB(0, 0, 0)
	fade := []ui.GradientStop{{Color: ui.Transparent, At: 0}, {Color: black, At: 0.38}, {Color: black, At: 0.62}, {Color: ui.Transparent, At: 1}}
	ui.Row(c.Key("speed-wheel")).Absolute().Top(64).Left(0).Right(0).Justify(ui.Center).ZIndex(20).PassThrough().Opacity(op).Children(func() {
		ui.Row(c).Height(wheelRow*2+8).Padding(0, 14).Gap(6).Radius(wheelRow + 4).Background(colScrim).AlignItems(ui.Center).PassThrough().Children(func() {
			if vw.boost {
				boostChevrons(c, now)
			}
			ui.Box(c).Size(52, wheelRow*2+8).Clip().PassThrough().MaskLinearGradient(ui.LinearGradient{Angle: 180, Stops: fade}).Children(func() {
				mid := (wheelRow*2 + 8) / 2
				for i, s := range l {
					d := float32(i) - pos // past 0: faster, above
					ad := float32(math.Abs(float64(d)))
					if ad > 1.5 {
						continue
					}
					ui.Row(c.Key("speed-" + speedLabel(s))).Absolute().Left(0).Right(0).Top(mid - d*wheelRow - wheelRow/2).Height(wheelRow).
						Justify(ui.Center).AlignItems(ui.Center).Opacity(1 - 0.45*min(1, ad)).PassThrough().Children(func() {
						ui.Text(c, speedLabel(s)+"×").FontSize(20 - 6*min(1, ad)).FontWeight(700).FontFeatures("tnum").TextColor(colOnMedia).SingleLine()
					})
				}
			})
		})
	})
}

// boostChevrons are three chevrons a light runs through, left to right,
// while → plays the video fast.
func boostChevrons(c *ui.Context, now time.Time) {
	t := float64(now.UnixMilli()%900) / 900 // a run every 0.9 s
	ui.Box(c).Size(22, 14).Shrink(0).PassThrough().Children(func() {
		for i := range 3 {
			d := math.Mod(t-float64(i)*0.18+1, 1) // how long ago the light passed it
			glow := float32(math.Max(0, 1-d*2.2))
			ui.Icon(c, iconChevronRight).Size(14, 14).Absolute().Left(float32(i)*5 - 3).Top(0).
				TextColor(colOnMedia).Opacity(0.3 + 0.7*glow)
		}
	})
}

// speedMenu is the bar's chip of the speed, and the grid of every speed
// rising from it; those the video cannot play at are dimmed.
func (vw *videoWindow) speedMenu(c *ui.Context) {
	b := &vw.bar
	text := speedLabel(vw.curSpeed()) + "x"
	if vw.curSpeed() == 1 {
		text = "倍速"
	}
	chip := barChip(c.Key("speed"), text, "倍速（[ ] 调节，按住 → 临时倍速，↑↓ 调节）", b.speedOpen)
	if chip.Clicked() {
		b.speedOpen = !b.speedOpen
	}
	top := vw.maxSpeed()
	barMenu(c, "speed-menu", chip, &b.speedOpen, 0, func() {
		ui.Row(c).Width(3*58 + 2*4).Wrap().Gap(4).Children(func() {
			for _, s := range speedSteps {
				if speedChoice(c, s, s == vw.speed, s > top).Clicked() {
					b.speedOpen = false
					vw.setSpeed(s, false)
				}
			}
		})
		if top < speedSteps[len(speedSteps)-1] {
			ui.Text(c, "此视频最高 "+speedLabel(top)+" 倍速").FontSize(11).TextColor(colFaint).Padding(6, 4, 2)
		}
	}, nil)
}

// speedChoice is a speed of the menu's grid, filled while chosen.
func speedChoice(c *ui.Context, s float64, on, off bool) ui.Element {
	t := appTheme
	label := speedLabel(s) + "x"
	b := ui.ButtonBase(c.Key(label)).Role(ui.RoleMenuItemRadio).Checked(on).Label(label).Size(58, 32).Radius(8).
		Center().Cursor(ui.CursorPointer).FocusRing(false).Disabled(off)
	switch {
	case on:
		b.Background(ui.RGBA(255, 255, 255, 0.16))
	case !off && (b.Hovered() || b.FocusVisible()):
		b.Background(t.SurfaceHover)
	}
	color := t.Text
	if off {
		color = colFaint
	}
	w := 400
	if on {
		w = 700
	}
	return b.Children(func() {
		ui.Text(c, label).FontSize(13).FontWeight(w).FontFeatures("tnum").TextColor(color).SingleLine()
	})
}
