package app

import (
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/site"
)

// A danmaku's text is cut at the emoji it names, the longest code where
// two start at one place; codes it has no picture for stay words.
func TestEmoteRuns(t *testing.T) {
	emotes := map[string]string{"[dog]": "u/dog", "/{dx": "u/dx", "/{d": "u/d", "[赞]": "u/zan"}
	got := emoteRuns("哈[dog][dog]好/{dx[猫][赞]", emotes)
	want := []emoteRun{{text: "哈"}, {"[dog]", "u/dog"}, {"[dog]", "u/dog"}, {text: "好"}, {"/{dx", "u/dx"}, {text: "[猫]"}, {"[赞]", "u/zan"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	if got := emoteRuns("没有", nil); !reflect.DeepEqual(got, []emoteRun{{text: "没有"}}) {
		t.Errorf("none: %+v", got)
	}
}

// In the side panel's bubble each emoji is an object of the text, its
// picture drawn at the rune it stands at; a big emoji alone stands in for
// its words.
func TestChatBubbleEmotes(t *testing.T) {
	var l chatList
	l.note(site.Danmaku{User: "观众", Text: "好[dog]呀[dog]", Emotes: map[string]string{"[dog]": "u/dog"},
		Badges: []site.Badge{{Kind: site.BadgeLevel, Level: 3}}}, false, time.Now())
	l.note(site.Danmaku{User: "观众", Text: "赞", Sticker: "u/big"}, false, time.Now())
	spans, pics := chatStyleOf("bilibili").spans(l.lines[0], colOnMedia)
	var text strings.Builder
	for _, sp := range spans {
		text.WriteString(sp.Text)
	}
	objects := map[int]bool{}
	for i, r := range []rune(text.String()) {
		if r == '￼' {
			objects[i] = true
		}
	}
	if len(objects) != 2 || len(pics) != 2 {
		t.Fatalf("objects at %v, pics %v, in %q", objects, pics, text.String())
	}
	for at, u := range pics {
		if !objects[at] || u != "u/dog" {
			t.Errorf("pic %q at rune %d, objects at %v", u, at, objects)
		}
	}
	if strings.Contains(text.String(), "[dog]") {
		t.Errorf("the code still shows: %q", text.String())
	}
	spans, pics = chatStyleOf("bilibili").spans(l.lines[1], colOnMedia)
	last := spans[len(spans)-1]
	if len(pics) != 1 || last.ObjectWidth != chatTextSize*stickerScale || utf8.RuneCountInString(last.Text) != 1 {
		t.Errorf("sticker: last span %+v, pics %v", last, pics)
	}
}

// Flying, a danmaku's emoji are boxes of its shaped text, each with the
// picture drawn over it; the same words without emoji shape as words.
func TestFlyingEmotes(t *testing.T) {
	var texts dmTexts
	texts.begin(&danmakuPrefs{}, danmakuSize, 0.9)
	emotes := map[string]string{"[dog]": "u/dog"}
	plain := texts.get("好[dog]", 0xFFFFFF)
	rich := texts.getEmotes("好[dog]", 0xFFFFFF, emotes, "")
	if plain == rich || len(plain.emotes) != 0 {
		t.Fatalf("plain shaped with emoji: %+v", plain.emotes)
	}
	if len(rich.emotes) != 1 || rich.emotes[0].url != "u/dog" || rich.emotes[0].r.W != danmakuSize*emoteScale || rich.emotes[0].r.X <= 0 {
		t.Fatalf("rich emotes %+v", rich.emotes)
	}
	// The pictures keep to the lane; the blank under a font's letters may
	// reach a little past it, more or less by the system's font.
	inLane := func(r ui.Rect) bool { return r.Y >= 0 && r.Y+r.H <= danmakuLane+0.01 }
	if r := rich.emotes[0].r; !inLane(r) || rich.h > danmakuLane+2 {
		t.Errorf("an emoji at %+v makes it %v tall, over its lane's %v", r, rich.h, danmakuLane)
	}
	// One's own, from the picker, may have pictures for fewer of the
	// emoji than the room's echo of the same words: shaped apart.
	two := texts.getEmotes("好[dog][妙]", 0xFFFFFF, map[string]string{"[dog]": "u/dog", "[妙]": "u/miao"}, "")
	one := texts.getEmotes("好[dog][妙]", 0xFFFFFF, emotes, "")
	if len(two.emotes) != 2 || len(one.emotes) != 1 {
		t.Errorf("shaped together: %d and %d emoji", len(two.emotes), len(one.emotes))
	}
	big := texts.getEmotes("赞", 0xFFFFFF, nil, "u/big")
	if len(big.emotes) != 1 || big.emotes[0].url != "u/big" || !inLane(big.emotes[0].r) || big.h > danmakuLane+2 {
		t.Errorf("sticker %+v, %v tall", big.emotes, big.h)
	}
}

// One's own danmaku, sent with emoji from the picker, shows them as
// pictures at once, in the list and flying.
func TestMineWithEmotes(t *testing.T) {
	d := newLiveDanmaku(&danmakuPrefs{})
	d.addMine("好[dog]", map[string]string{"[dog]": "u/dog"}, time.Now())
	lines := append(d.list.lines, d.list.queue...)
	if len(lines) != 1 || lines[0].emotes["[dog]"] != "u/dog" || len(d.flying) != 1 || d.flying[0].Emotes["[dog]"] != "u/dog" {
		t.Fatalf("lines %+v, flying %+v", lines, d.flying)
	}
}
