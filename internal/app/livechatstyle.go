package app

import (
	"strconv"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/site"
)

// How each platform's chat looks in the side panel, after its own app's:
// every danmaku a bubble of its own, the sender's badges at its start as
// small chips in the platform's colors (its level, the fan medal they
// wear, their noble rank), then their name in the platform's ink and what
// they said, the whole wrapping as one line of text.

// chatStyle is one platform's look.
type chatStyle struct {
	name  ui.Color // the sender's name
	light ui.Color // and on a light panel
	mine  ui.Color // the name of one sent from here; none colOnMedia
	level func(n int) []ui.Span
	fans  func(name string, n int) []ui.Span
	noble func(name string, n int) []ui.Span
}

// Sizes of the bubble's text and of its badges.
const (
	chatTextSize  = 14
	chatBadgeSize = 10.5
)

// chatBubble is a bubble's ground.
func chatBubble(c *ui.Context) ui.Color {
	if c.Theme().Dark {
		return ui.RGBA(255, 255, 255, 0.065)
	}
	return c.Theme().Surface
}

// on is s in t's colors.
func (s chatStyle) on(t *ui.Theme) chatStyle {
	if !t.Dark {
		s.name, s.mine = s.light, t.Text
	}
	return s
}

// badgeChip is a badge's piece: text on bg, rounded, padded as an inline box.
func badgeChip(text string, ink, bg ui.Color) ui.Span {
	return ui.Span{Text: text, Size: chatBadgeSize, Weight: 700, Color: ink, Background: bg, Radius: 8,
		PaddingX: 5, PaddingY: 2, Features: "tnum"}
}

// tier is the color a level of 1 to 50 or so takes: blue, indigo, purple,
// orange, then red, as both apps step their badges up.
func tier(n int, steps ...int) ui.Color {
	colors := []ui.Color{ui.Hex("#3E7BFA"), ui.Hex("#5B5BF0"), ui.Hex("#9B51E0"), ui.Hex("#F2994A"), ui.Hex("#EB5757")}
	for i, s := range steps {
		if n < s {
			return colors[i]
		}
	}
	return colors[len(colors)-1]
}

// fansTier is a fan medal's color by its level, green first, as Huya's
// and Bilibili's medals step up.
func fansTier(n int) ui.Color {
	switch {
	case n < 6:
		return ui.Hex("#21A366")
	case n < 11:
		return ui.Hex("#2F80ED")
	case n < 16:
		return ui.Hex("#8E54E9")
	case n < 21:
		return ui.Hex("#E9853B")
	}
	return ui.Hex("#E2457A")
}

var (
	chipInk  = ui.RGB(255, 255, 255)
	nobleBg  = ui.Hex("#C9A250")
	nobleInk = ui.Hex("#2A1E05")
)

var chatStyles = map[string]chatStyle{
	// 虎牙: grey names; a blue ◆ level, the medal its level then its name
	// on the medal's green, a gold noble rank.
	"huya": {
		name:  ui.RGBA(255, 255, 255, 0.55),
		light: ui.RGBA(0, 0, 0, 0.58),
		level: func(n int) []ui.Span {
			return []ui.Span{badgeChip("◆ "+strconv.Itoa(n), chipInk, tier(n, 10, 20, 30, 40))}
		},
		fans: func(name string, n int) []ui.Span {
			return []ui.Span{badgeChip(strconv.Itoa(n)+" "+name, chipInk, fansTier(n))}
		},
		noble: func(name string, _ int) []ui.Span { return []ui.Span{badgeChip(name, nobleInk, nobleBg)} },
	},
	// 抖音: light blue names; a ◆ honor level, the fan club its level on
	// amber.
	"douyin": {
		name:  ui.Hex("#9CCBFF"),
		light: ui.Hex("#2F6DA8"),
		level: func(n int) []ui.Span {
			return []ui.Span{badgeChip("◆ "+strconv.Itoa(n), chipInk, tier(n, 10, 20, 30, 40).Alpha(0.85))}
		},
		fans: func(_ string, n int) []ui.Span {
			return []ui.Span{badgeChip("♥ "+strconv.Itoa(n), ui.Hex("#5A3300"), ui.Hex("#F7B84B"))}
		},
		noble: func(name string, _ int) []ui.Span { return []ui.Span{badgeChip(name, nobleInk, nobleBg)} },
	},
	// 哔哩哔哩: grey-blue names; the medal its name on its color, then its
	// level, the 大航海 rank in blue, purple or gold.
	"bilibili": {
		name:  ui.Hex("#9DB4CF"),
		light: ui.Hex("#56697F"),
		level: func(n int) []ui.Span {
			return []ui.Span{badgeChip("荣耀 "+strconv.Itoa(n), chipInk, tier(n, 10, 20, 30, 40))}
		},
		fans: func(name string, n int) []ui.Span {
			return []ui.Span{badgeChip(name+" "+strconv.Itoa(n), chipInk, fansTier(n))}
		},
		noble: func(name string, n int) []ui.Span {
			bg := []ui.Color{1: ui.Hex("#E9A23B"), 2: ui.Hex("#9B51E0"), 3: ui.Hex("#3E7BFA")}
			return []ui.Span{badgeChip(name, chipInk, bg[min(max(n, 1), 3)])}
		},
	},
}

// chatStyleOf is the platform's look, or 虎牙's for one without its own.
func chatStyleOf(platform string) chatStyle {
	if s, ok := chatStyles[platform]; ok {
		return s
	}
	return chatStyles["huya"]
}

// spans are ln as its bubble's text: the badges, the name, what was
// said, its emoji as boxes whose pictures pics holds by their rune.
func (s chatStyle) spans(ln chatLine, ink ui.Color) (spans []ui.Span, pics emotePics) {
	var out []ui.Span
	for _, b := range ln.badges {
		var bs []ui.Span
		switch b.Kind {
		case site.BadgeLevel:
			bs = s.level(b.Level)
		case site.BadgeFans:
			bs = s.fans(b.Name, b.Level)
		case site.BadgeNoble:
			bs = s.noble(b.Name, b.Level)
		}
		out = append(out, bs...)
		out = append(out, ui.Span{Text: " ", Size: chatTextSize})
	}
	name, nameInk, weight := ln.user, s.name, 400
	switch {
	case ln.mine:
		name, nameInk, weight = "我", s.mine, 700
		if nameInk.A == 0 {
			nameInk = colOnMedia
		}
	case name == "":
		name = "观众"
	}
	out = append(out, ui.Span{Text: name + "：", Size: chatTextSize, Weight: weight, Color: nameInk})
	at := 0
	for _, sp := range out {
		at += utf8.RuneCountInString(sp.Text)
	}
	object := func(sp ui.Span, url string) {
		if pics == nil {
			pics = emotePics{}
		}
		pics[at] = url
		out = append(out, sp)
		at++
	}
	if ln.sticker != "" {
		object(stickerSpan(chatTextSize*stickerScale), ln.sticker)
		return out, pics
	}
	for _, r := range emoteRuns(ln.text, ln.emotes) {
		if r.url != "" {
			object(emoteSpan(chatTextSize), r.url)
			continue
		}
		out = append(out, ui.Span{Text: r.text, Size: chatTextSize, Color: ink})
		at += utf8.RuneCountInString(r.text)
	}
	return out, pics
}
