package app

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"myvideo/internal/vod"
)

// Words that go somewhere, after MyDouyin's: in a comment, a description
// or a swiped video's caption, the people they @mention open their page,
// web links open in the app when it plays them (and in the browser when
// not), #topics and the platform's 🔍 words search, and the emoji named
// show as pictures.

type tokKind uint8

const (
	tokText    tokKind = iota
	tokMention         // an @someone the platform does not link: bold
	tokEmote           // target is its picture
	tokSearch          // target is what it searches
	tokAuthor          // an @someone: target is their ID
	tokURL             // target is the link
	tokTopic           // a #topic: target is what it searches
)

// token is a run of words.
type token struct {
	kind   tokKind
	text   string
	target string
}

// goes reports whether a click on tk goes somewhere.
func (tk token) goes() bool {
	return tk.kind == tokEmote || tk.kind == tokSearch || tk.kind == tokAuthor || tk.kind == tokURL || tk.kind == tokTopic
}

// wordsOf is some words and what the platform says of them.
type wordsOf struct {
	text     string
	searches []vod.SearchWord
	links    []vod.Link
	emotes   map[string]string
	topics   bool // its #topics search, as a description's
}

// commentTokens are cm's words as runs.
func commentTokens(cm vod.Comment) []token {
	return wordTokens(wordsOf{text: cm.Content, searches: cm.Searches, links: cm.Links, emotes: cm.Emotes})
}

// emojiName finds what may name an emoji in a comment, as [捂脸] or [doge].
var emojiName = regexp.MustCompile(`\[[^\[\]]{1,12}\]`)

// webLink finds a web link in words, up to the punctuation after it.
var webLink = regexp.MustCompile(`(?i)https?://[^\s\p{Z}<>"“”‘’。，！？、；：（）《》「」]+`)

// wordTokens are w's words as runs: its search words and links (the first
// place each is found), the emoji it has pictures for, the web links in
// it, its #topics if they search, its other @mentions, and the text
// between.
func wordTokens(w wordsOf) []token {
	s := w.text
	type span struct {
		from, to int
		tk       token
	}
	var marks []span
	taken := func(from, to int) bool {
		for _, m := range marks {
			if from < m.to && m.from < to {
				return true
			}
		}
		return false
	}
	// place marks the first place of text not marked yet.
	place := func(text string, tk token) {
		if text == "" {
			return
		}
		for off := 0; off < len(s); {
			i := strings.Index(s[off:], text)
			if i < 0 {
				return
			}
			if from := off + i; !taken(from, from+len(text)) {
				marks = append(marks, span{from, from + len(text), tk})
				return
			}
			off += i + len(text)
		}
	}
	for _, sw := range w.searches {
		q := sw.Query
		if q == "" {
			q = sw.Text
		}
		place(sw.Text, token{tokSearch, sw.Text, q})
	}
	for _, l := range w.links {
		switch {
		case l.AuthorID != "":
			place(l.Text, token{tokAuthor, l.Text, l.AuthorID})
		case l.URL != "":
			place(l.Text, token{tokURL, l.Text, l.URL})
		}
	}
	if len(w.emotes) > 0 {
		for _, m := range emojiName.FindAllStringIndex(s, -1) {
			if u := w.emotes[s[m[0]:m[1]]]; u != "" && !taken(m[0], m[1]) {
				marks = append(marks, span{m[0], m[1], token{tokEmote, s[m[0]:m[1]], u}})
			}
		}
	}
	for _, m := range webLink.FindAllStringIndex(s, -1) {
		u := strings.TrimRight(s[m[0]:m[1]], ".,!?;:)]}")
		if to := m[0] + len(u); !taken(m[0], to) {
			marks = append(marks, span{m[0], to, token{tokURL, u, u}})
		}
	}
	for i := 0; i < len(s); i++ {
		if s[i] != '@' && (s[i] != '#' || !w.topics) {
			continue
		}
		j := i + 1
		for j < len(s) {
			r, n := utf8.DecodeRuneInString(s[j:])
			if strings.ContainsRune(" \t\n:：，,。！？!?@#[", r) {
				break
			}
			j += n
		}
		if j > i+1 && !taken(i, j) {
			tk := token{tokMention, s[i:j], ""}
			if s[i] == '#' {
				tk = token{tokTopic, s[i:j], s[i+1 : j]}
			}
			marks = append(marks, span{i, j, tk})
		}
		i = j - 1
	}
	sort.Slice(marks, func(i, j int) bool { return marks[i].from < marks[j].from })
	var out []token
	last := 0
	for _, m := range marks {
		if m.from > last {
			out = append(out, token{kind: tokText, text: s[last:m.from]})
		}
		out = append(out, m.tk)
		last = m.to
	}
	if last < len(s) || len(out) == 0 {
		out = append(out, token{kind: tokText, text: s[last:]})
	}
	return out
}

// commentText is words with no links nor emoji, the people they mention
// (@name) in bold.
func commentText(c *ui.Context, s string, size float32) ui.Element {
	t := c.Theme()
	var spans []ui.Span
	for _, tk := range commentTokens(vod.Comment{Content: s}) {
		w := 400
		if tk.kind == tokMention {
			w = 700
		}
		spans = append(spans, ui.Span{Text: tk.text, Size: size, Weight: w, Color: t.Text})
	}
	return ui.RichText(c, spans...).FontSize(size).Selectable()
}

