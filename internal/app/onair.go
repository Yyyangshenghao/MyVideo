package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/site"
	"myvideo/internal/vod"
)

// An uploader on air now shows it on their avatar, after Douyin's: a ring
// in colLive around it, another swelling out of it and fading, and 直播
// on a red tag over its foot. On their page a click on it takes you to
// their room; elsewhere (the rail, the row under a video) it only tells,
// a click there opening their page as on anyone's.

// enterRoom opens a live room; tests, which open no windows, replace it.
var enterRoom = (*App).openRoom

// onAirRoom is the room pr is on air in on the platform id, "" when they
// are not, or the platform's live rooms are not open.
func (a *App) onAirRoom(id string, pr *vod.Profile) string {
	if pr == nil || pr.LiveRoom == "" {
		return ""
	}
	if p := a.platformFor(id); p == nil || p.live == nil {
		return ""
	}
	return pr.LiveRoom
}

// watchOnAir opens the room pr is on air in on the platform id.
func (a *App) watchOnAir(id string, pr *vod.Profile) {
	room := a.onAirRoom(id, pr)
	if room == "" {
		return
	}
	enterRoom(a, a.platformFor(id).live, site.Room{ID: room, Title: pr.Name, User: pr.Name, Avatar: pr.Avatar})
}

// onAirOpener is what opens the room pr is on air in on the platform id,
// nil when they are not.
func (a *App) onAirOpener(id string, pr *vod.Profile) func() {
	if a.onAirRoom(id, pr) == "" {
		return nil
	}
	return func() { a.watchOnAir(id, pr) }
}

// onAirAvatar is the avatar face draws, size wide, marked on air and
// taking you to the room on a click while onAir is not nil.
func onAirAvatar(c *ui.Context, key string, onAir func(), size float32, face func()) {
	if onAir == nil {
		face()
		return
	}
	b := playerButton(c.Key(key)).Size(size, size).Shrink(0).Radius(size / 2).Cursor(ui.CursorPointer).
		Label("正在直播，进入直播间").Tooltip("正在直播，进入直播间")
	b.Children(func() { onAirFace(c, size, face) })
	if b.Clicked() {
		onAir()
	}
}

// onAirFace is the avatar face draws, size wide, breathing and marked on
// air, taking no clicks of its own.
func onAirFace(c *ui.Context, size float32, face func()) {
	ui.Box(c).Size(size, size).Shrink(0).IgnoreInput(true).Children(func() {
		s := onAirBreath(c)
		ui.Box(c).Size(size, size).Scale(s, s).Children(face)
		onAirMark(c, size)
	})
}

// The on-air mark's motion, all on one clock so its parts keep time: the
// avatar breathes in and out once a beat, a ripple leaves the ring on
// each breath out (two in flight, half a beat apart), the ring's colors
// turn slowly round it, and the bars on the tag bob like a level meter.
const (
	onAirBeat = 1600 * time.Millisecond
	onAirTurn = 3200 * time.Millisecond
	onAirBars = 900 * time.Millisecond

	// onAirFrame is how long until the mark is drawn again. Each frame
	// builds the whole view and draws the whole window, and the mark moves
	// a few DIPs a second: the display's own rate (165 a second on some)
	// shows nothing more for several times the work.
	onAirFrame = time.Second / 30
)

var (
	colLiveDeep = ui.Hex("#FF2D55") // the ring's and tag's deeper red
	colLivePink = ui.Hex("#FF8FB1") // the ring's light, going round
)

// onAirPhase is how far into its period the clock of c is, 0 to 1, and
// keeps frames coming.
func onAirPhase(c *ui.Context, period time.Duration) float64 {
	c.After(onAirFrame)
	return float64(c.Now().UnixMilli()%period.Milliseconds()) / float64(period.Milliseconds())
}

// onAirBreath is the scale of an on-air avatar now: full, easing in to
// 0.93 and back each beat.
func onAirBreath(c *ui.Context) float32 {
	t := onAirPhase(c, onAirBeat)
	return float32(0.965 + 0.035*math.Cos(2*math.Pi*t))
}

// onAirMark marks an avatar size wide as on air. It goes after the
// avatar, in a box of the avatar's size that does not clip.
func onAirMark(c *ui.Context, size float32) {
	beat := onAirPhase(c, onAirBeat)
	reach := min(size*0.2, 12) // how far a ripple goes past the ring
	for _, off := range []float64{0, 0.5} {
		t := float32(math.Mod(beat+off, 1))
		out := 1 - (1-t)*(1-t)*(1-t) // fast away, slowing as it fades
		gap := 3 + reach*out
		fade := (1 - t) * (1 - t)
		ui.Box(c).Absolute().Top(-gap).Left(-gap).Size(size+2*gap, size+2*gap).Radius(size/2+gap).
			Border(2.2-1.2*t, colLive.Alpha(0.85*fade)).IgnoreInput(true)
	}
	turn := float32(onAirPhase(c, onAirTurn)) * 360
	ui.Box(c).Absolute().Top(-3).Left(-3).Size(size+6, size+6).Radius(size/2+3).Border(2.5, ui.Color{}).IgnoreInput(true).
		BorderConicGradient(ui.ConicGradient{Angle: turn, Oklab: true, Stops: []ui.GradientStop{
			{Color: colLiveDeep, At: 0}, {Color: colLivePink, At: 0.25}, {Color: colLive, At: 0.5},
			{Color: colLiveDeep, At: 0.75}, {Color: colLiveDeep, At: 1}}}).
		Shadow(0, 0, 8, 0, colLive.Alpha(0.35+0.25*float32(0.5+0.5*math.Cos(2*math.Pi*beat))))
	onAirTag(c, size)
}

// onAirTag is 直播 on red over an on-air avatar's foot, three bars beside
// it rising and falling out of step.
func onAirTag(c *ui.Context, size float32) {
	fs := min(max(size*0.19, 9), 12)
	bars := onAirPhase(c, onAirBars)
	ui.Row(c).Absolute().Left(-8).Right(-8).Bottom(-fs * 0.6).Justify(ui.Center).IgnoreInput(true).Children(func() {
		ui.Row(c).Height(fs+3).Padding(0, fs*0.5, 0, fs*0.4).Gap(fs*0.25).AlignItems(ui.Center).Radius(fs).
			Gradient(colLive, colLiveDeep, 90).Border(1, colOnMedia.Alpha(0.9)).Shadow(0, 1, 4, 0, ui.RGBA(0, 0, 0, 0.3)).Children(func() {
			ui.Row(c).Height(fs * 0.6).Gap(1.2).AlignItems(ui.End).Children(func() {
				for i := range 3 {
					h := 0.3 + 0.7*(0.5+0.5*math.Sin(2*math.Pi*(bars+float64(i)/3)))
					ui.Box(c).Width(1.6).Height(fs * 0.6 * float32(h)).Radius(0.8).Background(colOnMedia)
				}
			})
			ui.Text(c, "直播").FontSize(fs).FontWeight(700).TextColor(colOnMedia).SingleLine()
		})
	})
}
