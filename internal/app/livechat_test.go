package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/site"
)

// The side panel lists what the room says, who said it with it: the
// blocked left out, those kept off the screen (scrolling hidden, 合并重复)
// still listed, one sent from here once, and only the newest kept.
func TestChatListNotes(t *testing.T) {
	st := &danmakuPrefs{Block: []string{"广告"}, HideScroll: true, Merge: true}
	d := newLiveDanmaku(st)
	now := time.Now()
	d.add(site.Danmaku{User: "甲", Text: "你好"}, now)
	d.add(site.Danmaku{User: "乙", Text: "你好"}, now)
	d.add(site.Danmaku{User: "丙", Text: "加我买广告"}, now)
	d.add(site.Danmaku{User: "丁", Text: "  "}, now)
	d.addMine("主播好", nil, now)
	d.add(site.Danmaku{User: "我", Text: "主播好"}, now) // its echo
	var got []string
	for _, ln := range d.list.lines {
		got = append(got, fmt.Sprint(ln.user, ":", ln.text, ln.mine))
	}
	if want := "甲:你好false 乙:你好false :主播好true"; strings.Join(got, " ") != want {
		t.Fatalf("listed %q", got)
	}
	if len(d.flying) != 1 {
		t.Fatalf("%d fly: only the one sent from here should, scrolling ones hidden", len(d.flying))
	}
	for i := range chatListMax + 5 {
		d.list.note(site.Danmaku{Text: fmt.Sprint(i)}, false, now)
	}
	if n := len(d.list.lines); n != chatListMax || d.list.lines[n-1].text != fmt.Sprint(chatListMax+4) || cap(d.list.lines) > 2*chatListMax {
		t.Fatalf("kept %d (cap %d), last %q", n, cap(d.list.lines), d.list.lines[n-1].text)
	}
}

// A burst of lines goes into the shown list at a pace, not at once: a few
// at a time, turns at least chatMinGap apart, all in by the time the next
// burst is due; a burst far bigger than that lets go of its oldest.
func TestChatListPaces(t *testing.T) {
	var l chatList
	t0 := time.Now()
	l.shownAt = t0
	for i := range 5 { // a burst a second, as a room's frames come
		l.note(site.Danmaku{Text: fmt.Sprint("a", i)}, false, t0.Add(-time.Second))
	}
	l.toEnd()
	for i := range 12 {
		l.note(site.Danmaku{Text: fmt.Sprint("b", i)}, false, t0)
	}
	if len(l.lines) != 5 || len(l.queue) != 12 {
		t.Fatalf("shown: the burst went in at once: %d lines, %d waiting", len(l.lines), len(l.queue))
	}
	var turns []time.Time
	for now := t0; len(l.queue) > 0 && now.Before(t0.Add(2*time.Second)); now = now.Add(10 * time.Millisecond) {
		before := len(l.lines)
		l.pace(now)
		if n := len(l.lines) - before; n > 0 {
			if n > chatMaxBurst {
				t.Fatalf("%d at once", n)
			}
			turns = append(turns, now)
		}
	}
	if len(l.queue) != 0 || turns[len(turns)-1].Sub(t0) > 1100*time.Millisecond {
		t.Fatalf("%d still wait; last went in after %v", len(l.queue), turns[len(turns)-1].Sub(t0))
	}
	if len(turns) < 4 {
		t.Fatalf("in %d turns: it jumps", len(turns))
	}
	for i := 1; i < len(turns); i++ {
		if g := turns[i].Sub(turns[i-1]); g < chatMinGap {
			t.Fatalf("turns %v apart", g)
		}
	}
	l.shownAt = t0.Add(3 * time.Second)
	for i := range 100 {
		l.note(site.Danmaku{Text: fmt.Sprint("c", i)}, false, t0.Add(3*time.Second))
	}
	if len(l.queue) != chatQueueMax || l.queue[len(l.queue)-1].text != "c99" {
		t.Fatalf("%d wait, the last %q", len(l.queue), l.queue[len(l.queue)-1].text)
	}
}

