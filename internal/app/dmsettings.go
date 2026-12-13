package app

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// danmakuKnob is a setting of 弹幕 chosen among a few values: in 设置 and
// in the menu by the players' danmaku switch.
type danmakuKnob struct {
	key, name, note string
	value           func(d *danmakuPrefs) *float64
	def             float64 // what a zero value stands for
	labels          []string
	values          []float64
}

var danmakuKnobs = []danmakuKnob{
	{"opacity", "不透明度", "弹幕文字的浓淡", func(d *danmakuPrefs) *float64 { return &d.Opacity }, 0.9,
		[]string{"30%", "50%", "70%", "90%", "100%"}, []float64{0.3, 0.5, 0.7, 0.9, 1}},
	{"scale", "字号", "弹幕文字的大小", func(d *danmakuPrefs) *float64 { return &d.Scale }, 1,
		[]string{"小", "标准", "大", "特大"}, []float64{0.8, 1, 1.25, 1.5}},
	{"speed", "滚动速度", "滚动弹幕横穿画面的快慢", func(d *danmakuPrefs) *float64 { return &d.Speed }, 1,
		[]string{"慢", "标准", "快", "极快"}, []float64{0.7, 1, 1.4, 1.8}},
	{"area", "显示区域", "弹幕占画面的高度，越小越不挡画面", func(d *danmakuPrefs) *float64 { return &d.Area }, 0.75,
		[]string{"1/4", "半屏", "3/4", "全屏"}, []float64{0.25, 0.5, 0.75, 1}},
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
	barMenu(c, "dm-settings-menu", btn, &b.dmSetOpen, 0, func() {
		ui.Column(c).Gap(10).Padding(6, 6, 4).Children(func() {
			for _, k := range danmakuKnobs {
				ui.Column(c.Key("dm-knob-" + k.key)).Gap(6).Children(func() {
					ui.Text(c, k.name).FontSize(12).TextColor(t.TextMuted).SingleLine()
					chosen := k.nearest(*k.value(d))
					if chips(c, "dm-knob-chips-"+k.key, &chosen, -1, k.labels...) {
						*k.value(d) = k.values[chosen]
						a.savePrefs()
					}
				})
			}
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
