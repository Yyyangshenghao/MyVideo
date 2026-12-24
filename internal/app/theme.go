package app

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	netimage "myvideo/internal/pics"
)

// The look of every window, after DESIGN.md: a charcoal ladder that leaves
// the color to the covers and to the platform being watched, whose brand
// color is the accent (themeFor), and red on the dot of a room that is live.
var (
	colSidebar      = ui.Hex("#000000")
	colLive         = ui.Hex("#FF4D5E")
	colScrim        = ui.RGBA(0, 0, 0, 0.62)
	colOfflineDim   = ui.RGBA(0, 0, 0, 0.5) // over the cover of a room off air
	colOnMedia      = ui.RGB(255, 255, 255)
	colOnMediaMuted = ui.RGBA(255, 255, 255, 0.62)
)

// pillRadius rounds a control into a pill whatever its height.
const pillRadius = 999

// darkTheme is the theme of 深色, and in either of what is over a picture
// (mediaTheme).
var darkTheme = &ui.Theme{
	Dark:            true,
	Background:      ui.Hex("#121212"),
	Surface:         ui.Hex("#1F1F1F"),
	SurfaceHover:    ui.Hex("#2A2A2A"),
	SurfacePressed:  ui.Hex("#333333"),
	Border:          ui.Hex("#2E2E2E"),
	Text:            ui.Hex("#F5F5F5"),
	TextMuted:       ui.Hex("#A7A7A7"),
	Accent:          ui.Hex("#F5F5F5"),
	AccentHover:     ui.Hex("#FFFFFF"),
	AccentPressed:   ui.Hex("#D6D6D6"),
	AccentText:      ui.Hex("#121212"),
	InactiveAccent:  ui.Hex("#B3B3B3"),
	Danger:          ui.Hex("#F3727F"),
	Warning:         ui.Hex("#FFA42B"),
	Success:         ui.Hex("#59D499"),
	Selection:       ui.RGBA(255, 255, 255, 0.24),
	Focus:           ui.RGBA(255, 255, 255, 0.7),
	FocusRingWidth:  2,
	FocusRingOffset: 1,
	Inverse:         ui.Hex("#F5F5F5"),
	InverseText:     ui.Hex("#121212"),
	Scrollbar:       ui.RGBA(255, 255, 255, 0.28),
	Radius:          8,
	Spacing:         4,
	FontSize:        13,
}

// lightTheme is the theme of 浅色: the same steps from a white canvas down.
var lightTheme = &ui.Theme{
	Background:      ui.Hex("#FFFFFF"),
	Surface:         ui.Hex("#F2F2F2"),
	SurfaceHover:    ui.Hex("#EAEAEA"),
	SurfacePressed:  ui.Hex("#DEDEDE"),
	Border:          ui.Hex("#E2E2E2"),
	Text:            ui.Hex("#1A1A1A"),
	TextMuted:       ui.Hex("#666666"),
	Accent:          ui.Hex("#1A1A1A"),
	AccentHover:     ui.Hex("#333333"),
	AccentPressed:   ui.Hex("#000000"),
	AccentText:      ui.Hex("#FFFFFF"),
	InactiveAccent:  ui.Hex("#8C8C8C"),
	Danger:          ui.Hex("#D42F3F"),
	Warning:         ui.Hex("#B26A00"),
	Success:         ui.Hex("#1E8E5A"),
	Selection:       ui.RGBA(0, 0, 0, 0.16),
	Focus:           ui.RGBA(0, 0, 0, 0.6),
	FocusRingWidth:  2,
	FocusRingOffset: 1,
	Inverse:         ui.Hex("#1F1F1F"),
	InverseText:     ui.Hex("#F5F5F5"),
	Scrollbar:       ui.RGBA(0, 0, 0, 0.28),
	Radius:          8,
	Spacing:         4,
	FontSize:        13,
}

// appTheme is the theme in use, darkTheme or lightTheme (setLight).
var appTheme = darkTheme

// setLight puts every window in lightTheme, or in darkTheme.
func setLight(on bool) {
	appTheme = darkTheme
	if on {
		appTheme = lightTheme
	}
	playerTheme = clearTheme(appTheme)
}

// inks are the colors a ui.Theme has no place for.
type inks struct {
	faint     ui.Color // under the muted ink: time, place, counts
	panel     ui.Color // the players' side card, and their dialogs
	gutter    ui.Color // round that card, and round the browser's swipe page
	pop       ui.Color // what floats: menus, 设置, the login
	well      ui.Color // sunk into pop: 设置's nav, a menu's segments
	scrim     ui.Color // over the window, under a dialog
	shadow    ui.Color // of what floats
	thread    ui.Color // the line down a thread of comments
	replyLink ui.Color // from the comment answered to the reply's field
	topic     ui.Color // what a comment links to, on Douyin
	biliLink  ui.Color // and on Bilibili
}

