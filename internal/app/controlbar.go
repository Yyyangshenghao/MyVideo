package app

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// The players' control bar, after DESIGN.md: over the bottom of the
// picture, the progress edge to edge (videos), then a row of 44 with what
// plays on the left (play, the time or the room's state, danmaku) and how
// it plays on the right (definition, speed, volume, full screen). It is
// only playback: what concerns the window is in the title bar. As the
// window narrows the least needed give way first, never play, the time,
// the volume or full screen.

// barState is what a player's control bar remembers between frames.
type barState struct {
	dragging bool    // the progress is being dragged
	dragAt   float32 // where, 0 to 1

	qualityOpen, speedOpen, lineOpen bool
	dmSetOpen                        bool     // 弹幕设置
	dmPage                           int      // its page: 0 the knobs, 1 更多弹幕设置
	dmFont                           fontPick // 更多弹幕设置's 弹幕字体 picker, this window's own

	volumeOpen bool
	volumeHeld bool    // the volume's slider is being dragged
	volumeRect ui.Rect // its panel as laid out last

	width float32 // the row, as laid out last: what fits

	flash   *ui.SVG // what the last key or click did, in the middle of the picture
	flashS  string
	flashAt time.Time
}

// say flashes icon and s in the middle of the picture, as a key or a
// click changes how it plays.
func (b *barState) say(icon *ui.SVG, s string) {
	b.flash, b.flashS, b.flashAt = icon, s, time.Now()
}

const flashFor = 700 * time.Millisecond

// flashView is the last say, fading out.
func (b *barState) flashView(c *ui.Context) {
	if b.flash == nil {
		return
	}
	left := flashFor - c.Now().Sub(b.flashAt)
	if left <= 0 {
		b.flash = nil
		return
	}
	c.After(16 * time.Millisecond)
	k := float32(left) / float32(flashFor)
	op := min(1, k*2.5) // stays a while, then fades
	ui.Column(c.Key("flash")).Absolute().Top(0).Left(0).Right(0).Bottom(0).ZIndex(15).Center().Gap(6).PassThrough().Opacity(op).Scale(1+(1-k)*0.08, 1+(1-k)*0.08).Children(func() {
		ui.Box(c).Size(64, 64).Radius(32).Background(colScrim).Center().Children(func() {
			ui.Icon(c, b.flash).Size(28, 28).TextColor(colOnMedia)
		})
		if b.flashS != "" {
			ui.Text(c, b.flashS).FontSize(13).FontWeight(700).FontFeatures("tnum").TextColor(colOnMedia).
				Padding(4, 10).Radius(pillRadius).Background(colScrim)
		}
	})
}

// barRow is the row of the bar, its width noted for barFit.
func barRow(c *ui.Context, b *barState, fn func()) {
	row := ui.Row(c.Key("bar-row")).Height(44).Gap(4).AlignItems(ui.Center)
	b.width = row.Bounds().W
	row.Children(fn)
}

// barFit gives way as the row narrows: take reports whether an item w wide
// fits after what the row always shows (base) and those taken before it,
// so ask for the most needed first. Before the row is laid out all fit.
type barFit struct{ room float32 }

func newBarFit(b *barState, base float32) *barFit {
	if b.width <= 0 {
		return &barFit{room: math.MaxFloat32}
	}
	return &barFit{room: b.width - base}
}

func (f *barFit) take(w float32) bool {
	if f.room < w {
		f.room = 0 // what comes after gives way too, not a smaller one past it
		return false
	}
	f.room -= w
	return true
}

// barIconSize is every icon's size in the bar, the play button's too, so
// that they read as one row.
const barIconSize = 20

// barIconInset is the room an icon button leaves either side of what is
// drawn: the button's own about its icon, and the icon's about its glyph
// (2.5 of its 24). What stands by one without such room, as the danmaku
// field, keeps that much more away, so the gaps between them look alike.
const barIconInset = (34-barIconSize)/2 + barIconSize*2.5/24

