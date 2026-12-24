package app

import (
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

// iconFont is 设置 › 外观's: a letter A over its baseline.
var iconFont = chromeIcon(`<path d="M6 18.5L12 5l6 13.5M8.3 13.5h7.4"/>`)

// What a font setting left empty shows as: the system's interface font
// for the app, the app's font for danmaku.
const (
	fontSystem    = "系统默认"
	fontFollowApp = "跟随界面字体"
)

// fontNames lists the families installed, asked of the system once: the
// first call takes a while with many fonts.
var fontNames = sync.OnceValue(func() []string {
	var out []string
	for _, f := range ui.FontFamilies() {
		out = append(out, f.Name)
	}
	return out
})

// setAppFont gives every window's text family, "" the system's.
func setAppFont(family string) {
	for _, t := range []*ui.Theme{darkTheme, lightTheme, playerTheme} {
		t.Font = family
	}
	clear(brandThemes)
}

// fontPick is the state of a font picker: whether its panel shows, what
// is typed to filter it, and the row the arrow keys are on.
type fontPick struct {
	open  bool
	query string
	sel   int
	list  ui.ListState
}

// fontSample is what each font of a picker shows itself in.
const fontSample = "Aa 弹幕"

// matchFonts lists those of names containing q, whatever the case, those
// starting with it first; all of them for an empty q.
func matchFonts(names []string, q string) []string {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return names
	}
	var first, rest []string
	for _, n := range names {
		switch l := strings.ToLower(n); {
		case strings.HasPrefix(l, q):
			first = append(first, n)
		case strings.Contains(l, q):
			rest = append(rest, n)
		}
	}
	return append(first, rest...)
}

// fontPicker is a pill showing the font of *family, empty the name of
// none, and the panel it opens: a search field over the fonts installed,
// each with a sample in itself; width 0 fills the row. It reports a
// change, made to *family.
// st is the picker's own: one per window it shows in.
func fontPicker(c *ui.Context, st *fontPick, key, label, empty string, family *string, width float32) bool {
	t := c.Theme()
	cur := *family
	if cur == "" {
		cur = empty
	}
	btn := ui.ButtonBase(c.Key(key)).Row().Height(34).Padding(0, 10, 0, 14).Gap(8).Radius(pillRadius).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(label).Tooltip(label).Transition(hoverFade)
	if width > 0 {
		btn.Width(width)
	} else {
		btn.Grow(1).Shrink(1).MinWidth(0)
	}
	// Outlined while hovered or open: the row under it lights up too.
	edge := t.Text.Alpha(0)
	if btn.Hovered() || st.open {
		edge = t.Text.Alpha(0.22)
	}
	btn.Background(t.SurfacePressed).Border(1, edge).Children(func() {
		ui.Text(c, cur).FontSize(13).Grow(1).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")
		ui.Icon(c, iconMore).Size(14, 14).TextColor(t.TextMuted).Shrink(0)
	})

	if btn.Clicked() {
		st.open = !st.open
		if st.open {
			st.query, st.sel = "", 0
			if i := slices.Index(fontNames(), cur); i >= 0 {
				st.sel = i + 1 // after the default
			}
			st.list.ScrollTo(st.sel, ui.Center)
		}
	}
	if !st.open {
		return false // the fonts are listed, the first time slowly, only for the panel
	}
	// The rows: the default, unless filtered away, then the fonts.
	rows := append(matchFonts([]string{empty}, st.query), matchFonts(fontNames(), st.query)...)
	st.sel = max(0, min(st.sel, len(rows)-1))

	changed := false
	choose := func(v string) {
		st.open = false
		if v == empty {
			v = ""
		}
		if v != *family {
			*family, changed = v, true
		}
	}
	ui.PopoverBase(c.Key(key+"-panel"), btn, &st.open, func(panel ui.Element) {
		panel.AttachTo(btn, ui.AnchorBottomEnd, ui.AnchorTopEnd).MarginTop(6).Width(320).Padding(8).Gap(6).
			Radius(14).Background(inksOf(c).pop).Border(1, t.Border).Shadow(0, 8, 24, 0, inksOf(c).shadow).
			Label(label).Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.97, Y: -4}, Exit: &ui.Motion{Opacity: 0}})
		panel.Children(func() {
			f := ui.SearchField(c.Key(key+"-search"), &st.query).Placeholder("搜索字体").Label("搜索字体").
				Height(32).Radius(pillRadius).AutoFocus()
			if f.Changed() {
				st.sel = 0
				st.list.ScrollTo(0, ui.Start)
			}
			f.OnShortcut(0, ui.KeyDown, func() { st.sel = min(st.sel+1, len(rows)-1); st.list.ScrollIntoView(st.sel) })
			f.OnShortcut(0, ui.KeyUp, func() { st.sel = max(st.sel-1, 0); st.list.ScrollIntoView(st.sel) })
			if f.Submitted() && len(rows) > 0 {
				choose(rows[st.sel])
			}
			if len(rows) == 0 {
				ui.Text(c, "没有匹配的字体").FontSize(12).TextColor(t.TextMuted).Padding(16, 0).TextAlign(ui.Center)
				return
			}
			const rowH = 36
			ui.List(c.Key(key+"-list"), &st.list, len(rows), func(i int) {
				name := rows[i]
				on := name == cur
				b := ui.ButtonBase(c.Key("font:"+name)).Row().Height(rowH).Padding(0, 10, 0, 12).Gap(10).Radius(8).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(name).Role(ui.RoleMenuItemRadio).Checked(on).FocusRing(false)
				if b.Hovered() && st.sel != i {
					st.sel = i
				}
				switch {
				case b.Pressed():
					b.Background(t.SurfacePressed)
				case i == st.sel:
					b.Background(t.SurfaceHover)
				}
				b.Children(func() {
					w := 400
					if on {
						w = 700
					}
					ui.Text(c, name).FontSize(13).FontWeight(w).Grow(1).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")
					sample := ui.Text(c, fontSample).FontSize(15).TextColor(t.TextMuted).Shrink(0).SingleLine()
					if name != empty {
						sample.Font(name)
					}
					ui.Box(c).Size(16, 16).Shrink(0).Center().Children(func() {
						if on {
							ui.Icon(c, iconCheck).Size(16, 16).TextColor(t.Text)
						}
					})
				})
				if b.Clicked() {
					choose(name)
				}
			}).Height(float32(min(len(rows), 8)) * rowH)
		})
	})
	return changed
}

// appearanceSection is 外观 in 设置: light or dark, how large the windows'
// content is, and the font of its text.
func (a *App) appearanceSection(c *ui.Context) {
	a.themeRow(c)
	a.scaleRow(c)
	settingRow(c, "setting-font", "界面字体", "所有窗口的文字；字体不含的字符由系统字体补上", func() {
		if fontPicker(c, &a.fontPick, "setting-font-picker", "界面字体", fontSystem, &a.font, 220) {
			setAppFont(a.font)
			a.savePrefs()
			a.redrawAll()
		}
	})
}

// redrawAll redraws the main window and every player, for a change of
// look they all share.
func (a *App) redrawAll() {
	a.windowsChanged()
	for _, m := range a.managedWindows() {
		if w := m.window(); w != nil && !w.IsDestroyed() {
			w.Invalidate()
		}
	}
}
