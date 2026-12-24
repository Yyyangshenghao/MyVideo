package app

import (
	"fmt"
	"math"
	"time"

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

// edgeKnob is 描边类型: part of how danmaku text looks, so beside 弹幕字体
// rather than among danmakuKnobs.
var edgeKnob = danmakuKnob{key: "edge", name: "描边类型", note: "弹幕文字怎样从画面里衬出来", value: func(d *danmakuPrefs) *float64 { return &d.Edge }, def: edgeStroke,
	labels: []string{"重墨", "描边", "45°投影"}, values: []float64{edgeHeavy, edgeStroke, edgeShadow}}

// segments is k, one of chips, as the danmaku menu shows it: a row of
// segments. It reports a change, made to d.
func (k danmakuKnob) segments(c *ui.Context, d *danmakuPrefs) bool {
	v := k.value(d)
	chosen := k.nearest(*v)
	if i := segments(c, "dm-seg-"+k.key, k.labels, func(i int) bool { return i == chosen }, nil); i >= 0 && i != chosen {
		*v = k.values[i]
		return true
	}
	return false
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
	row := ui.Row(c.Key(prefix + "-slider-row-" + k.key)).Gap(8).AlignItems(ui.Center)
	if width > 0 {
		row.Width(width)
	} else {
		row.Grow(1).Shrink(1).MinWidth(0)
	}
	row.Children(func() {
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
		k := ui.Rect{X: x - knob/2, Y: r.Y + (r.H-knob)/2, W: knob, H: knob}
		if !t.Dark { // white on white but for its shadow
			p.Shadow(k, knob/2, 0, 1, 4, 0, ui.RGBA(0, 0, 0, 0.35))
		}
		p.Fill(k, ui.RGB(255, 255, 255), knob/2)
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

// dmMenuW is the danmaku menu's width; barMenu pads it by 6.
const dmMenuW = 300

// dmMenuLabel is the width of the names in the left column of the danmaku
// menu, so every control starts at the same place.
const dmMenuLabel = 64

// dmMenuRow is a row of the danmaku menu: name muted at the left, its
// control filling the rest.
func dmMenuRow(c *ui.Context, key, name string, control func()) {
	ui.Row(c.Key(key)).Height(30).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, name).FontSize(12).TextColor(c.Theme().TextMuted).Width(dmMenuLabel).Shrink(0).SingleLine()
		control()
	})
}

// segments is a dark track of equal segments over labels, those on lit;
// it reports the one clicked, or -1. tip, if given, names each in its tip.
func segments(c *ui.Context, key string, labels []string, on func(i int) bool, tip func(i int) string) int {
	t := c.Theme()
	clicked := -1
	ui.Row(c.Key(key)).Grow(1).Shrink(1).MinWidth(0).Height(28).Padding(2).Gap(2).Radius(pillRadius).
		Background(inksOf(c).well).Role(ui.RoleTabList).Children(func() {
		for i, l := range labels {
			lit := on(i)
			b := ui.ButtonBase(c.Key(key + "-" + l)).Grow(1).Basis(0).AlignSelf(ui.Stretch).Center().Radius(pillRadius).
				Cursor(ui.CursorPointer).FocusRing(false).Label(l).Role(ui.RoleTab).AccessSelected(lit).Transition(hoverFade)
			if tip != nil {
				b.Tooltip(tip(i))
			}
			bg, ink, w := t.SurfacePressed.Alpha(0), t.TextMuted, 400
			switch {
			case lit:
				bg, ink, w = t.SurfacePressed, t.Text, 700
			case b.Hovered():
				ink = t.Text
			}
			b.Background(bg).Children(func() {
				ui.Text(c, l).FontSize(12).FontWeight(w).TextColor(ink).SingleLine()
			})
			if b.Clicked() {
				clicked = i
			}
		}
	})
	return clicked
}

// dmMenuRule sets the groups of the danmaku menu apart.
func dmMenuRule(c *ui.Context) {
	ui.Box(c).Height(1).Margin(6, 2).Background(c.Theme().Border)
}

// dmPageEnter slides a page of the danmaku menu in from the side it is
// on: from the right going on, from the left going back.
func dmPageEnter(dir float32) ui.ElementTransition {
	return ui.ElementTransition{Colors: true, Duration: 220 * time.Millisecond, Animation: &ui.Snappy,
		Enter: &ui.Motion{Opacity: 0, X: 28 * dir}}
}

// barDanmakuSettings is the button beside the danmaku switch and the menu
// it opens, shared by every window: the knobs of 设置 › 弹幕 on its first
// page, every row a muted name in one column and its control in the other,
// in three groups (the look, what shows, and how); 屏蔽词 and 弹幕字体 on
// the page 更多弹幕设置 slides in to.
func barDanmakuSettings(c *ui.Context, a *App, b *barState) {
	btn := iconButton(c.Key("dm-settings"), iconDanmakuSettings, "弹幕设置", &b.dmSetOpen)
	if btn.Clicked() {
		b.dmSetOpen = !b.dmSetOpen
		b.dmPage = 0 // opening on the knobs; reset here, not on closing, which fades the page out
	}
	barMenu(c, "dm-settings-menu", btn, &b.dmSetOpen, dmMenuW, func() {
		// Clipped, for the page sliding in, and easing to its height; as wide
		// as the menu inside its padding, so a long note wraps, not widens it.
		ui.Column(c.Key("dm-pages")).Width(dmMenuW - 2*6).Clip().Transition(ui.ElementTransition{Size: true, Animation: &ui.Snappy}).Children(func() {
			if b.dmPage == 1 {
				ui.Column(c.Key("dm-page-more")).Shrink(0).Transition(dmPageEnter(1)).Children(func() { dmMorePage(c, a, b) })
				return
			}
			ui.Column(c.Key("dm-page-main")).Shrink(0).Transition(dmPageEnter(-1)).Children(func() { dmMainPage(c, a, b) })
		})
	}, nil)
}

// dmMainPage is the danmaku menu's first page.
func dmMainPage(c *ui.Context, a *App, b *barState) {
	t := c.Theme()
	d := &a.danmaku
	ui.Column(c).Gap(2).Padding(6, 8, 2).Children(func() {
		for _, k := range danmakuKnobs {
			if k.show == nil {
				continue
			}
			dmMenuRow(c, "dm-knob-"+k.key, k.name, func() {
				if k.control(c, "dm", d, 0) {
					a.savePrefsSoon()
				}
			})
		}
		dmMenuRule(c)
		for _, k := range danmakuKnobs {
			if k.show != nil {
				continue
			}
			dmMenuRow(c, "dm-knob-"+k.key, k.name, func() {
				if k.segments(c, d) {
					a.savePrefs()
				}
			})
		}
		dmMenuRow(c, "dm-kinds", "屏蔽类型", func() {
			names := make([]string, len(danmakuKinds))
			for i, k := range danmakuKinds {
				names[i] = k.name
			}
			hidden := func(i int) bool { return *danmakuKinds[i].hide(d) }
			tip := func(i int) string {
				if hidden(i) {
					return "已屏蔽" + names[i] + "弹幕，点按恢复"
				}
				return "屏蔽" + names[i] + "弹幕"
			}
			if i := segments(c, "dm-kind", names, hidden, tip); i >= 0 {
				h := danmakuKinds[i].hide(d)
				*h = !*h
				a.savePrefs()
			}
		})
		dmMenuRule(c)
		dmSwitchRow := func(key, name string, on bool, set func(bool)) {
			ui.Row(c.Key(key)).Height(30).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Text(c, name).FontSize(12).TextColor(t.TextMuted).SingleLine().Grow(1)
				v := on
				if ui.Switch(c.Key(key+"-switch"), &v).Label(name).Changed() {
					set(v)
					a.savePrefs()
				}
			})
		}
		dmSwitchRow("dm-select", "弹幕可选中", !d.NoSelect, func(v bool) { d.NoSelect = !v })
		dmSwitchRow("dm-merge", "合并重复弹幕", d.Merge, func(v bool) { d.Merge = v })
	})
	dmMenuRule(c)
	more := ui.ButtonBase(c.Key("dm-more")).Row().Height(32).Padding(0, 8, 0, 10).Gap(6).Radius(8).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).FocusRing(false).Label("更多弹幕设置").Role(ui.RoleMenuItem).Transition(hoverFade)
	if more.Hovered() || more.FocusVisible() {
		more.Background(t.SurfaceHover)
	}
	more.Children(func() {
		ui.Text(c, "更多弹幕设置").FontSize(13).TextColor(t.Text).SingleLine().Grow(1)
		ui.Text(c, "字体、描边、屏蔽词").FontSize(12).TextColor(t.TextMuted).SingleLine()
		ui.Icon(c, iconChevronRight).Size(14, 14).TextColor(t.TextMuted)
	})
	if more.Clicked() {
		b.dmPage = 1
		b.dmFont.open = false // left open when the menu last closed over it
	}
}