// barDanmakuField is the field danmaku are typed in, after the switch and
// its settings.
func barDanmakuField(c *ui.Context, draft *string) ui.Element {
	return ui.TextInput(c.Key("dm-draft"), draft).Placeholder("发个弹幕，回车发送").Width(180).MarginLeft(barIconInset).
		Radius(pillRadius).PaddingX(14).Background(ui.RGBA(255, 255, 255, 0.12)).BorderColor(ui.Transparent)
}

// barEmoteField is barDanmakuField written in with the platform's emoji
// as pictures (emoteInput): the live room's, emotes their pictures by
// code. It reports the field, for its focus, and whether Enter sent it.
func barEmoteField(c *ui.Context, in *emoteInput, draft *string, emotes map[string]string) (ui.Element, bool) {
	var field ui.Element
	var sent bool
	box := ui.Row(c.Key("dm-draft-box")).Width(180).Height(30).MarginLeft(barIconInset).Radius(pillRadius).PaddingX(14).
		Background(ui.RGBA(255, 255, 255, 0.12)).AlignItems(ui.Center).Cursor(ui.CursorText)
	box.Children(func() {
		field, sent = in.view(c, "dm-draft", draft, emotes, emoteFieldStyle{
			label: "弹幕内容", placeholder: "发个弹幕，回车发送", size: 13, ink: colOnMedia, faint: inksOf(c).faint,
		})
		field.Grow(1).Height(emoteLine(13))
	})
	if box.Clicked() { // the room around the text, as a field's own padding, takes the caret to it
		field.Focus()
	}
	return field, sent
}

// emoteLine is the height of a line of an emoteInput of text of size:
// one with an emoji in it.
func emoteLine(size float32) float32 { return size * 1.45 }

// barGap is the space between the left's groups.
func barGap(c *ui.Context) { ui.Box(c).Width(8).Shrink(0) }

// barPlay is the play button at the start of the row: the icon alone, a
// little larger than the rest.
func barPlay(c *ui.Context, playing bool) ui.Element {
	icon, label := iconPlay, "播放（空格）"
	if playing {
		icon, label = iconPause, "暂停（空格）"
	}
	b := ui.ButtonBase(c.Key("bar-play")).Size(38, 38).Shrink(0).Radius(19).Cursor(ui.CursorPointer).Label(label).Tooltip(label).
		FocusRing(false).Transition(hoverFade)
	if b.Hovered() {
		b.Background(ui.RGBA(255, 255, 255, 0.18))
	}
	return b.TextColor(colOnMedia).Center().Children(func() {
		ui.Icon(c, icon).Size(barIconSize, barIconSize)
	})
}

// barTime is the position and the length, as 01:23 / 40:00.
func barTime(c *ui.Context, pos, dur time.Duration) ui.Element {
	return ui.Text(c, clock(pos)+" / "+clock(dur)).FontSize(12).FontFeatures("tnum").TextColor(colOnMedia).
		Shrink(0).SingleLine().Margin(0, 4)
}

// barChip is a setting of the bar named by its value, as 1080P or 1.25x,
// which opens its menu.
func barChip(c *ui.Context, text, label string, open bool) ui.Element {
	b := ui.ButtonBase(c).Height(28).PaddingX(10).Radius(pillRadius).Shrink(0).Cursor(ui.CursorPointer).
		Label(label).Tooltip(label).FocusRing(false).Center().Transition(hoverFade)
	switch {
	case open:
		b.Background(ui.RGBA(255, 255, 255, 0.24))
	case b.Hovered():
		b.Background(ui.RGBA(255, 255, 255, 0.16))
	}
	return b.Children(func() {
		ui.Text(c, text).FontSize(13).FontWeight(700).FontFeatures("tnum").TextColor(colOnMedia).SingleLine()
	})
}

// barMenu is the menu that rises from a chip of the bar.
func barMenu(c *ui.Context, key string, anchor ui.Element, open *bool, width float32, items func(), rect *ui.Rect) {
	t := c.Theme()
	ui.PopoverBase(c.Key(key), anchor, open, func(panel ui.Element) {
		panel.AttachTo(anchor, ui.AnchorTop, ui.AnchorBottom).Margin(0, 0, 8, 0).Padding(6).Gap(2).MinWidth(width).
			Radius(12).Background(inksOf(c).pop).Border(1, t.Border).Shadow(0, 8, 24, 0, inksOf(c).shadow).
			Role(ui.RoleMenu).FocusGroup(ui.Vertical).
			Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.96, Y: 4}, Exit: &ui.Motion{Scale: 0.98}})
		if rect != nil && panel.Bounds().W > 0 {
			*rect = panel.Bounds()
		}
		panel.Children(items)
	})
}

