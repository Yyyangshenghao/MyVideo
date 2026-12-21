package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
	"github.com/egoist/mygo/ui/richtext"
)

// A field written in with the platform's emoji drawn as pictures, as B
// 站's and 抖音's own are: an emoji chosen in the picker goes in at the
// caret as its picture, not as the code the platform reads it by. The
// field edits a rich text document (richtext) whose emoji are
// attachments, each named by its code; what is written, the draft the app
// keeps and sends, is its text with each emoji written as that code. The
// draft stays the app's: one set or cleared by the app is shown again, its
// codes that the panel has pictures for drawn as them, codes typed by hand
// staying words till then.

// emoteInput is the state of such a field, kept from frame to frame.
type emoteInput struct {
	doc    *richtext.Document
	synced string                    // the draft as the document last wrote it, or was made from it
	enter  bool                      // Enter was pressed: what is written is sent
	pics   map[string]ui.ImageSource // the emoji's pictures, by url, as loaded this frame
	urls   map[string]bool           // the pictures of the emoji the field has had
	size   float32                   // the text's, which an emoji's box goes by
}

// emoteFieldStyle is how a field looks.
type emoteFieldStyle struct {
	label, placeholder string
	size               float32  // the text's
	ink, faint         ui.Color // the text's, the placeholder's
	autoFocus          bool
}

// view is the field, editing *draft with the emoji of emotes (code to
// picture): its element, for its focus, and whether Enter sent it.
func (in *emoteInput) view(c *ui.Context, key string, draft *string, emotes map[string]string, st emoteFieldStyle) (el ui.Element, submitted bool) {
	in.size = st.size
	if in.doc == nil {
		in.doc = richtext.NewDocument(richtext.Text{})
		in.synced = "\x00" // made from the draft below
	}
	if *draft != in.synced {
		in.set(*draft, emotes)
	}
	in.pics = make(map[string]ui.ImageSource, len(in.urls))
	for u := range in.urls {
		in.pics[u], _ = netPicLoad(c, u, netimage.Options{MaxSide: emoteSide})
	}
	svc := c.Services()
	el = richtext.EditorBase(c.Key(key), in.doc, richtext.EditorOptions{
		Label:       st.label,
		Placeholder: st.placeholder,
		Font:        ui.Font{Size: st.size},
		NoMarkdown:  true,
		NoScrollbar: true,
		Theme:       &richtext.Theme{Text: st.ink, Muted: st.faint, Caret: st.ink},
		OnKey: func(k ui.Key, mods ui.Modifiers) bool {
			short := mods&(ui.Cmd|ui.Ctrl) != 0
			switch {
			case k == ui.KeyEnter && mods&(ui.Shift|ui.Alt) == 0:
				in.enter = true // a line of its own: Enter sends, never breaks it
				return true
			case k == ui.KeyV && short:
				in.paste(svc.ReadClipboard(), draft, emotes)
				return true
			case (k == ui.KeyC || k == ui.KeyX) && short && mods&ui.Shift == 0:
				return in.copy(svc, k == ui.KeyX, draft)
			case (k == ui.KeyB || k == ui.KeyI || k == ui.KeyU) && short:
				return true // plain words: no bold, italic nor underline, which are not sent
			}
			return false
		},
		OnCommand: func(name string) bool { // the menu bar's and the field's context menu's
			switch name {
			case "paste", "pasteAndMatchStyle":
				in.paste(svc.ReadClipboard(), draft, emotes)
				return true
			case "copy", "cut":
				return in.copy(svc, name == "cut", draft)
			}
			return false
		},
	})
	if st.autoFocus {
		el.AutoFocus(ui.FocusOptions{PreventScroll: true})
	}
	if el.Changed() {
		*draft = draftOf(in.doc.Text())
		in.synced = *draft
	}
	submitted, in.enter = in.enter, false
	return el, submitted
}

// set shows s, its codes emotes has pictures for drawn as them, the caret
// at its end.
func (in *emoteInput) set(s string, emotes map[string]string) {
	var t richtext.Text
	for _, r := range emoteRuns(s, emotes) {
		if r.url == "" {
			t = t.Append(r.text, richtext.Attributes{})
			continue
		}
		t = t.Append(string(richtext.ObjectReplacement), richtext.Attributes{Attachment: in.attachment(r.text, r.url)})
	}
	in.doc.SetText(t)
	n := t.Len()
	in.doc.SetSelection(n, n)
	in.synced = s
}

// insert puts the emoji e in at the caret, in place of what is selected,
// and writes the draft anew.
func (in *emoteInput) insert(e emoteItem, draft *string) {
	if in.doc == nil {
		*draft += e.code
		return
	}
	in.doc.InsertAttachment(in.attachment(e.code, e.url))
	*draft = draftOf(in.doc.Text())
	in.synced = *draft
}

// paste puts s in at the caret as plain words on one line, its codes
// emotes has pictures for drawn as them: what the clipboard holds of a
// page, its pictures, headings and lists, is not what is sent.
func (in *emoteInput) paste(s string, draft *string, emotes map[string]string) {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r == '\n' || r == '\r' }), " ")
	if s == "" {
		return
	}
	for _, r := range emoteRuns(s, emotes) {
		if r.url == "" {
			in.doc.InsertText(r.text)
		} else {
			in.doc.InsertAttachment(in.attachment(r.text, r.url))
		}
	}
	*draft = draftOf(in.doc.Text())
	in.synced = *draft
}

// copy puts what is selected on the clipboard as words, each emoji as
// its code, as the platform writes it (the editor's own copy leaves its
// pictures out of the words); cut takes it out of the field too. With
// nothing selected it does nothing, and says so, for the editor to.
func (in *emoteInput) copy(svc ui.Services, cut bool, draft *string) bool {
	a, z := in.doc.Selection()
	if a > z {
		a, z = z, a
	}
	if a == z {
		return false
	}
	svc.WriteClipboard(draftOf(in.doc.Text().Slice(a, z)))
	if cut {
		in.doc.InsertText("")
		*draft = draftOf(in.doc.Text())
		in.synced = *draft
	}
	return true
}

// emoteBox is the side of an emoji in a field, to its text's size.
const emoteBox = 1.25

// attachment is the emoji code, drawn as its picture at url.
func (in *emoteInput) attachment(code, url string) *richtext.Attachment {
	if in.urls == nil {
		in.urls = map[string]bool{}
	}
	in.urls[url] = true
	side := max(in.size, 12) * emoteBox
	return &richtext.Attachment{Name: code, URL: url, Width: side, Height: side, Data: code, Draw: func(p *ui.Painter, r ui.Rect) {
		if src := in.pics[url]; src != nil {
			p.Image(src, r, ui.Contain)
		}
	}}
}

// draftOf is t as the draft: each emoji as its code, and on one line.
func draftOf(t richtext.Text) string {
	var b strings.Builder
	i := 0
	for _, r := range t.String() {
		switch r {
		case richtext.ObjectReplacement:
			if a := t.AttributesAt(i).Attachment; a != nil {
				b.WriteString(a.Name)
			}
		case '\n':
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
		i++
	}
	return b.String()
}