// The wheel scrolls the list up, where it stands still as more comes: a
// pill says there is more, and takes it back down to the newest; the
// wheel back down to the end goes on following.
func TestChatListWheel(t *testing.T) {
	d := newLiveDanmaku(&danmakuPrefs{})
	for i := range 40 {
		d.add(site.Danmaku{User: "路人", Text: fmt.Sprint("第", i, "句")}, time.Now())
	}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Column(c).Fill().Children(func() { chatSide(c, d, "huya", true, nil, nil) })
	}, 360, 400)
	tt.Frame()
	tt.Frame()
	end := d.list.pos.MaxY
	if !tt.HasText("第39句") || d.list.away || end <= 0 {
		t.Fatal("the newest is not in view")
	}
	tt.Wheel(180, 200, 0, -200)
	tt.Advance(time.Second)
	tt.Frame()
	if !d.list.away || d.list.pos.Y >= end-50 {
		t.Fatalf("the wheel did not scroll it up: y %v of %v", d.list.pos.Y, end)
	}
	y, shown := d.list.pos.Y, len(d.list.lines)
	for i := range 3 {
		d.add(site.Danmaku{User: "路人", Text: fmt.Sprint("新来的", i)}, tt.Now())
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if len(d.list.lines) != shown || d.list.pos.Y != y || !tt.HasText("有新消息") {
		t.Fatalf("it moved while scrolled up: %d lines (were %d), y %v (was %v)", len(d.list.lines), shown, d.list.pos.Y, y)
	}
	if err := tt.Click("有新消息"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if d.list.away || tt.HasText("有新消息") || !tt.HasText("新来的2") {
		t.Fatal("the pill did not take it down to the newest")
	}
	tt.Wheel(180, 200, 0, -200)
	tt.Advance(time.Second)
	tt.Frame()
	tt.Wheel(180, 200, 0, 2000)
	tt.Advance(time.Second)
	tt.Frame()
	tt.Frame()
	if d.list.away || tt.HasText("回到最新") {
		t.Fatal("scrolled back to the end, it does not follow")
	}
}

// A line's bubble reads as the platform's app shows it: the badges as
// chips, the level first whatever order they came in, then the name and
// what was said; one sent from here says 我.
func TestChatBubbleSpans(t *testing.T) {
	var l chatList
	l.note(site.Danmaku{User: "观众", Text: "下棋", Badges: []site.Badge{
		{Kind: site.BadgeFans, Name: "楚河", Level: 5}, {Kind: site.BadgeNoble, Name: "领主", Level: 3}, {Kind: site.BadgeLevel, Level: 18}}}, false, time.Now())
	l.note(site.Danmaku{Text: "主播好"}, true, time.Now())
	text := func(platform string, ln chatLine) string {
		var s []string
		spans, _ := chatStyleOf(platform).spans(ln, colOnMedia)
		for _, sp := range spans {
			if sp.Background.A > 0 {
				s = append(s, "["+sp.Text+"]")
			} else if sp.Text != " " {
				s = append(s, sp.Text)
			}
		}
		return strings.Join(s, "")
	}
	for platform, want := range map[string]string{
		"huya":     "[◆ 18][5 楚河][领主]观众：下棋",
		"douyin":   "[◆ 18][♥ 5][领主]观众：下棋",
		"bilibili": "[荣耀 18][楚河 5][领主]观众：下棋",
	} {
		if got := text(platform, l.lines[0]); got != want {
			t.Errorf("%s: %q, want %q", platform, got, want)
		}
	}
	if got := text("douyin", l.lines[1]); got != "我：主播好" {
		t.Errorf("mine: %q", got)
	}
}

// In a busy room the lines do not rise in: one comes before the last has
// risen, and the window would be built at the display's rate without end.
// In a calm one they do.
func TestChatRisesOnlyWhenCalm(t *testing.T) {
	now := time.Now()
	l := &chatList{shownAt: now}
	let := func(gap time.Duration) chatLine {
		now = now.Add(gap)
		l.shownAt = now
		l.note(site.Danmaku{Text: "x"}, false, now)
		l.pace(now)
		return l.lines[len(l.lines)-1]
	}
	if !let(2 * time.Second).rises {
		t.Error("a line in a calm chat does not rise in")
	}
	for range 5 {
		if let(300 * time.Millisecond).rises {
			t.Fatal("a line rises in 300ms after the one before it")
		}
	}
	if !let(2 * time.Second).rises {
		t.Error("calm again, a line does not rise in")
	}

	// And one that does not rise has no frames drawn for it.
	for _, rises := range []bool{false, true} {
		l := &chatList{lines: []chatLine{{text: "一", id: 1}}}
		tt := ui.NewTester(func(c *ui.Context) { l.view(c, chatStyleOf("huya")) }, 300, 300)
		tt.Advance(time.Second)
		l.lines = append(l.lines, chatLine{text: "二", id: 2, rises: rises})
		tt.Frame()
		if tt.FramePending() != rises {
			t.Errorf("rises %v: another frame asked for: %v", rises, tt.FramePending())
		}
	}
}