// barChoice is an item of a bar's menu, ticked while chosen.
func barChoice(c *ui.Context, label string, on bool) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key(label)).Role(ui.RoleMenuItemRadio).Checked(on).Label(label).Height(32).Padding(0, 10, 0, 12).Gap(8).
		Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer).FocusRing(false)
	if b.Hovered() || b.FocusVisible() {
		b.Background(t.SurfaceHover)
	}
	return b.Children(func() {
		w := 400
		if on {
			w = 700
		}
		ui.Text(c, label).FontSize(13).FontWeight(w).FontFeatures("tnum").TextColor(t.Text).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		ui.Box(c).Size(16, 16).Shrink(0).Center().Children(func() {
			if on {
				ui.Icon(c, iconCheck).Size(16, 16).TextColor(t.Text)
			}
		})
	})
}

// barPick is a chip and its menu of options: it reports the option
// chosen, or "".
func barPick(c *ui.Context, key, label, cur string, options []string, open *bool) string {
	chip := barChip(c.Key(key), cur, label, *open)
	if chip.Clicked() {
		*open = !*open
	}
	chosen := ""
	barMenu(c, key+"-menu", chip, open, 132, func() {
		for _, o := range options {
			if barChoice(c, o, o == cur).Clicked() {
				chosen, *open = o, false
			}
		}
	}, nil)
	return chosen
}

// barVolume is the speaker, which mutes, and the volume rising over it
// while the pointer is on either.
func barVolume(c *ui.Context, b *barState, muted *bool, volume *float64, set func(muted bool, volume float64)) {
	silent := *muted || *volume == 0
	icon, label := iconVolume, "静音（M）"
	if silent {
		icon, label = iconMuted, "取消静音（M）"
	}
	btn := iconButton(c.Key("bar-volume"), icon, label, nil)
	if btn.Clicked() {
		if silent && *volume == 0 {
			*volume = 0.5
		}
		*muted = !silent
		set(*muted, *volume)
	}
	// The speaker and its panel are one place for the pointer: from one to
	// the other, and a drag straying off the slider, keep it open.
	hover := btn.Hovered() || b.volumeHeld
	if bb := btn.Bounds(); bb.W > 0 && b.volumeRect.W > 0 {
		px, py, _ := btn.PointerPosition()
		x, y, r := bb.X+px, bb.Y+py, b.volumeRect
		hover = hover || x >= r.X-12 && x < r.X+r.W+12 && y >= r.Y-12 && y < r.Y+r.H+12
	}
	b.volumeOpen = hover
	if !hover {
		b.volumeRect, b.volumeHeld = ui.Rect{}, false
	}
	accent := c.Theme().Accent // the platform's color
	barMenu(c, "bar-volume-menu", btn, &b.volumeOpen, 44, func() {
		v := *volume
		if *muted {
			v = 0
		}
		ui.Text(c, fmt.Sprint(int(math.Round(v*100)))).FontSize(12).FontFeatures("tnum").TextColor(c.Theme().Text).AlignSelf(ui.Center).Margin(2, 0)
		const knob, track = 14, 4
		sl := ui.SliderBase(c.Key("bar-volume-slider"), &v, 0, 1).Vertical().Size(knob+12, 104).PaddingY(knob / 2).Step(0.01).
			AlignSelf(ui.Center).FocusRing(false).Label("音量")
		_, b.volumeHeld = sl.PressedButton()
		if sl.Changed() {
			*volume, *muted = v, false
			set(false, v)
		}
		sl.Draw(func(p *ui.Painter, r ui.Rect) {
			top, foot := r.Y+knob/2, r.Y+r.H-knob/2
			x := r.X + (r.W-track)/2
			y := foot - (foot-top)*float32(v)
			p.Fill(ui.Rect{X: x, Y: top - track/2, W: track, H: foot - top + track}, ui.RGBA(255, 255, 255, 0.2), track/2)
			p.Fill(ui.Rect{X: x, Y: y, W: track, H: foot - y + track/2}, accent, track/2)
			p.Fill(ui.Rect{X: r.X + (r.W-knob)/2, Y: y - knob/2, W: knob, H: knob}, colOnMedia, knob/2)
		})
	}, &b.volumeRect)
}