var (
	darkInks = inks{
		faint:  ui.RGBA(255, 255, 255, 0.4),
		panel:  ui.Hex("#181818"),
		gutter: colSidebar,
		pop:    ui.Hex("#1F1F1F"),
		well:   ui.Hex("#121212"),
		scrim:  colScrim,
		shadow: ui.RGBA(0, 0, 0, 0.5),
		// Opaque, as white 14% and 32% show on the panel: lines that meet,
		// where one branches off another, show no brighter.
		thread:    ui.Hex("#383838"),
		replyLink: ui.Hex("#626262"),
		topic:     ui.Hex("#F9CC66"),
		biliLink:  colBiliPink,
	}
	lightInks = inks{
		faint:     ui.RGBA(0, 0, 0, 0.52),
		panel:     ui.Hex("#FFFFFF"),
		gutter:    ui.Hex("#EDEDED"),
		pop:       ui.Hex("#FFFFFF"),
		well:      ui.Hex("#F5F5F5"),
		scrim:     ui.RGBA(0, 0, 0, 0.42),
		shadow:    ui.RGBA(0, 0, 0, 0.18),
		thread:    ui.Hex("#DBDBDB"),
		replyLink: ui.Hex("#ADADAD"),
		topic:     ui.Hex("#946200"), // the platforms' own are too pale to read on white
		biliLink:  ui.Hex("#C93A69"),
	}
)

// inksOf are the inks that go with the theme c builds with: over a picture
// (mediaTheme) the dark's, whatever the app's.
func inksOf(c *ui.Context) *inks { return inksIn(c.Theme()) }

func inksIn(t *ui.Theme) *inks {
	if t.Dark {
		return &darkInks
	}
	return &lightInks
}

// veil is white at alpha on the dark, black on the light: a faint ground or
// edge over whatever is under it, or at 1 the strongest ink.
func veil(c *ui.Context, alpha float32) ui.Color {
	if c.Theme().Dark {
		return ui.RGBA(255, 255, 255, alpha)
	}
	return ui.RGBA(0, 0, 0, alpha)
}

// brandColors are each platform's own color, the accent of what it shows:
// the main action, what is chosen, the played part of the progress. A
// platform without one keeps the theme's own near white, or near black.
var brandColors = map[string]struct{ accent, hover, pressed, text ui.Color }{
	"bilibili": {ui.Hex("#FB7299"), ui.Hex("#FC8BAB"), ui.Hex("#E3628A"), ui.Hex("#FFFFFF")},
	"douyin":   {ui.Hex("#FE2C55"), ui.Hex("#FF4D6F"), ui.Hex("#E0244A"), ui.Hex("#FFFFFF")},
	"huya":     {ui.Hex("#FF9600"), ui.Hex("#FFAA33"), ui.Hex("#E68600"), ui.Hex("#121212")},
}

// brandThemes holds themeFor's themes, made again when the font changes
// (setAppFont).
var brandThemes = map[brandTheme]*ui.Theme{}

type brandTheme struct {
	id   string
	base *ui.Theme
}

// themeFor is appTheme with platform id's brand color as its accent, for
// what shows that platform: the browser on it, its players.
func themeFor(id string) *ui.Theme { return branded(appTheme, id) }

// mediaTheme is themeFor's for what is over a picture, dark in 浅色 too: the
// controls are light on the picture's own shades. A player's window is
// built in it, and its side panel and dialogs in themeFor's.
func mediaTheme(id string) *ui.Theme { return branded(darkTheme, id) }

// branded is base with platform id's brand color as its accent.
func branded(base *ui.Theme, id string) *ui.Theme {
	b, ok := brandColors[id]
	if !ok {
		return base
	}
	k := brandTheme{id, base}
	if t := brandThemes[k]; t != nil {
		return t
	}
	t := *base
	t.Accent, t.AccentHover, t.AccentPressed, t.AccentText = b.accent, b.hover, b.pressed, b.text
	brandThemes[k] = &t
	return &t
}

// fillColors are an accent as the ground of what is written on it.
type fillColors struct{ rest, hover, pressed ui.Color }

// accentFill is t's accent as a ground for AccentText. Bilibili's pink is
// too light for white on it (2.6:1): its grounds are a step deeper, while
// what nothing is written on, as marks and progress, stays the pink itself.
func accentFill(t *ui.Theme) fillColors {
	if t.Accent == colBiliPink {
		return fillColors{ui.Hex("#E0487A"), ui.Hex("#E6588A"), ui.Hex("#C93A69")}
	}
	return fillColors{t.Accent, t.AccentHover, t.AccentPressed}
}