// commentWords are a comment's words, after MyDouyin's: @mentions in
// bold, those Douyin links opening the person's page; the emoji it names
// drawn in them as pictures, Douyin's [赞] and Bilibili's [doge] alike, a
// click opening one in the viewer; its web links and the words the
// platform links to its search in the link ink (the latter with a small
// 🔍), a click opening or searching them.
func (vw *videoWindow) commentWords(c *ui.Context, cm vod.Comment, size float32) {
	t := c.Theme()
	toks := commentTokens(cm)
	if !slices.ContainsFunc(toks, token.goes) {
		commentText(c, cm.Content, size).LineHeight(cmLineHeight).TextColor(t.Text)
		return
	}
	vw.richWords(c, cm.Content, toks, wordStyle{
		size: size, lineHeight: cmLineHeight, ink: t.Text, link: vw.linkInk(c), mention: t.Text, topic: vw.linkInk(c),
		author: func(a vod.Author) { vw.app.showAuthor(vw.st, a) },
	}).Selectable()
}

// wordStyle is how richWords draws: the words' size and inks, and what
// an @mention linked does.
type wordStyle struct {
	size, lineHeight float32
	ink              ui.Color // the words
	link             ui.Color // web links and search words
	mention          ui.Color // @someone, in bold
	topic            ui.Color // #topics
	author           func(vod.Author)
}

// richWords draws toks, the runs of label, as one piece of text whose
// links take clicks.
func (vw *videoWindow) richWords(c *ui.Context, label string, toks []token, st wordStyle) ui.Element {
	t := c.Theme()
	size := st.size
	pics := map[int]ui.ImageSource{} // the emoji, by their place in runes
	icons := map[int]ui.Color{}      // the 🔍 after a search word, and its ink
	offset := 0
	root := ui.RichText(c, ui.Span{Text: ""}).FontSize(size).TextColor(st.ink).Label(label)
	if st.lineHeight > 0 {
		root.LineHeight(st.lineHeight)
	}
	root.DrawObjects(func(p *ui.Painter, at int, r ui.Rect) {
		if ink, ok := icons[at]; ok {
			p.Icon(iconSearch, r, ink)
			return
		}
		if src := pics[at]; src != nil {
			p.Image(src, r, ui.Contain)
		}
	})
	// link is a run that goes somewhere on a click, brighter under the pointer.
	link := func(key string, tk token, ink ui.Color, weight int, label, tip string, also ...ui.Span) bool {
		el := ui.Link(c.Key(key), "", "").DecorationColor(ui.Color{}).Label(label).Tooltip(tip)
		if el.Hovered() {
			ink = t.Text
			if st.ink != t.Text {
				ink = colOnMedia
			}
		}
		el.TextColor(ink)
		el.Children(func() {
			ui.RichText(c, append([]ui.Span{{Text: tk.text, Weight: weight}}, also...)...)
		})
		return el.Clicked()
	}
	root.Children(func() {
		for i, tk := range toks {
			key := fmt.Sprint("w", i)
			runes := utf8.RuneCountInString(tk.text)
			switch tk.kind {
			case tokText, tokMention:
				w, ink := 400, st.ink
				if tk.kind == tokMention {
					w, ink = 700, st.mention
				}
				ui.RichText(c, ui.Span{Text: tk.text, Weight: w, Color: ink})
				offset += runes
			case tokEmote:
				pics[offset], _ = netPicLoad(c, tk.target, netimage.Options{MaxSide: 96})
				offset++
				el := ui.Link(c.Key(key), "", "").Label(tk.text).Cursor(ui.CursorZoomIn)
				el.Children(func() {
					ui.RichText(c, ui.Span{Text: "￼", ObjectWidth: size * 1.3, ObjectHeight: size * 1.1, ObjectDescent: size * 0.2})
				})
				if el.Clicked() {
					vw.openPictures([]vod.Picture{{Thumb: tk.target}}, 0)
				}
			case tokSearch:
				offset += runes
				ink := st.link
				icons[offset] = ink
				offset++
				if link(key, tk, ink, 400, "搜索 "+tk.target, "搜索“"+tk.target+"”",
					ui.Span{Text: "￼", ObjectWidth: size * 0.95, ObjectHeight: size * 0.85, ObjectDescent: size * 0.1}) {
					vw.searchWord(tk.target)
				}
			case tokTopic:
				offset += runes
				if link(key, tk, st.topic, 400, "搜索 "+tk.target, "搜索“"+tk.target+"”") {
					vw.searchWord(tk.target)
				}
			case tokAuthor:
				offset += runes
				if link(key, tk, st.mention, 700, "打开 "+tk.text+" 的主页", "打开主页") && st.author != nil {
					st.author(vod.Author{ID: tk.target, Name: strings.TrimPrefix(tk.text, "@")})
				}
			case tokURL:
				offset += runes
				if link(key, tk, st.link, 400, "打开链接 "+tk.target, tk.target) {
					vw.app.openWebLink(tk.target)
				}
			}
		}
	})
	return root
}