// nudgeVolume changes the volume by d, as ↑ ↓ do, and says where it is.
func nudgeVolume(b *barState, muted *bool, volume *float64, d float64, set func(muted bool, volume float64)) {
	*volume = max(0, min(1, math.Round((*volume+d)*100)/100))
	*muted = false
	set(false, *volume)
	icon := iconVolume
	if *volume == 0 {
		icon = iconMuted
	}
	b.say(icon, fmt.Sprintf("音量 %d%%", int(math.Round(*volume*100))))
}

// toggleMute mutes or lets be heard, as M does, and says which.
func toggleMute(b *barState, muted *bool, volume *float64, set func(muted bool, volume float64)) {
	*muted = !*muted
	if !*muted && *volume == 0 {
		*volume = 0.5
	}
	set(*muted, *volume)
	if *muted {
		b.say(iconMuted, "已静音")
	} else {
		b.say(iconVolume, fmt.Sprintf("音量 %d%%", int(math.Round(*volume*100))))
	}
}

// seekBar is the progress over the row, edge to edge: 3 thin, 5 with the
// pointer on it and a knob at the position, and the time under the pointer
// above it. A press or a drag moves the video there, seek on the release.
func seekBar(c *ui.Context, b *barState, pos, dur time.Duration, enabled bool, seek func(time.Duration)) {
	seekBarTip(c, b, pos, dur, enabled, clock, seek)
}

// seekBarTip is seekBar whose time under the pointer tip tells.
func seekBarTip(c *ui.Context, b *barState, pos, dur time.Duration, enabled bool, tip func(time.Duration) string, seek func(time.Duration)) {
	bar := ui.Box(c.Key("bar-seek")).Height(16).Cursor(ui.CursorPointer).Label("进度")
	w := bar.Bounds().W
	frac := func(x float32) float32 {
		if w <= 0 {
			return 0
		}
		return max(0, min(1, x/w))
	}
	bar.HandleInput(func(ev ui.InputEvent) bool {
		switch {
		case ev.Kind == ui.InputPointerDown && ev.Button == 0 && enabled && dur > 0:
			b.dragging, b.dragAt = true, frac(ev.X)
			return true
		case ev.Kind == ui.InputPointerMove && b.dragging:
			b.dragAt = frac(ev.X)
			return true
		case ev.Kind == ui.InputPointerUp && b.dragging:
			b.dragging = false
			if !ev.Canceled {
				seek(time.Duration(float64(dur) * float64(frac(ev.X))))
			}
			return true
		}
		return false
	})
	f := float32(0)
	if dur > 0 {
		f = min(1, float32(pos)/float32(dur))
	}
	if b.dragging {
		f = b.dragAt
	}
	accent := c.Theme().Accent // the played part in the platform's color
	px, _, over := bar.PointerPosition()
	hot := (over && enabled) || b.dragging
	pointer := frac(px)
	if b.dragging {
		pointer = b.dragAt
	}
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		h := float32(3)
		if hot {
			h = 5
		}
		y := r.Y + r.H/2 - h/2
		// A faint dark edge keeps the line seen over a bright picture.
		p.Fill(ui.Rect{X: r.X - 1, Y: y - 1, W: r.W + 2, H: h + 2}, ui.RGBA(0, 0, 0, 0.25), h/2+1)
		p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: h}, ui.RGBA(255, 255, 255, 0.28), h/2)
		if hot && !b.dragging && pointer > f {
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W * pointer, H: h}, ui.RGBA(255, 255, 255, 0.45), h/2)
		}
		p.Fill(ui.Rect{X: r.X, Y: y, W: r.W * f, H: h}, accent, h/2)
		if hot {
			const k = 13
			p.Fill(ui.Rect{X: r.X + r.W*f - k/2, Y: y + h/2 - k/2, W: k, H: k}, colOnMedia, k/2)
		}
	})
	if hot && dur > 0 && w > 0 {
		bar.Children(func() {
			const tipW = 60
			x := max(0, min(w-tipW, w*pointer-tipW/2))
			ui.Box(c.Key("tip")).Absolute().Bottom(18).Left(x).Width(tipW).Height(22).Radius(6).Center().
				Background(ui.RGBA(0, 0, 0, 0.72)).PassThrough().Children(func() {
				ui.Text(c, tip(time.Duration(float64(dur)*float64(pointer)))).FontSize(12).FontWeight(700).FontFeatures("tnum").TextColor(colOnMedia)
			})
		})
	}
}

