package app

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

// The look of every window, after DESIGN.md: an achromatic charcoal ladder
// where the covers are the only color, a near-white pill for the main
// action, and red only on the dot of a room that is live.
var (
	colSidebar      = ui.Hex("#000000")
	colLive         = ui.Hex("#FF4D5E")
	colScrim        = ui.RGBA(0, 0, 0, 0.62)
	colOnMedia      = ui.RGB(255, 255, 255)
	colOnMediaMuted = ui.RGBA(255, 255, 255, 0.62)
)

// pillRadius rounds a control into a pill whatever its height.
const pillRadius = 999

var appTheme = &ui.Theme{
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

// pill is a button as a pill: the secondary actions in the charcoal
// surface, the main one (ui.PrimaryButton) in near white.
func pill(e ui.Element) ui.Element { return e.Radius(pillRadius).Padding(6, 16) }

var (
	iconBack  = svgIcon(`<path d="M14.5 6l-6 6 6 6"/>`)
	iconClear = svgIcon(`<path d="M7.5 7.5l9 9M16.5 7.5l-9 9"/>`)
)

// backPill is the charcoal pill that leaves a page for the one it came
// from: a chevron, then where it goes.
func backPill(c *ui.Context, label string) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Height(32).Padding(0, 14, 0, 8).Gap(4).Radius(pillRadius).Shrink(0).Cursor(ui.CursorPointer).Label(label)
	bg := t.Surface
	if b.Hovered() {
		bg = t.SurfaceHover
	}
	return b.Background(bg).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, iconBack).Size(18, 18)
		ui.Text(c, label).SingleLine()
	})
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

// chip is a pill choosing between pages: near white when chosen.
func chip(c *ui.Context, label string, chosen bool) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Radius(pillRadius).Padding(6, 14).Cursor(ui.CursorPointer).Label(label).Role(ui.RoleTab).AccessSelected(chosen)
	text := t.Text
	switch {
	case chosen:
		b.Background(t.Accent)
		text = t.AccentText
	case b.Hovered():
		b.Background(t.SurfaceHover)
	default:
		b.Background(t.Surface)
	}
	return b.Children(func() {
		w := 400
		if chosen {
			w = 700
		}
		ui.Text(c, label).FontWeight(w).TextColor(text).SingleLine()
	})
}

// chips is a row of chips over labels, one of them *chosen; it reports a
// new choice.
func chips(c *ui.Context, key string, chosen *int, labels ...string) bool {
	changed := false
	ui.Row(c.Key(key)).Gap(8).AlignItems(ui.Center).Role(ui.RoleTabList).Children(func() {
		for i, l := range labels {
			if chip(c.Key(key+"-"+l), l, i == *chosen).Clicked() && i != *chosen {
				*chosen, changed = i, true
			}
		}
	})
	return changed
}

// pageTitle is the title over a page's grid.
func pageTitle(c *ui.Context, s string) ui.Element {
	return ui.Text(c, s).FontSize(22).FontWeight(700).SingleLine().Ellipsis("…")
}