// raisedTheme is base for what stands on a floating surface (inks.pop): its
// controls a step further from it, as at base's they would be the very
// color of it, in the dark, and not show as buttons.
func raisedTheme(base *ui.Theme) *ui.Theme {
	k := brandTheme{"raised", base}
	if t := brandThemes[k]; t != nil {
		return t
	}
	t := *base
	if t.Dark {
		t.Surface, t.SurfaceHover, t.SurfacePressed = ui.Hex("#303030"), ui.Hex("#3A3A3A"), ui.Hex("#444444")
	} else {
		t.Surface, t.SurfaceHover, t.SurfacePressed = ui.Hex("#EBEBEB"), ui.Hex("#E1E1E1"), ui.Hex("#D6D6D6")
	}
	brandThemes[k] = &t
	return &t
}

var (
	iconBack     = svgIcon(`<path d="M14.5 6l-6 6 6 6"/>`)
	iconClear    = svgIcon(`<path d="M7.5 7.5l9 9M16.5 7.5l-9 9"/>`)
	iconOpenPage = svgIcon(`<path d="M13.5 5.5H18.5V10.5"/><path d="M18.5 5.5l-7 7"/><path d="M16.5 13.5v4a1.5 1.5 0 0 1-1.5 1.5H7a1.5 1.5 0 0 1-1.5-1.5V9A1.5 1.5 0 0 1 7 7.5h4"/>`)
	iconMore     = svgIcon(`<path d="M7 10l5 5 5-5"/>`)
	iconSend     = svgIcon(`<path d="M20.5 3.5L10.5 13.5"/><path d="M20.5 3.5l-6.3 17-3.7-7-7-3.7z" fill="currentColor"/>`)
	iconConfirm  = svgIcon(`<path d="M6 12.5l4 4 8-9"/>`)
	iconLogin    = svgIcon(`<circle cx="12" cy="8.5" r="3.5"/><path d="M5 19.5a7 7 0 0 1 14 0"/>`)
	iconLogout   = svgIcon(`<path d="M14 4.5H7a1.5 1.5 0 0 0-1.5 1.5v12A1.5 1.5 0 0 0 7 19.5h7"/><path d="M11 12h9.5M17 8.5l3.5 3.5-3.5 3.5"/>`)
	iconQR       = svgIcon(`<rect x="4" y="4" width="6" height="6" rx="1"/><rect x="14" y="4" width="6" height="6" rx="1"/><rect x="4" y="14" width="6" height="6" rx="1"/><path d="M14 14h2.5v2.5H14zM17.5 17.5H20V20h-2.5zM14 20h1M20 14v1"/>`)
	iconGlobe    = svgIcon(`<circle cx="12" cy="12" r="8.5"/><path d="M3.5 12h17M12 3.5c2.5 2.6 3.5 5.4 3.5 8.5s-1 5.9-3.5 8.5c-2.5-2.6-3.5-5.4-3.5-8.5s1-5.9 3.5-8.5z"/>`)
	iconShield   = svgIcon(`<path d="M12 3.5l7 2.8v5.2c0 4.4-3 7.7-7 9-4-1.3-7-4.6-7-9V6.3z"/><path d="M9 12l2.2 2.2L15.5 10"/>`)
	iconEnter    = svgIcon(`<path d="M5 12h12.5M13 7.5l4.5 4.5-4.5 4.5"/>`)
)

// iconPill is a round button showing only icon, named label in its tip and
// for assistive technology: the main action in near white (primary), the
// rest charcoal. Disabled dims it.
func iconPill(c *ui.Context, icon *ui.SVG, label string, primary bool) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Size(34, 34).Radius(17).Shrink(0).Cursor(ui.CursorPointer).Label(label).Tooltip(label).Transition(hoverFade)
	bg, fg := t.Surface, t.Text
	switch {
	case primary && b.Pressed():
		bg, fg = accentFill(t).pressed, t.AccentText
	case primary && b.Hovered():
		bg, fg = accentFill(t).hover, t.AccentText
	case primary:
		bg, fg = accentFill(t).rest, t.AccentText
	case b.Pressed():
		bg = t.SurfacePressed
	case b.Hovered():
		bg = t.SurfaceHover
	}
	return b.Background(bg).TextColor(fg).Center().Children(func() {
		ui.Icon(c, icon).Size(18, 18)
	})
}

// backPill is the round charcoal button that leaves a page for the one it
// came from: a chevron, label naming where it goes in its tip.
func backPill(c *ui.Context, label string) ui.Element {
	return iconPill(c, iconBack, label, false)
}