// held is whether a menu of the bar is open or its progress dragged: the
// bar stays while it is.
func (b *barState) held() bool {
	return b.dragging || b.volumeOpen || b.qualityOpen || b.speedOpen || b.lineOpen || b.dmSetOpen
}

// shown is the position the bar shows: where a drag is, else where it plays.
func (b *barState) shown(pos, dur time.Duration) time.Duration {
	if b.dragging {
		return time.Duration(float64(dur) * float64(b.dragAt))
	}
	return pos
}

// The danmaku switch shows its state by its shape, not a shade: on, a
// solid bubble with its lines cut out; off, the bubble's outline struck
// through.
var (
	iconDanmakuOn  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="currentColor" fill-rule="evenodd" d="M6.5 4.5h11a4 4 0 0 1 4 4v7a4 4 0 0 1-4 4h-11a4 4 0 0 1-4-4v-7a4 4 0 0 1 4-4zM7 9h5.5v2H7zM14.5 9H17v2h-2.5zM7 13h2.5v2H7zM11.5 13H17v2h-5.5z"/></svg>`))
	iconDanmakuOff = svgIcon(`<path d="M8 5h9a3.5 3.5 0 0 1 3.5 3.5v7c0 .7-.2 1.3-.5 1.8M16.5 19H7a3.5 3.5 0 0 1-3.5-3.5v-7c0-1 .4-1.9 1.1-2.5"/><path d="M7.5 14h2"/><path d="M3.5 3.5l17 17"/>`)
	// 弹幕设置 beside the switch: the bubble's outline with a gear in its
	// opened bottom right corner.
	// The gear keeps within the bubble's box, so that it sits level with
	// the switch beside it.
	iconDanmakuSettings = svgIcon(`<path d="M12 19H7a3.5 3.5 0 0 1-3.5-3.5v-7A3.5 3.5 0 0 1 7 5h10a3.5 3.5 0 0 1 3.5 3.5V11"/><path d="M7.5 10h5M15 10h1.5M7.5 14h2.5"/><circle cx="17.5" cy="16.5" r="2.1" stroke-width="1.6"/><path stroke-width="1.6" d="M20 16.5h1M18.75 18.67l.5.87M16.25 18.67l-.5.87M15 16.5h-1M16.25 14.33l-.5-.87M18.75 14.33l.5-.87"/>`)
)

// barDanmaku is the danmaku switch: near white and solid while on, grey
// and struck through while off.
func barDanmaku(c *ui.Context, on bool) ui.Element {
	icon, label, fg := iconDanmakuOff, "开启弹幕（D）", colOnMediaMuted
	if on {
		icon, label, fg = iconDanmakuOn, "关闭弹幕（D）", colOnMedia
	}
	b := ui.ButtonBase(c).Size(34, 34).Shrink(0).Radius(17).Cursor(ui.CursorPointer).
		Label(label).Tooltip(label).AccessSelected(on).FocusRing(false).Transition(hoverFade)
	if b.Hovered() {
		b.Background(ui.RGBA(255, 255, 255, 0.18))
		fg = colOnMedia
	}
	return b.TextColor(fg).Center().Children(func() {
		ui.Icon(c, icon).Size(barIconSize, barIconSize)
	})
}

// sayDanmaku flashes the danmaku switched on or off.
func (b *barState) sayDanmaku(on bool) {
	if on {
		b.say(iconDanmakuOn, "弹幕已开启")
	} else {
		b.say(iconDanmakuOff, "弹幕已关闭")
	}
}
