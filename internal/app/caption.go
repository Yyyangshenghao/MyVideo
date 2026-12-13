package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// The caption of a swiped video, after MyDouyin's: over the bottom left of
// the picture, clear of the action rail and above the controls, @author ·
// when, then the words with their #topics in Douyin's yellow, two lines
// until a click unfolds them. It comes and goes with the controls, on a
// shade of its own so that it reads on a white picture.

const (
	captionLeft  = 18
	captionRight = 96 // clear of the rail
	captionLow   = 84 // above the controls: their row, the progress and a gap
)

var (
	captionInk    = ui.RGBA(255, 255, 255, 0.88)
	captionShadow = ui.RGBA(0, 0, 0, 0.4)
	captionTopic  = ui.Hex("#F1C941") // a #topic, as Douyin's
	// captionGradient is the caption's shade, so that it reads on a white picture.
	captionGradient = ui.LinearGradient{From: ui.RGBA(0, 0, 0, 0), To: ui.RGBA(0, 0, 0, 0.55), Angle: 180}
)

// swipeCaption is the caption of what plays; shown is whether the controls
// are. It reports whether the pointer is on its author or its words.
func (vw *videoWindow) swipeCaption(c *ui.Context, shown bool) bool {
	v := vw.video
	words := v.Title
	if d := vw.detail; d != nil {
		if d.Author.Name != "" {
			v.Author = d.Author
		}
		if s := strings.TrimSpace(d.Desc); s != "" {
			words = s
		}
	}
	open := vw.capOpen == v.ID
	author := v.Author
	hovered := false
	var links []vod.Link
	if d := vw.detail; d != nil && words == strings.TrimSpace(d.Desc) {
		links = d.Links
	}
	text := func(c *ui.Context, s string, size float32) ui.Element {
		toks := wordTokens(wordsOf{text: s, links: links, topics: true})
		return vw.richWords(c, s, toks, wordStyle{size: size, ink: captionInk, link: captionTopic, mention: colOnMedia,
			topic: captionTopic, author: vw.openAuthor})
	}
	col := captionBody(c, author.Name, published(v), words, open, &hovered, text, func() {
		if open {
			vw.capOpen = ""
		} else {
			vw.capOpen = v.ID
		}
	}, func() { vw.openAuthor(author) })
	// The words go over the danmaku's catcher, which is over the controls;
	// their shade, which runs down behind the controls, stays under them,
	// or it would dim them: the same box, as tall as the words laid out
	// the frame before.
	col.Background(ui.Transparent)
	fadeRise(col, shown).ZIndex(dmCatchZ + 1)
	if h := col.LayoutBounds().H; h > 0 {
		fade(captionShade(c).Height(h), shown).ZIndex(captionShadeZ)
	}
	return shown && hovered
}

// captionShadeZ is under the controls (hudBottom).
const captionShadeZ = 5

// captionShade is the caption's shade along the bottom of the picture.
func captionShade(c *ui.Context) ui.Element {
	return ui.Box(c.Key("cap-shade")).Absolute().Left(0).Right(0).Bottom(0).PassThrough().
		LinearGradient(captionGradient)
}

// captionBody is the caption's column along the bottom of the picture, on
// its shade: @author · when over the words, drawn by text (nil:
// captionText, which takes no clicks); toggle unfolds or folds the
// words on a click, onAuthor opens the author's page; both nil, as on a
// cover, it takes no clicks. hovered, if not nil, notes the pointer on
// the author or the words.
func captionBody(c *ui.Context, author, when, words string, open bool, hovered *bool, text func(*ui.Context, string, float32) ui.Element, toggle, onAuthor func()) ui.Element {
	if text == nil {
		text = captionText
	}
	hover := func(b ui.Element) {
		if hovered != nil && b.Hovered() {
			*hovered = true
		}
	}
	col := ui.Column(c.Key("cap")).Absolute().Left(0).Right(0).Bottom(0).Padding(64, captionRight, captionLow, captionLeft).Gap(6).
		LinearGradient(captionGradient)
	if toggle == nil && onAuthor == nil {
		col.PassThrough()
	} else {
		// Its shade runs down over the controls, which it is stacked over
		// (swipeCaption): it leaves them the strip they sit in.
		col.HitTest(func(x, y float32, r ui.Rect) bool { return y < r.Y+r.H-captionLow })
	}
	return col.Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if author != "" {
				b := ui.ButtonBase(c.Key("cap-author")).FocusRing(false).Shrink(1).MinWidth(0).Label(author).Tooltip("作者主页")
				if onAuthor == nil {
					b.IgnoreInput(true)
				}
				b.Children(func() {
					t := ui.Text(c, "@"+author).FontSize(16).FontWeight(700).TextColor(colOnMedia).
						TextShadow(0, 1, 2, captionShadow).SingleLine().Ellipsis("…")
					if b.Hovered() {
						t.Underline()
					}
				})
				hover(b)
				if onAuthor != nil && b.Clicked() {
					onAuthor()
				}
			}
			if when != "" {
				ui.Text(c, "· "+when).FontSize(12.5).TextColor(ui.RGBA(255, 255, 255, 0.6)).Shrink(0).SingleLine()
			}
		})
		if words == "" {
			return
		}
		w := ui.ButtonBase(c.Key("cap-words")).AlignSelf(ui.Start).FocusRing(false).Label(words)
		if toggle == nil {
			w.IgnoreInput(true)
		} else {
			w.Cursor(ui.CursorPointer)
			if open {
				w.Tooltip("收起")
			} else {
				w.Tooltip("展开")
			}
		}
		w.Children(func() {
			t := text(c, words, 14).TextShadow(0, 1, 2, captionShadow)
			if open {
				t.MaxLines(8).Ellipsis("…") // within the shade
			} else {
				t.MaxLines(2).Ellipsis("…")
			}
		})
		hover(w)
		if toggle != nil && w.Clicked() {
			toggle()
		}
	})
}

// captionText is a caption's words, its #topics in yellow and its
// @mentions brighter, as Douyin's.
func captionText(c *ui.Context, s string, size float32) ui.Element {
	var spans []ui.Span
	add := func(text string, ink ui.Color) {
		if text != "" {
			spans = append(spans, ui.Span{Text: text, Size: size, Color: ink})
		}
	}
	rs := []rune(s)
	from := 0
	for i := 0; i < len(rs); i++ {
		if rs[i] != '#' && rs[i] != '@' {
			continue
		}
		j := i + 1
		for j < len(rs) && !strings.ContainsRune(" \t\n#@，,。", rs[j]) {
			j++
		}
		if j == i+1 {
			continue
		}
		add(string(rs[from:i]), captionInk)
		ink := colOnMedia // @someone
		if rs[i] == '#' {
			ink = captionTopic
		}
		add(string(rs[i:j]), ink)
		from, i = j, j-1
	}
	add(string(rs[from:]), captionInk)
	if len(spans) == 0 {
		spans = append(spans, ui.Span{Text: s, Size: size, Color: captionInk})
	}
	return ui.RichText(c, spans...).FontSize(size)
}