// clearSearch is the round button beside a search's title that clears it
// and goes back to the page it took the place of.
func clearSearch(c *ui.Context, key string) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key(key)).Size(28, 28).Radius(14).Shrink(0).Cursor(ui.CursorPointer).Label("清除搜索").Tooltip("清除搜索")
	bg, fg := t.Surface, t.TextMuted
	if b.Hovered() {
		bg, fg = t.SurfaceHover, t.Text
	}
	return b.Background(bg).TextColor(fg).Center().Children(func() {
		ui.Icon(c, iconClear).Size(14, 14)
	})
}

// Motion of the browser, after DESIGN.md: colors fade, things that move
// spring, and a page's content comes up from a little below.
var (
	hoverFade = ui.ElementTransition{Colors: true, Duration: 140 * time.Millisecond}
	pageEnter = ui.ElementTransition{Colors: true, Duration: 220 * time.Millisecond,
		Enter: &ui.Motion{Opacity: 0, Y: 10}, Exit: &ui.Motion{Opacity: 0}, ExitDuration: 160 * time.Millisecond}
	// chipsEnter cross-fades the top bar's chips from one group's to the
	// next in place, the new rising a little.
	chipsEnter = ui.ElementTransition{Colors: true, Duration: 200 * time.Millisecond,
		Enter: &ui.Motion{Opacity: 0, Y: 4}, Exit: &ui.Motion{Opacity: 0}, ExitDuration: 120 * time.Millisecond}
)

// chip is a pill choosing between pages: near white when chosen, the
// change of colours quick and in place, and the pill giving a little
// under a press.
func chip(c *ui.Context, label string, chosen bool) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Radius(pillRadius).Padding(6, 14).Cursor(ui.CursorPointer).Label(label).Role(ui.RoleTab).AccessSelected(chosen).
		Transition(hoverFade)
	bg, text := t.Surface, t.Text
	switch {
	case chosen:
		bg, text = accentFill(t).rest, t.AccentText
	case b.Pressed():
		bg = t.SurfacePressed
	case b.Hovered():
		bg = t.SurfaceHover
	}
	press := float32(1)
	if b.Pressed() {
		press = 0.94
	}
	sc := b.AnimateTo("press", press, ui.Snappy)
	return b.Background(bg).Scale(sc, sc).Children(func() {
		w := 400
		if chosen {
			w = 700
		}
		l := ui.Text(c, label).FontWeight(w).SingleLine()
		l.TextColor(l.AnimateColor("ink", text, ui.Animation{Duration: hoverFade.Duration}))
	})
}

// chips is a row of chips over labels, one of them *chosen; it reports a
// new choice. A hairline sets the labels from split on apart from those
// before, when split is inside them.
func chips(c *ui.Context, key string, chosen *int, split int, labels ...string) bool {
	t := c.Theme()
	changed := false
	ui.Row(c.Key(key)).Gap(8).AlignItems(ui.Center).Role(ui.RoleTabList).Children(func() {
		for i, l := range labels {
			if i == split && i > 0 {
				ui.Box(c.Key(key+"-split")).Size(1, 16).Margin(0, 4).Background(t.Border)
			}
			if chip(c.Key(key+"-"+l), l, i == *chosen).Clicked() && i != *chosen {
				*chosen, changed = i, true
			}
		}
	})
	return changed
}

// tabMark is the identity of the underline of a row of groupTabs: it slides to
// the tab chosen rather than jumping there.
type tabMark struct{ row string }

// groupTabs is a row of text tabs in the title row over labels, each as
// wide as its word at its boldest (so choosing one moves none), one of
// them *chosen (-1 for none): the chosen 16/700 in ink over a short
// near-white underline at the row's foot sliding across, the rest
// ink-muted brightening under the pointer. It reports a new choice.
func groupTabs(c *ui.Context, key string, chosen *int, labels ...string) bool {
	t := c.Theme()
	changed := false
	ui.Row(c.Key(key)).AlignSelf(ui.Stretch).Shrink(0).Gap(2).Role(ui.RoleTabList).Children(func() {
		for i, l := range labels {
			on := i == *chosen
			b := ui.ButtonBase(c.Key(key+"-"+l)).AlignSelf(ui.Stretch).Center().Padding(0, 10).
				Cursor(ui.CursorPointer).FocusRing(false).Label(l).Role(ui.RoleTab).AccessSelected(on)
			ink := t.TextMuted
			switch {
			case on:
				ink = t.Text
			case b.Hovered():
				ink = t.Text.Alpha(0.86)
			}
			b.Children(func() {
				if b.FocusVisible() { // inside the row: a ring round the tab would be cut by the window's top
					ui.Box(c).Absolute().Left(0).Right(0).Top(9).Bottom(9).Radius(8).Border(t.FocusRingWidth, t.Focus).IgnoreInput(true)
				}
				ui.Text(c, l).FontSize(16).FontWeight(700).SingleLine().Opacity(0).IgnoreInput(true) // the width
				w := 400
				if on {
					w = 700
				}
				ui.Row(c).Absolute().Left(0).Right(0).Top(0).Bottom(0).Center().IgnoreInput(true).Children(func() {
					txt := ui.Text(c, l).FontSize(16).FontWeight(w).SingleLine()
					txt.TextColor(txt.AnimateColor("ink", ink, ui.Animation{Duration: 160 * time.Millisecond}))
				})
				if on {
					ui.Row(c).Absolute().Left(0).Right(0).Bottom(6).Justify(ui.Center).IgnoreInput(true).Children(func() {
						ui.Box(c.Key("tab-mark")).Size(16, 3).Radius(2).Background(t.Accent).
							Transition(ui.ElementTransition{Match: tabMark{key}, Position: true, Size: true, Animation: &ui.Snappy})
					})
				}
			})
			if b.Clicked() && !on {
				*chosen, changed = i, true
			}
		}
	})
	return changed
}

