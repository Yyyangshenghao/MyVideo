package app

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
)

// danmakuKnob is a setting of 弹幕: in 设置 and in the menu by the
// players' danmaku switch. As B 站's, the look is a slider from lo to hi,
// its value read out by show; what has only a few sensible values, chips
// over labels for values.
type danmakuKnob struct {
	key, name, note string
	value           func(d *danmakuPrefs) *float64
	def             float64 // what a zero value stands for
	lo, hi, step    float64
	show            func(v float64) string // nil: chips
	labels          []string
	values          []float64
}

func showPercent(v float64) string { return fmt.Sprintf("%d%%", int(math.Round(v*100))) }

var danmakuKnobs = []danmakuKnob{
	{key: "opacity", name: "不透明度", note: "弹幕文字的浓淡", value: func(d *danmakuPrefs) *float64 { return &d.Opacity }, def: 0.9,
		lo: 0.1, hi: 1, step: 0.05, show: showPercent},
	{key: "scale", name: "字号", note: "弹幕文字的大小", value: func(d *danmakuPrefs) *float64 { return &d.Scale }, def: 1,
		lo: 0.5, hi: 2, step: 0.05, show: showPercent},
	{key: "speed", name: "速度", note: "滚动弹幕横穿画面的快慢", value: func(d *danmakuPrefs) *float64 { return &d.Speed }, def: 1,
		lo: 0.5, hi: 2, step: 0.1, show: func(v float64) string { return fmt.Sprintf("%.1f×", v) }},
	{key: "area", name: "显示区域", note: "弹幕占画面的高度，越小越不挡画面", value: func(d *danmakuPrefs) *float64 { return &d.Area }, def: 0.75,
		lo: 0.1, hi: 1, step: 0.05, show: showPercent},
	{key: "density", name: "弹幕密度", note: "同屏滚动弹幕的多少，稀疏时多出来的不显示", value: func(d *danmakuPrefs) *float64 { return &d.Density }, def: densityAll,
		labels: []string{"稀疏", "适中", "密集", "不限"}, values: []float64{1, 2, 3, densityAll}},
}

// nearest is the index of the value closest to v, or to def when v is 0.
func (k danmakuKnob) nearest(v float64) int {
	cur, chosen := orDefault(v, k.def), 0
	for i, x := range k.values {
		if math.Abs(x-cur) < math.Abs(k.values[chosen]-cur) {
			chosen = i
		}
	}
	return chosen
}

// control is k's slider and its value, width wide, or its chips; it
// reports a change, made to d.
func (k danmakuKnob) control(c *ui.Context, prefix string, d *danmakuPrefs, width float32) bool {
	v := k.value(d)
	if k.show == nil {
		chosen := k.nearest(*v)
		if chips(c, prefix+"-chips-"+k.key, &chosen, -1, k.labels...) {
			*v = k.values[chosen]
			return true
		}
		return false
	}
	cur := orDefault(*v, k.def)
	changed := false
	ui.Row(c.Key(prefix + "-slider-row-" + k.key)).Width(width).Gap(8).AlignItems(ui.Center).Children(func() {
		if dmSlider(c, prefix+"-slider-"+k.key, k.name, &cur, k.lo, k.hi, k.step).Grow(1).Changed() {
			*v, changed = cur, true
		}
		ui.Text(c, k.show(cur)).FontSize(12).FontFeatures("tnum").TextColor(c.Theme().TextMuted).Width(40).TextAlign(ui.End).SingleLine()
	})
	return changed
}

// dmSlider is a slider across, as the volume's is up: a thin track,
// accent to the value, and a white knob.
func dmSlider(c *ui.Context, key, label string, v *float64, lo, hi, step float64) ui.Element {
	t := c.Theme()
	const knob, track = 14, 4
	sl := ui.SliderBase(c.Key(key), v, lo, hi).Step(step).Height(knob + 10).MinWidth(80).PaddingX(knob / 2).
		FocusRing(false).Label(label).Cursor(ui.CursorPointer)
	f := float32((*v - lo) / (hi - lo))
	sl.Draw(func(p *ui.Painter, r ui.Rect) {
		left, right := r.X+knob/2, r.X+r.W-knob/2
		y := r.Y + (r.H-track)/2
		x := left + (right-left)*f
		p.Fill(ui.Rect{X: left - track/2, Y: y, W: right - left + track, H: track}, t.Text.Alpha(0.16), track/2)
		p.Fill(ui.Rect{X: left - track/2, Y: y, W: x - left + track, H: track}, t.Accent, track/2)
		p.Fill(ui.Rect{X: x - knob/2, Y: r.Y + (r.H-knob)/2, W: knob, H: knob}, ui.RGB(255, 255, 255), knob/2)
	})
	return sl
}