// dmMorePage is 更多弹幕设置 in the danmaku menu: back to the knobs, the
// font, and the words blocked, as 设置 › 弹幕 has them.
func dmMorePage(c *ui.Context, a *App, b *barState) {
	t := c.Theme()
	d := &a.danmaku
	ui.Row(c).Height(32).Gap(4).AlignItems(ui.Center).Padding(0, 2).Children(func() {
		back := ui.ButtonBase(c.Key("dm-back")).Size(28, 28).Radius(14).Center().Cursor(ui.CursorPointer).
			Label("返回").Tooltip("返回").Transition(hoverFade)
		bg, fg := t.SurfaceHover.Alpha(0), t.TextMuted
		if back.Hovered() {
			bg, fg = t.SurfaceHover, t.Text
		}
		back.Background(bg).TextColor(fg).Children(func() { ui.Icon(c, iconBack).Size(16, 16) })
		if back.Clicked() {
			b.dmPage = 0
		}
		ui.Text(c, "更多弹幕设置").FontSize(13).FontWeight(700).SingleLine()
	})
	dmMenuRule(c)
	ui.Column(c).Gap(8).Padding(4, 8, 8).Children(func() {
		dmMenuRow(c, "dm-font", "弹幕字体", func() {
			if fontPicker(c, &b.dmFont, "dm-menu-font", "弹幕字体", fontFollowApp, &d.Font, 0) {
				a.savePrefs()
				a.redrawAll()
			}
		})
		dmMenuRow(c, "dm-knob-edge", edgeKnob.name, func() {
			if edgeKnob.segments(c, d) {
				a.savePrefs()
			}
		})
		dmMenuRule(c)
		ui.Column(c.Key("dm-block")).Gap(8).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "屏蔽词").FontSize(12).TextColor(t.TextMuted).SingleLine().Grow(1)
				if n := len(d.Block); n > 0 {
					ui.Text(c, fmt.Sprintf("%d 个", n)).FontSize(12).FontFeatures("tnum").TextColor(t.TextMuted).SingleLine()
				}
			})
			in := ui.TextInput(c.Key("dm-block-input"), &a.blockDraft).Placeholder("输入后回车添加，/正则/ 也可以").
				Height(32).Radius(pillRadius).PaddingX(12)
			if in.Submitted() {
				if d.addBlock(a.blockDraft) {
					a.savePrefs()
				}
				a.blockDraft = ""
			}
			if len(d.Block) == 0 {
				ui.Text(c, "还没有屏蔽词；含这些词的弹幕不显示，直播里也按发送者名字屏蔽").FontSize(12).TextColor(inksOf(c).faint).Padding(2, 4)
				return
			}
			ui.Scroll(c.Key("dm-block-scroll")).MaxHeight(132).Children(func() {
				ui.Row(c.Key("dm-block-list")).Wrap().Gap(6).Children(func() {
					for _, w := range d.Block {
						x := ui.ButtonBase(c.Key("dm-block:" + w)).Row().Height(26).PaddingX(10).Gap(6).Radius(13).AlignItems(ui.Center).
							Cursor(ui.CursorPointer).Label("移除屏蔽词 " + w).Tooltip("移除").Transition(hoverFade)
						bg := t.SurfacePressed
						if x.Hovered() {
							bg = t.SurfaceHover
						}
						x.Background(bg).Children(func() {
							ui.Text(c, w).FontSize(12).SingleLine().MaxWidth(200).Ellipsis("…")
							ui.Icon(c, iconClose).Size(12, 12).TextColor(t.TextMuted)
						})
						if x.Clicked() {
							d.removeBlock(w)
							a.savePrefs()
						}
					}
				})
			})
		})
	})
}