// sortSwitch is a quiet choice between a few orders, as 最热 · 最新: words
// in a row, the chosen in ink 700 and the rest faint, brightening under the
// pointer. It reports a new choice.
func sortSwitch(c *ui.Context, key string, chosen *int, labels ...string) bool {
	return wordSwitch(c, key, 13, chosen, labels...)
}

// wordSwitch is sortSwitch in words size high.
func wordSwitch(c *ui.Context, key string, size float32, chosen *int, labels ...string) bool {
	t := c.Theme()
	changed := false
	ui.Row(c.Key(key)).Gap(4).AlignItems(ui.Center).Role(ui.RoleTabList).Label("排序").Children(func() {
		for i, l := range labels {
			if i > 0 {
				ui.Box(c.Key(key+"-dot-"+l)).Size(3, 3).Radius(2).Background(inksOf(c).faint)
			}
			on := i == *chosen
			b := ui.ButtonBase(c.Key(key+"-"+l)).Padding(4, 6).Radius(6).Cursor(ui.CursorPointer).Label(l).Role(ui.RoleTab).AccessSelected(on)
			ink := inksOf(c).faint
			switch {
			case on:
				ink = t.Text
			case b.Hovered():
				ink = t.TextMuted
			}
			b.Children(func() {
				// As wide as the word at 700, so choosing one moves none.
				ui.Text(c, l).FontSize(size).FontWeight(700).SingleLine().Opacity(0).IgnoreInput(true)
				w := 400
				if on {
					w = 700
				}
				ui.Row(c).Absolute().Left(0).Right(0).Top(0).Bottom(0).Center().IgnoreInput(true).Children(func() {
					txt := ui.Text(c, l).FontSize(size).FontWeight(w).SingleLine()
					txt.TextColor(txt.AnimateColor("ink", ink, ui.Animation{Duration: 160 * time.Millisecond}))
				})
			})
			if b.Clicked() && !on {
				*chosen, changed = i, true
			}
		}
	})
	return changed
}

// coverCard is a card of a grid of covers: bare at rest, surface-hover
// fading in under the pointer, and giving a little under a press. It
// reports whether the pointer is over it.
func coverCard(c *ui.Context, label string) (ui.Element, bool) {
	t := c.Theme()
	card := ui.Column(c).Grow(1).Gap(4).Padding(8).Radius(8).Cursor(ui.CursorPointer).Label(label).Focusable().Transition(hoverFade)
	hovered := card.Hovered()
	bg := t.SurfaceHover.Alpha(0)
	if hovered {
		bg = t.SurfaceHover
	}
	press := float32(1)
	if card.Pressed() {
		press = 0.97
	}
	s := card.AnimateTo("press", press, ui.Snappy)
	return card.Background(bg).Scale(s, s), hovered
}

// pageTitle is the title over a page's grid.
func pageTitle(c *ui.Context, s string) ui.Element {
	return ui.Text(c, s).FontSize(22).FontWeight(700).SingleLine().Ellipsis("…")
}

// emptyNote is what a page says while it has nothing to show.
func emptyNote(c *ui.Context, s string) ui.Element {
	return ui.Text(c, s).TextColor(c.Theme().TextMuted).TextAlign(ui.Center).MaxWidth(360)
}

var (
	iconEmptyLive   = svgIcon(`<circle cx="12" cy="12" r="2"/><path d="M8.5 15.5a5 5 0 0 1 0-7M15.5 8.5a5 5 0 0 1 0 7M5.6 18.4a9 9 0 0 1 0-12.8M18.4 5.6a9 9 0 0 1 0 12.8"/>`)
	iconEmptyVideo  = svgIcon(`<rect x="3.5" y="5.5" width="17" height="13" rx="3"/><path d="M10.5 9.5v5l4-2.5z"/>`)
	iconEmptySearch = svgIcon(`<circle cx="11" cy="11" r="6"/><path d="M15.5 15.5L20 20"/>`)
	iconEmptyLogin  = svgIcon(`<circle cx="12" cy="8.5" r="3.5"/><path d="M5 19.5a7 7 0 0 1 14 0"/>`)
	iconEmptyError  = svgIcon(`<circle cx="12" cy="12" r="8.5"/><path d="M12 7.5v5.5M12 16.4v.1"/>`)
)