// danmakuKinds are the kinds 按类型屏蔽 hides, as B 站's.
var danmakuKinds = []struct {
	name string
	hide func(d *danmakuPrefs) *bool
}{
	{"滚动", func(d *danmakuPrefs) *bool { return &d.HideScroll }},
	{"顶部", func(d *danmakuPrefs) *bool { return &d.HideTop }},
	{"底部", func(d *danmakuPrefs) *bool { return &d.HideBottom }},
	{"彩色", func(d *danmakuPrefs) *bool { return &d.HideColor }},
}

// kindChips are the chips of 按类型屏蔽, lit while the kind is hidden; it
// reports a change, made to d.
func kindChips(c *ui.Context, key string, d *danmakuPrefs) bool {
	changed := false
	ui.Row(c.Key(key)).Gap(6).AlignItems(ui.Center).Children(func() {
		for _, k := range danmakuKinds {
			h := k.hide(d)
			if chip(c.Key(key+"-"+k.name), k.name, *h).Tooltip("屏蔽" + k.name + "弹幕").Clicked() {
				*h, changed = !*h, true
			}
		}
	})
	return changed
}

// barDanmakuSettings is the button beside the danmaku switch and the menu
// it opens: the knobs of 设置 › 弹幕, shared by every window, and the way
// to the rest of them.
func barDanmakuSettings(c *ui.Context, a *App, b *barState) {
	btn := iconButton(c.Key("dm-settings"), iconDanmakuSettings, "弹幕设置", &b.dmSetOpen)
	if btn.Clicked() {
		b.dmSetOpen = !b.dmSetOpen
	}
	t := appTheme
	d := &a.danmaku
	barMenu(c, "dm-settings-menu", btn, &b.dmSetOpen, 300, func() {
		ui.Column(c).Gap(10).Padding(6, 6, 4).Children(func() {
			for _, k := range danmakuKnobs {
				if k.show != nil {
					ui.Row(c.Key("dm-knob-" + k.key)).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, k.name).FontSize(12).TextColor(t.TextMuted).Width(56).SingleLine()
						if k.control(c, "dm", d, 0) {
							a.savePrefsSoon()
						}
					})
					continue
				}
				ui.Column(c.Key("dm-knob-" + k.key)).Gap(6).Children(func() {
					ui.Text(c, k.name).FontSize(12).TextColor(t.TextMuted).SingleLine()
					if k.control(c, "dm", d, 0) {
						a.savePrefs()
					}
				})
			}
			ui.Column(c.Key("dm-kinds")).Gap(6).Children(func() {
				ui.Text(c, "按类型屏蔽").FontSize(12).TextColor(t.TextMuted).SingleLine()
				if kindChips(c, "dm-kind", d) {
					a.savePrefs()
				}
			})
			ui.Row(c.Key("dm-merge")).AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Text(c, "合并重复弹幕").FontSize(13).TextColor(t.Text).SingleLine().Grow(1)
				on := d.Merge
				if ui.Switch(c.Key("dm-merge-switch"), &on).Label("合并重复弹幕").Changed() {
					d.Merge = on
					a.savePrefs()
				}
			})
		})
		ui.Box(c).Height(1).Margin(4, 0).Background(t.Border)
		if barChoice(c, "更多弹幕设置（屏蔽词等）", false).Clicked() {
			b.dmSetOpen = false
			a.win.Update(func() { // after this frame, which may be the main window's own
				a.openSettings(settingsDanmaku)
				a.showMain()
			})
		}
	}, nil)
}