// emptyNote is what a page says while it has nothing to show.
func emptyNote(c *ui.Context, s string) ui.Element {
	return ui.Text(c, s).TextColor(c.Theme().TextMuted).TextAlign(ui.Center).MaxWidth(360)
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
	iconPlay  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M8 5.5v13a1 1 0 0 0 1.5.86l10.6-6.5a1 1 0 0 0 0-1.72L9.5 4.64A1 1 0 0 0 8 5.5z" fill="currentColor"/></svg>`))
	iconPause = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="6" y="5" width="4" height="14" rx="1" fill="currentColor"/><rect x="14" y="5" width="4" height="14" rx="1" fill="currentColor"/></svg>`))
)

// playButton is the near-white circle that plays and pauses.
func playButton(c *ui.Context, playing bool) ui.Element {
	t := c.Theme()
	label, icon := "播放", iconPlay
	if playing {
		label, icon = "暂停", iconPause
	}
	b := ui.ButtonBase(c).Size(36, 36).Shrink(0).Radius(18).Cursor(ui.CursorPointer).Label(label).Tooltip(label + "（空格）")
	bg := t.Accent
	if b.Hovered() {
		bg = t.AccentHover
	}
	return b.Background(bg).TextColor(t.AccentText).Children(func() {
		ui.Icon(c, icon).Size(18, 18)
	})
}

var coverZoom = ui.Animation{Duration: 240 * time.Millisecond}

// cover is a card's picture, filling its frame, which draws in a little
// as the pointer comes over the card.
func cover(c *ui.Context, url string, hovered bool) {
	img := netimage.Image(c, url, netimage.Options{MaxSide: 480}).Fill()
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
		ui.Box(c).Size(44, 44).Radius(22).Background(t.Accent).TextColor(t.AccentText).Center().
			Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.5)).Children(func() {
			ui.Icon(c, iconPlay).Size(20, 20)
		})
	})
}

// Card grids: items at least cardMin wide, cardGap apart, inside
// cardPadX on each side, below a row of cardPadTop that the top fades in.
const (
	cardMin    = 232
	cardGap    = 8
	cardPadX   = 16
	cardPadTop = 8
	cardFade   = 14

	roomText  = 46 // a room card's title and owner, under its cover
	videoText = 64 // a video card's two lines of title and its byline
)

// cardRowHeight is how high a row of cards is in a grid as wide as the
// window: the card's padding, its cover at 16:9 across the column, then
// text high, so rows neither crop the cards nor leave gaps between them.
func cardRowHeight(c *ui.Context, text float32) float32 {
	w, _ := c.Size()
	inner := w - 2*cardPadX
	cols := max(1, int((inner+cardGap)/(cardMin+cardGap)))
	col := (inner - cardGap*float32(cols-1)) / float32(cols)
	if col < cardMin {
		col = cardMin
	}
	return 8 + (col-16)*9/16 + text + 8
}

// cardGrid lays out a grid of cards and fades its top edge, so what
// scrolls up goes under the page's header rather than being cut there.
func cardGrid(c *ui.Context, g ui.Element) ui.Element {
	_, h := c.Size()
	at := float32(cardFade) / max(h-100, 200)
	black := ui.RGB(0, 0, 0)
	return g.Grow(1).Padding(cardPadTop, cardPadX, 24).Gap(cardGap).
		MaskLinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: ui.Transparent, At: 0}, {Color: black, At: at}, {Color: black, At: 1}}})
}

// stageWait is what a player shows until its picture comes: the cover,
// blurred and darkened, under body (a spinner and what is happening, or
// the error and a way to try again), so the window is never a black hole.
func stageWait(c *ui.Context, cover string, body func()) {
	if cover != "" {
		netimage.Image(c, cover, netimage.Options{MaxSide: 480}).Absolute().Top(-60).Left(-60).Right(-60).Bottom(-60).
			Blur(48).Opacity(0.5).IgnoreInput(true)
	}
	ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(12).Padding(24).
		Background(ui.RGBA(0, 0, 0, 0.4)).Children(body)
}

// stageError is a player's error: at most three lines, centred.
func stageError(c *ui.Context, err error) ui.Element {
	return ui.Text(c, err.Error()).TextColor(colOnMedia).FontSize(15).FontWeight(700).MaxLines(3).Ellipsis("…").
		TextAlign(ui.Center).MaxWidth(420)
}

// skeletonGrid stands for a grid of cards while its first page loads.
func skeletonGrid(c *ui.Context, key string, text float32) {
	t := c.Theme()
	cardGrid(c, ui.GridView(c.Key(key), nil, 12, cardMin, cardRowHeight(c, text), func(int) {
		ui.Column(c).Grow(1).Gap(8).Padding(8).Children(func() {
			ui.Box(c).AspectRatio(16.0 / 9).Radius(6).Background(t.Surface).MarginBottom(2)
			ui.Box(c).Height(12).WidthPercent(78).Radius(4).Background(t.Surface)
			ui.Box(c).Height(10).WidthPercent(42).Radius(4).Background(t.Surface)
		})
	})).IgnoreInput(true).Label("正在加载")
}