// emptyState is a page with nothing to show: a muted icon in a charcoal
// circle over what it says, coming up as the page does. More, if given,
// adds what to do next under it.
func emptyState(c *ui.Context, key string, icon *ui.SVG, s string, more ...func()) {
	t := c.Theme()
	ui.Column(c.Key(key)).Grow(1).Center().Gap(14).Padding(24).Transition(pageEnter).Children(func() {
		ui.Box(c).Size(56, 56).Radius(28).Background(t.Surface).TextColor(t.TextMuted).Center().Children(func() {
			ui.Icon(c, icon).Size(24, 24)
		})
		emptyNote(c, s).MaxLines(3).Ellipsis("…")
		for _, f := range more {
			f()
		}
	})
}

// badge is a short text over a cover.
func badge(c *ui.Context, s string) ui.Element {
	return ui.Text(c, s).FontSize(11).FontWeight(700).FontFeatures("tnum").TextColor(colOnMedia).
		Padding(2, 6).Radius(4).Background(colScrim)
}

// liveBadge is a live room's heat over its cover, after a red dot.
func liveBadge(c *ui.Context, s string) ui.Element {
	return ui.Row(c).Gap(5).AlignItems(ui.Center).Padding(2, 7, 2, 6).Radius(4).Background(colScrim).Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(colLive)
		ui.Text(c, s).FontSize(11).FontWeight(700).FontFeatures("tnum").TextColor(colOnMedia)
	})
}

// offlineBadge marks the cover of a room not live now.
func offlineBadge(c *ui.Context) ui.Element {
	return ui.Row(c).Padding(2, 7).Radius(4).Background(colScrim).Children(func() {
		ui.Text(c, "未开播").FontSize(11).FontWeight(700).TextColor(colOnMedia)
	})
}

var (
	iconStarSolid  = svgIcon(`<path d="M12 3.6l2.6 5.3 5.8.8-4.2 4.1 1 5.8-5.2-2.7-5.2 2.7 1-5.8-4.2-4.1 5.8-.8z" fill="currentColor"/>`)
	iconHeartSolid = svgIcon(`<path d="M12 19.5s-7.5-4.4-7.5-10a4.2 4.2 0 0 1 7.5-2.6 4.2 4.2 0 0 1 7.5 2.6c0 5.6-7.5 10-7.5 10z" fill="currentColor"/>`)
)

// followBadge marks the cover of a room whose streamer the account
// follows: a white heart on scrim, or, marked 特别关注, a near-black star
// on near-white, as other states done are.
func followBadge(c *ui.Context, special bool) ui.Element {
	t := c.Theme()
	bg, ink, icon := colScrim, colOnMedia, iconHeartSolid
	if special {
		bg, ink, icon = accentFill(t).rest, t.AccentText, iconStarSolid
	}
	return ui.Box(c).Size(22, 22).Radius(11).Background(bg).TextColor(ink).Center().IgnoreInput(true).Children(func() {
		ui.Icon(c, icon).Size(12, 12)
	})
}

