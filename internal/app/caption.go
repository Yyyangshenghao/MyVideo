package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// The caption of a swiped video, after Douyin's own: over the bottom left
// of the picture, clear of the action rail, @author · when, then the words
// with their #topics in bold, two lines until a click unfolds them. It
// stays while the controls come and go, rising above them as they show.

const (
	captionLeft  = 20
	captionRight = 96  // clear of the rail
	captionLow   = 26  // above the thin progress, the controls hidden
	captionHigh  = 84  // above the controls
	captionShadH = 240 // the shade under it
)

var (
	captionInk    = ui.RGBA(255, 255, 255, 0.9)
	captionShadow = ui.RGBA(0, 0, 0, 0.45)
)

// swipeCaption is the caption of what plays; shown is whether the controls are.
func (vw *videoWindow) swipeCaption(c *ui.Context, shown bool) {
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
	captionShade(c)
	at := float32(captionLow)
	if shown {
		at = captionHigh
	}
	author := v.Author
	col := captionBody(c, author.Name, published(v), words, open, func() {
		if open {
			vw.capOpen = ""
		} else {
			vw.capOpen = v.ID
		}
	}, func() { vw.openAuthor(author) })
	col.Absolute().Left(captionLeft).Right(captionRight).ZIndex(5)
	col.Bottom(col.AnimateTo("cap-y", at, ui.Animation{Duration: 220 * time.Millisecond}))
}

// captionShade darkens the bottom of the picture under the caption, so
// that it reads on a white one.
func captionShade(c *ui.Context) {
	ui.Box(c.Key("cap-shade")).Absolute().Left(0).Right(0).Bottom(0).Height(captionShadH).PassThrough().
		LinearGradient(ui.LinearGradient{From: ui.RGBA(0, 0, 0, 0), To: ui.RGBA(0, 0, 0, 0.5), Angle: 180})
}

// captionBody is the caption's column: @author · when over the words;
// toggle unfolds or folds the words on a click, onAuthor opens the
// author's page; both nil, as on a cover, it takes no clicks.
func captionBody(c *ui.Context, author, when, words string, open bool, toggle, onAuthor func()) ui.Element {
	return ui.Column(c.Key("cap")).Gap(6).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Baseline).Children(func() {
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
				if onAuthor != nil && b.Clicked() {
					onAuthor()
				}
			}
			if when != "" {
				ui.Text(c, "· "+when).FontSize(12).TextColor(colOnMediaMuted).TextShadow(0, 1, 2, captionShadow).Shrink(0).SingleLine()
			}
		})
		if words == "" {
			return
		}
		w := ui.ButtonBase(c.Key("cap-words")).FocusRing(false).Label(words)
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
			t := captionText(c, words, 14).LineHeight(1.5).TextShadow(0, 1, 2, captionShadow)
			if open {
				t.MaxLines(8).Ellipsis("…") // within the shade
			} else {
				t.MaxLines(2).Ellipsis("…")
			}
		})
		if toggle != nil && w.Clicked() {
			toggle()
		}
	})
}

// captionText is a caption's words, its #topics and @mentions in bold.
func captionText(c *ui.Context, s string, size float32) ui.Element {
	var spans []ui.Span
	add := func(text string, weight int) {
		if text != "" {
			spans = append(spans, ui.Span{Text: text, Size: size, Weight: weight, Color: captionInk})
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
		add(string(rs[from:i]), 400)
		add(string(rs[i:j]), 700)
		from, i = j, j-1
	}
	add(string(rs[from:]), 400)
	if len(spans) == 0 {
		spans = append(spans, ui.Span{Text: s, Size: size, Color: captionInk})
	}
	return ui.RichText(c, spans...).FontSize(size)
}

// thinProgress is a hairline of the progress along the bottom of the
// picture while the controls are away, as Douyin's.
func (vw *videoWindow) thinProgress(c *ui.Context, shown bool) {
	pl := vw.player
	if pl == nil {
		return
	}
	pos, dur := pl.Position(), pl.Duration()
	if dur <= 0 {
		return
	}
	f := min(1, max(0, float32(pos)/float32(dur)))
	fade(ui.Box(c.Key("thin-progress")), !shown).Absolute().Left(0).Right(0).Bottom(0).Height(2).PassThrough().
		Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, ui.RGBA(255, 255, 255, 0.22), 0)
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * f, H: r.H}, ui.RGBA(255, 255, 255, 0.85), 0)
		})
	if !pl.Paused() {
		c.After(250 * time.Millisecond)
	}
}
