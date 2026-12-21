package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// attachments counts the emoji the field shows as pictures.
func attachments(in *emoteInput) int {
	t := in.doc.Text()
	n := 0
	for i, r := range []rune(t.String()) {
		if r == richtext.ObjectReplacement && t.AttributesAt(i).Attachment != nil {
			n++
		}
	}
	return n
}

// The field shows the draft's emoji as pictures, not their codes; an
// emoji picked goes in at the caret; Enter sends what is written, on one
// line, each emoji as its code; the draft cleared, the field is too.
func TestEmoteInput(t *testing.T) {
	emotes := map[string]string{"/{dx": "u/dx", "/{sh": "u/sh"}
	var in emoteInput
	draft := "好/{dx/{zz"
	var sent bool
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Fill().AlignItems(ui.Center).Children(func() {
			var s bool
			_, s = barEmoteField(c, &in, &draft, emotes)
			sent = sent || s
		})
	}, 400, 80)
	tt.Frame()
	if n := attachments(&in); n != 1 || strings.Contains(in.doc.Text().String(), "/{dx") {
		t.Fatalf("shows %q with %d pictures", in.doc.Text().String(), n)
	}
	if !strings.Contains(in.doc.Text().String(), "/{zz") {
		t.Errorf("a code with no picture is not kept as words: %q", in.doc.Text().String())
	}
	in.doc.SetSelection(1, 1) // after 好
	in.insert(emoteItem{"/{sh", "u/sh"}, &draft)
	if draft != "好/{sh/{dx/{zz" || attachments(&in) != 2 {
		t.Fatalf("picked at the caret: %q, %d pictures", draft, attachments(&in))
	}
	if err := tt.Click("弹幕内容"); err != nil {
		t.Fatal(err)
	}
	tt.Type("呀")
	tt.Frame()
	if !strings.HasSuffix(draft, "/{zz呀") {
		t.Errorf("typed: %q", draft)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !sent || strings.Contains(draft, "\n") {
		t.Fatalf("Enter: sent %v, draft %q", sent, draft)
	}
	draft = "" // sent, the app clears it
	tt.Frame()
	if s := in.doc.Text().String(); s != "" {
		t.Errorf("cleared, the field shows %q", s)
	}
}

// What is written comes out on one line, each emoji as its code.
func TestDraftOf(t *testing.T) {
	var in emoteInput
	in.doc = richtext.NewDocument(richtext.Text{})
	in.set("a[赞]b", map[string]string{"[赞]": "u/zan"})
	in.doc.InsertText("\nc")
	if got := draftOf(in.doc.Text()); got != "a[赞]b c" {
		t.Errorf("draft %q", got)
	}
}

// emoteFieldTester is a live field of draft, its emoji those of emotes,
// focused; sent counts what Enter sent.
func emoteFieldTester(t *testing.T, in *emoteInput, draft *string, emotes map[string]string, sent *int) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Fill().AlignItems(ui.Center).Children(func() {
			if _, s := barEmoteField(c, in, draft, emotes); s {
				*sent++
			}
		})
	}, 400, 80)
	tt.Frame()
	if err := tt.Click("弹幕内容"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	return tt
}

// A paste is plain words on one line, its codes drawn as their pictures:
// what a page puts on the clipboard (its pictures, by their alt, and its
// formats) is not what is sent; nor do ⌘B and the like format the words.
func TestEmoteInputPaste(t *testing.T) {
	emotes := map[string]string{"[赞]": "u/zan"}
	var in emoteInput
	draft := ""
	var sent int
	tt := emoteFieldTester(t, &in, &draft, emotes, &sent)
	tt.SetClipboardData(transfer.New(
		transfer.NewItem(transfer.Bytes(transfer.HTML, []byte(`<h1>标题</h1><img alt="图片" src="x.png"><p>第二段</p>`))),
	))
	tt.SetClipboard("一行\n两行[赞]")
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	if draft != "一行 两行[赞]" || attachments(&in) != 1 || strings.Contains(in.doc.Text().String(), "\n") {
		t.Fatalf("pasted: draft %q, field %q, %d pictures", draft, in.doc.Text().String(), attachments(&in))
	}
	tt.SetClipboard("再\n来[赞]")
	tt.Command("paste") // the menu bar's
	tt.Frame()
	if draft != "一行 两行[赞]再 来[赞]" || attachments(&in) != 2 || strings.Contains(in.doc.Text().String(), "\n") {
		t.Fatalf("pasted from the menu: draft %q, field %q", draft, in.doc.Text().String())
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Frame()
	if a := in.doc.Text().AttributesAt(0); a.Weight >= 700 {
		t.Error("⌘B made the words bold")
	}
	if sent != 0 {
		t.Errorf("sent %d", sent)
	}
}

// Enter that ends what an input method composes does not send; an undo
// takes the draft back with the field.
func TestEmoteInputComposeAndUndo(t *testing.T) {
	var in emoteInput
	draft := ""
	var sent int
	tt := emoteFieldTester(t, &in, &draft, nil, &sent)
	tt.Compose("ni", 2)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if sent != 0 {
		t.Fatalf("Enter composing sent %q", draft)
	}
	tt.Compose("", 0)
	tt.Type("你好")
	tt.Frame()
	if draft != "你好" {
		t.Fatalf("typed: %q", draft)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if draft != draftOf(in.doc.Text()) || draft == "你好" {
		t.Errorf("undone: draft %q, field %q", draft, in.doc.Text().String())
	}
}

// What is copied or cut from the field, by the keys, the menu bar or the
// field's context menu, is its words with each emoji as its code; a
// paste from the context menu is plain words, as any other.
func TestEmoteInputCopy(t *testing.T) {
	emotes := map[string]string{"[赞]": "u/zan"}
	var in emoteInput
	draft := "好[赞]呀"
	var sent int
	tt := emoteFieldTester(t, &in, &draft, emotes, &sent)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	tt.Frame()
	if got := tt.Clipboard(); got != "好[赞]呀" {
		t.Fatalf("copied %q", got)
	}
	in.doc.SetSelection(0, 2) // 好 and the emoji
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyX)
	tt.Frame()
	if got := tt.Clipboard(); got != "好[赞]" || draft != "呀" {
		t.Fatalf("cut %q, left %q", got, draft)
	}
	tt.SetClipboard("")
	in.doc.SetSelection(0, 1)
	tt.Frame()
	tt.Command("copy")
	tt.Frame()
	if got := tt.Clipboard(); got != "呀" {
		t.Errorf("copied from the menu bar: %q", got)
	}
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.HTML, []byte(`<h1>标题</h1>`)))))
	tt.SetClipboard("再\n[赞]")
	in.doc.SetSelection(1, 1)
	tt.Frame()
	if err := tt.RightClick("弹幕内容"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Paste"); err != nil { // the tester's menus are in English
		t.Fatalf("%v among %q", err, tt.Menu())
	}
	tt.Frame()
	if draft != "呀再 [赞]" || attachments(&in) != 1 {
		t.Errorf("pasted from the context menu: draft %q, field %q", draft, in.doc.Text().String())
	}
}