var (
	iconPlay  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M8 5.5v13a1 1 0 0 0 1.5.86l10.6-6.5a1 1 0 0 0 0-1.72L9.5 4.64A1 1 0 0 0 8 5.5z" fill="currentColor"/></svg>`))
	iconPause = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="6" y="5" width="4" height="14" rx="1" fill="currentColor"/><rect x="14" y="5" width="4" height="14" rx="1" fill="currentColor"/></svg>`))
)

var coverZoom = ui.Animation{Duration: 240 * time.Millisecond}

// cover is a card's picture, filling its frame, which draws in a little
// as the pointer comes over the card.
func cover(c *ui.Context, url string, hovered bool) {
	img := netPic(c, url, netimage.Options{MaxSide: coverSide}).Fill()
	target := float32(1)
	if hovered {
		target = 1.04
	}
	z := img.AnimateTo("zoom", target, coverZoom)
	img.Scale(z, z)
}

// coverPlay is the near-white circle that comes up over a card's picture
// under the pointer: what a click does.
func coverPlay(c *ui.Context, hovered bool) {
	t := c.Theme()
	layer := ui.Column(c.Key("cover-play")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().IgnoreInput(true)
	target := float32(0)
	if hovered {
		target = 1
	}
	layer.Opacity(layer.AnimateTo("fade", target, hudFade)).Children(func() {
		disc := ui.Box(c.Key("disc")).Size(44, 44).Radius(22).Background(accentFill(t).rest).TextColor(t.AccentText).Center().
			Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.5))
		s := disc.AnimateTo("pop", 0.8+0.2*target, ui.Snappy)
		disc.Scale(s, s).Children(func() {
			ui.Icon(c, iconPlay).Size(20, 20)
		})
	})
}

// Card grids: items at least cardMin wide (more in a big window: fitMin), cardGap apart, inside
// cardPadX on each side, below a row of cardPadTop that the top fades in.
const (
	cardMin    = 232
	cardGap    = 8
	cardPadX   = 16
	cardPadTop = 8
	cardFade   = 14

	roomText     = 50 // a room card's title and owner, under its cover, roomCoverGap below it
	roomCoverGap = 10
	videoText    = 64 // a video card's two lines of title and its byline

	posterMin  = 156 // a season's upright poster, at 3:4
	posterText = 46  // its title and episodes
)

// cardRowHeight is how high a row of cards is in a grid as wide as the
// window: the card's padding, its cover at 16:9 across the column, then
// text high, so rows neither crop the cards nor leave gaps between them.
func cardRowHeight(c *ui.Context, text float32) float32 {
	return gridRowHeight(c, cardMin, 9.0/16, text)
}

// gridRowHeight is cardRowHeight for cards at least min wide whose cover
// is tall times as high as it is wide.
func gridRowHeight(c *ui.Context, min, tall, text float32) float32 {
	w, _ := c.Size()
	inner := w - 2*cardPadX
	m := fitMin(inner, min)
	cols := max(1, int((inner+cardGap)/(m+cardGap)))
	col := (inner - cardGap*float32(cols-1)) / float32(cols)
	if col < m {
		col = m
	}
	return 8 + (col-16)*tall + text + 8
}

// Past gridRef wide, a grid's cards grow with it, up to gridGrow times
// their least width, and a row holds at most gridMaxCols cards of cardMin
// (more of narrower ones), so a big window shows bigger cards rather than
// a wall of small ones.
const (
	gridRef     = 1500
	gridGrow    = 1.35
	gridMaxCols = 7
)

// fitMin is the least width a grid inner wide gives cards at least least
// wide: least, grown with the width past gridRef, and more where the row
// would hold more than its share of gridMaxCols.
func fitMin(inner, least float32) float32 {
	m := least * max(1, min(inner/gridRef, gridGrow))
	most := max(gridMaxCols, int(math.Round(gridMaxCols*cardMin/float64(least))))
	if int((inner+cardGap)/(m+cardGap)) > most {
		m = (inner+cardGap)/float32(most+1) - cardGap + 0.5
	}
	return m
}

// gridMin is fitMin for a grid as wide as c's window; GridView takes it as
// its items' least width, as gridRowHeight and gridCols reckon them.
func gridMin(c *ui.Context, least float32) float32 {
	w, _ := c.Size()
	return fitMin(w-2*cardPadX, least)
}

// cardGrid lays out the grid grid builds and fades its top edge, so what
// scrolls up goes under the page's header rather than being cut there.
// The fade is the page's background laid over the edge, not a mask: a
// mask has the GPU mask each thing drawn, which took a scrolling grid of
// covers from under a millisecond a frame to over 20.
func cardGrid(c *ui.Context, grid func() ui.Element) ui.Element {
	bg := c.Theme().Background
	var g ui.Element
	ui.Column(c).Grow(1).Children(func() {
		g = grid().Grow(1).Padding(cardPadTop, cardPadX, 24).Gap(cardGap).Transition(pageEnter)
		ui.Box(c).Absolute().Top(0).Left(0).Right(cardPadX).Height(cardFade).IgnoreInput(true).
			LinearGradient(ui.LinearGradient{From: bg, To: bg.Alpha(0), Angle: 180})
	})
	return g
}

// stageWait is what a player shows until its picture comes: the cover,
// blurred and darkened, under body (a spinner and what is happening, or
// the error and a way to try again), so the window is never a black hole.
func stageWait(c *ui.Context, cover string, body func()) {
	if cover != "" {
		netPic(c, cover, netimage.Options{MaxSide: coverSide}).Absolute().Top(-60).Left(-60).Right(-60).Bottom(-60).
			Blur(48).Opacity(0.5).IgnoreInput(true)
	}
	ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(12).Padding(24).
		Background(ui.RGBA(0, 0, 0, 0.4)).Children(body)
}

// stageError is a player's error: at most three lines, centred.
func stageError(c *ui.Context, err error) ui.Element {
	return ui.Text(c, humanErr(err)).TextColor(colOnMedia).FontSize(15).FontWeight(700).MaxLines(3).Ellipsis("…").
		TextAlign(ui.Center).MaxWidth(420)
}

// skeletonGrid stands for a grid of cards while its first page loads.
func skeletonGrid(c *ui.Context, key string, text float32) {
	t := c.Theme()
	cardGrid(c, func() ui.Element {
		return ui.GridView(c.Key(key), nil, 12, gridMin(c, cardMin), cardRowHeight(c, text), func(int) {
			ui.Column(c).Grow(1).Gap(8).Padding(8).Children(func() {
				ui.Box(c).AspectRatio(16.0 / 9).Radius(6).Background(t.Surface).MarginBottom(2)
				ui.Box(c).Height(12).WidthPercent(78).Radius(4).Background(t.Surface)
				ui.Box(c).Height(10).WidthPercent(42).Radius(4).Background(t.Surface)
			})
		})
	}).IgnoreInput(true).Label("正在加载")
}

var (
	iconViews   = svgIcon(`<rect x="3.5" y="5" width="17" height="14" rx="3.5"/><path d="M10.5 9.6v4.8l4-2.4z" fill="currentColor"/>`)
	iconDanmaku = svgIcon(`<rect x="3.5" y="5" width="17" height="14" rx="3.5"/><path d="M7.5 10h5M14.5 10h2M7.5 14h2M11.5 14h5"/>`)
)

// coverShadeDark is how dark a cover's foot is made: white on the whitest
// picture reads at 4.5:1 where the counts stand.
const coverShadeDark = 0.78

// coverShade darkens the foot of a cover so what is written over it
// reads on any picture.
func coverShade(c *ui.Context) {
	ui.Box(c).Absolute().Left(0).Right(0).Bottom(0).HeightPercent(42).IgnoreInput(true).
		LinearGradient(ui.LinearGradient{From: ui.RGBA(0, 0, 0, 0), To: ui.RGBA(0, 0, 0, coverShadeDark), Angle: 180})
}

// coverStat is a count over a cover's shade: a small icon, then the count.
func coverStat(c *ui.Context, icon *ui.SVG, n int64) {
	ui.Row(c).Gap(3).AlignItems(ui.Center).TextColor(colOnMedia).Children(func() {
		ui.Icon(c, icon).Size(15, 15)
		ui.Text(c, count(n)).FontSize(12).FontFeatures("tnum").TextColor(colOnMedia).SingleLine()
	})
}

// coverText is a short text over a cover's shade, as its length.
func coverText(c *ui.Context, s string) ui.Element {
	return ui.Text(c, s).FontSize(12).FontFeatures("tnum").TextColor(colOnMedia).SingleLine()
}

// rankBadge is a cover's place in a ranking: the first three in near
// white, the rest on the scrim.
func rankBadge(c *ui.Context, rank int) ui.Element {
	t := c.Theme()
	bg, fg, size := colScrim, colOnMedia, float32(12)
	if rank <= 3 {
		bg, fg, size = accentFill(t).rest, t.AccentText, 14
	}
	return ui.Row(c).MinWidth(22).Height(22).Padding(0, 6).Radius(5).Background(bg).Center().Children(func() {
		ui.Text(c, fmt.Sprint(rank)).FontSize(size).FontWeight(700).FontFeatures("tnum").TextColor(fg).SingleLine()
	})
}

// upTag marks a byline as an uploader's, as Bilibili writes UP before
// the name.
func upTag(c *ui.Context) ui.Element {
	t := c.Theme()
	return ui.Text(c, "UP").FontSize(9).FontWeight(700).TextColor(t.TextMuted).Padding(0, 3).Radius(3).
		Border(1, t.TextMuted.Alpha(0.7)).Shrink(0).SingleLine()
}

// mediaTag is a platform's word on a poster, as 独家 or 会员: near white
// in its top corner.
func mediaTag(c *ui.Context, s string) ui.Element {
	t := c.Theme()
	return ui.Text(c, s).FontSize(11).FontWeight(700).TextColor(t.AccentText).Padding(2, 6).Radius(4).Background(accentFill(t).rest).SingleLine()
}

// posterSkeleton is skeletonGrid for a grid of upright posters, rowH high.
func posterSkeleton(c *ui.Context, key string, rowH float32) {
	t := c.Theme()
	cardGrid(c, func() ui.Element {
		return ui.GridView(c.Key(key), nil, 12, gridMin(c, posterMin), rowH, func(int) {
			ui.Column(c).Grow(1).Gap(8).Padding(8).Children(func() {
				ui.Box(c).AspectRatio(3.0 / 4).Radius(6).Background(t.Surface).MarginBottom(2)
				ui.Box(c).Height(12).WidthPercent(78).Radius(4).Background(t.Surface)
				ui.Box(c).Height(10).WidthPercent(42).Radius(4).Background(t.Surface)
			})
		})
	}).IgnoreInput(true).Label("正在加载")
}
