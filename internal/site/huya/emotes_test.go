package huya

import "testing"

// Huya's emoji, written as /{code or as [name], reach the chat with their
// pictures; codes it has none for, and words in brackets, do not.
func TestDanmakuEmotes(t *testing.T) {
	dm, ok := parseDanmaku(pushFrame(uriMessageNotice, "观众", "哈哈/{dx/{kun[赞]/{zz[什么]", 0))
	if !ok {
		t.Fatal("not read")
	}
	want := map[string]string{
		"/{dx":  emoteBase + "dx.png",
		"/{kun": emoteBase + "kun.png",
		"[赞]":   emoteBase + "zan.png",
	}
	if len(dm.Emotes) != len(want) {
		t.Fatalf("emotes %v, want %v", dm.Emotes, want)
	}
	for k, v := range want {
		if dm.Emotes[k] != v {
			t.Errorf("%s: %q, want %q", k, dm.Emotes[k], v)
		}
	}
	if dm, _ := parseDanmaku(pushFrame(uriMessageNotice, "a", "没有表情", 0)); dm.Emotes != nil {
		t.Errorf("plain text: emotes %v", dm.Emotes)
	}
	if n := len(Emotes()); n != len(emoteCodes) || Emotes()[0].Escape != "/{dx" || Emotes()[0].Name != "[大笑]" {
		t.Errorf("Emotes() %d, first %+v", n, Emotes()[0])
	}
}
