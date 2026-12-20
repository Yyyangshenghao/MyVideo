package app

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

// A live room's emoji, drawn as pictures where the platform's chat draws
// them: inline, in the words, the size of a character a little over; a
// big one alone (B 站's 大表情) larger, in place of its words. In the side
// panel's bubble and in the danmaku flying over the picture alike, each
// is an inline object of the text (Span.ObjectWidth) the picture is
// painted in; one whose picture has not come yet stays an empty box.

const (
	emoteScale   = 1.35 // an inline emoji's side, to the text's size
	stickerScale = 3.6  // a big one's, in the side panel; flying, it keeps to its lane (danmakuLane)
	emoteSide    = 96   // pixels an emoji's picture is kept at
)

// emoteRun is a run of a danmaku's text: words, or, url set, an emoji
// the words name.
type emoteRun struct {
	text, url string
}

// emoteRuns cuts text at the emoji it names, those of emotes by the code
// they go by, the longest code where two start at one place.
func emoteRuns(text string, emotes map[string]string) []emoteRun {
	if len(emotes) == 0 {
		return []emoteRun{{text: text}}
	}
	var out []emoteRun
	from := 0
	for i := 0; i < len(text); {
		code := ""
		for k := range emotes {
			if len(k) > len(code) && strings.HasPrefix(text[i:], k) {
				code = k
			}
		}
		if code == "" {
			_, n := utf8.DecodeRuneInString(text[i:])
			i += n
			continue
		}
		if from < i {
			out = append(out, emoteRun{text: text[from:i]})
		}
		out = append(out, emoteRun{text: code, url: emotes[code]})
		i += len(code)
		from = i
	}
	if from < len(text) || len(out) == 0 {
		out = append(out, emoteRun{text: text[from:]})
	}
	return out
}

// emoteSpan is the box an emoji of a text of size is drawn in: a little
// over a character, standing on the baseline as the words do.
func emoteSpan(size float32) ui.Span {
	return ui.Span{Text: "\uFFFC", ObjectWidth: size * emoteScale, ObjectHeight: size * 1.1, ObjectDescent: size * 0.25}
}

// stickerSpan is the box a big emoji alone is drawn in, side DIPs a side.
func stickerSpan(side float32) ui.Span {
	return ui.Span{Text: "\uFFFC", ObjectWidth: side, ObjectHeight: side * 0.85, ObjectDescent: side * 0.15}
}

// emotePics loads the pictures of a text's emoji for DrawObjects: urls
// by the rune each is drawn at.
type emotePics map[int]string

// draw paints the picture of the emoji at rune at in r, once it has come.
func (m emotePics) draw(c *ui.Context) func(p *ui.Painter, at int, r ui.Rect) {
	srcs := make(map[int]ui.ImageSource, len(m))
	for at, u := range m {
		srcs[at], _ = netPicLoad(c, u, netimage.Options{MaxSide: emoteSide})
	}
	return func(p *ui.Painter, at int, r ui.Rect) {
		if src := srcs[at]; src != nil {
			p.Image(src, r, ui.Contain)
		}
	}
}

// cloneEmotes is m with strings of its own: a chat's frames are decoded
// in bulk, and a line kept must not hold one alive.
func cloneEmotes(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[strings.Clone(k)] = strings.Clone(v)
	}
	return out
}
