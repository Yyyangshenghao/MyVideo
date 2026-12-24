package app

import (
	"cmp"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/site"
)

// A room's side panel, in the live window as in the swipe page playing a
// room: its chat as a list, newest at the bottom, each line who said it
// over what they said.
//
// The lines come in at a pace, as blivechat's ChatRenderer lets them
// (github.com/xfgryujk/blivechat): a room's chat comes in bursts, a frame
// of the connection bringing many at once, and shown as they come the list
// jumps. They wait in a queue, and go out one at a time, spread over the
// time until the next burst is due (the longest of the gaps between the
// last ones), a little at random, never closer than chatMinGap; a queue
// longer than that time can hold goes out a few at a time, and one far
// behind lets go of its oldest, which would be stale.
//
// While the list is scrolled up from its end, by the wheel or the
// touchpad, it stands still: what comes waits, and a pill says there is
// more; it, or scrolling back to the end, lets them in at once.
//
// It keeps few lines, each its own copy of two short strings (a chat's
// frames are decoded in bulk: a line must not hold one alive), and builds
// them only while the panel shows.

const (
	chatListMax   = 150                     // lines the list keeps; older ones go
	chatQueueMax  = 24                      // lines waiting their turn while it follows; older ones go
	chatMinGap    = 150 * time.Millisecond  // the closest two turns come
	chatMaxGap    = 1000 * time.Millisecond // the furthest apart, while lines wait
	chatMaxBurst  = 3                       // lines a turn lets in, far behind
	chatGapWindow = 3 * time.Second         // how far back the gaps between bursts are kept
	chatAtEnd     = 4                       // DIPs from the end that are the end
	chatCalm      = 700 * time.Millisecond  // since the line before it, for one to rise in (chatRise)
	chatSettle    = 400 * time.Millisecond  // how long after the last scroll by hand it may be taken as back at the end
)

// chatLine is one line of the list.
type chatLine struct {
	user, text string
	badges     []site.Badge      // the sender's, levels first, then the medal, then the rank
	emotes     map[string]string // the pictures of the emoji text names, by their code
	sticker    string            // the picture of a big emoji alone, said in place of text
	id         int               // its place among all noted, for its key
	mine       bool              // sent from here
	rises      bool              // comes in with chatRise
}

// chatList is what a room said, for the side panel.
type chatList struct {
	lines []chatLine
	queue []chatLine // come, waiting their turn, or while it is scrolled up
	ids   int        // the last id given
	away  bool       // scrolled up from the end: it stands still
	pos   ui.ScrollState

	scrolledAt time.Time // when it was last scrolled by hand: a wheel's glide takes a moment to set off

	gaps    []time.Duration // between the last bursts, the oldest first
	lastIn  time.Time       // when the last came
	nextOut time.Time       // when the next turn is
	shownAt time.Time       // when the panel last showed it
	letAt   time.Time       // when a turn last let lines in
}

// note queues dm, which came at now; with the panel not showing, it goes
// straight into the list, there being nothing to pace.
func (l *chatList) note(dm site.Danmaku, mine bool, now time.Time) {
	text := strings.TrimSpace(dm.Text)
	if text == "" {
		return
	}
	l.ids++
	ln := chatLine{user: strings.Clone(dm.User), text: strings.Clone(text), id: l.ids, mine: mine,
		emotes: cloneEmotes(dm.Emotes), sticker: strings.Clone(dm.Sticker)}
	if len(dm.Badges) > 0 {
		ln.badges = make([]site.Badge, len(dm.Badges))
		for i, b := range dm.Badges {
			ln.badges[i] = site.Badge{Kind: b.Kind, Name: strings.Clone(b.Name), Level: b.Level}
		}
		slices.SortStableFunc(ln.badges, func(a, b site.Badge) int { return cmp.Compare(a.Kind, b.Kind) })
	}
	if !l.lastIn.IsZero() {
		if gap := now.Sub(l.lastIn); gap > 0 { // those of one burst come together
			l.gaps = append(l.gaps, gap)
		}
		var sum time.Duration
		for _, g := range l.gaps {
			sum += g
		}
		for len(l.gaps) > 10 || sum > chatGapWindow && len(l.gaps) > 1 {
			sum -= l.gaps[0]
			l.gaps = l.gaps[1:]
		}
	}
	l.lastIn = now
	if now.Sub(l.shownAt) > time.Second && !l.away {
		l.push(ln)
		return
	}
	l.queue = append(l.queue, ln)
	limit := chatQueueMax
	if l.away {
		limit = chatListMax
	}
	if n := len(l.queue) - limit; n > 0 {
		l.queue = dropFront(l.queue, n)
	}
}

// push puts ln at the end of the list, letting go of the oldest.
func (l *chatList) push(ln chatLine) {
	if n := len(l.lines) - chatListMax + 1; n > 0 {
		l.lines = dropFront(l.lines, n)
	}
	l.lines = append(l.lines, ln)
}

// dropFront lets go of the first n of s, in place.
func dropFront(s []chatLine, n int) []chatLine {
	copy(s, s[n:])
	clear(s[len(s)-n:])
	return s[:len(s)-n]
}

// pace lets in the lines whose turn it is at now, and says how long until
// the next turn; 0 when none waits.
func (l *chatList) pace(now time.Time) time.Duration {
	if l.away || len(l.queue) == 0 {
		return 0
	}
	if now.Before(l.nextOut) {
		return l.nextOut.Sub(now)
	}
	est := chatMaxGap // until a gap is known
	if len(l.gaps) > 0 {
		est = slices.Max(l.gaps)
	}
	left := max(l.lastIn.Add(est).Sub(now), time.Millisecond) // until the next burst is due
	turns := max(int(left/chatMinGap), 1)                     // as many as fit in it
	n := 1
	if len(l.queue) > turns {
		n = min((len(l.queue)+turns-1)/turns, chatMaxBurst)
	}
	// A line rises in only while the chat is calm. In a busy room one comes
	// before the last has risen, and the window would be built and drawn at
	// the display's rate without end.
	calm := n == 1 && now.Sub(l.letAt) >= chatCalm
	l.letAt = now
	for _, ln := range l.queue[:n] {
		ln.rises = calm
		l.push(ln)
	}
	l.queue = dropFront(l.queue, n)
	wait := chatMinGap
	if n == 1 && len(l.queue) > 0 {
		// Spread over what is left, a little at random, so that it reads
		// as people talking rather than a clock.
		wait = time.Duration(float64(left) / float64(len(l.queue)) * (0.5 + rand.Float64()))
		wait = min(max(wait, chatMinGap), chatMaxGap)
	}
	l.nextOut = now.Add(wait)
	if len(l.queue) == 0 {
		return 0
	}
	return wait
}

// toEnd lets in all that waits and goes back to the end, following it.
func (l *chatList) toEnd() {
	for _, ln := range l.queue {
		l.push(ln)
	}
	l.queue = l.queue[:0]
	l.away = false
	l.pos.Y = math.MaxFloat32 // the container keeps it at the end
}

// input takes the wheel and the touchpad over the list: scrolled by
// hand, it stands still, until it comes back to its end.
func (l *chatList) input(ev ui.InputEvent) bool {
	if ev.Kind == ui.InputScroll && ev.DY != 0 {
		l.pos.Y = min(l.pos.Y, l.pos.MaxY) // from where it shows, not from the end it is kept at
		l.away = true
		l.scrolledAt = time.Now()
		if !ev.Time.IsZero() {
			l.scrolledAt = ev.Time
		}
	}
	return false
}

// chatSide is the room's chat filling the side panel, as platform's app
// shows it (chatStyle): d is nil while the room opens, reading whether its
// chat can be read at all; onClose closes the panel; foot, if not nil,
// goes under the list.
func chatSide(c *ui.Context, d *liveDanmaku, platform string, reading bool, onClose, foot func()) {
	t := c.Theme()
	ui.Column(c.Key("chat-side")).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
		ui.Row(c).Height(52).Padding(0, 12, 0, 20).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Text(c, "弹幕").FontSize(15).FontWeight(700).TextColor(t.Text)
			ui.Spacer(c)
			if onClose != nil && sideClose(c).Clicked() {
				onClose()
			}
		})
		switch {
		case !reading:
			emptyState(c, "chat-none", iconDanmakuOff, "这个直播间读不到弹幕")
		case d == nil || len(d.list.lines)+len(d.list.queue) == 0:
			emptyState(c, "chat-wait", iconDanmakuOn, "正在等待弹幕…")
		default:
			d.list.view(c, chatStyleOf(platform))
		}
		if foot != nil {
			foot()
		}
	})
}

// chatRise is how a new line comes in: up a little, out of nothing.
var chatRise = ui.ElementTransition{
	Duration: 240 * time.Millisecond,
	Ease:     smoothstep,
	Enter:    &ui.Motion{Y: 10},
}

// view is the list: following its end, its lines let in at their pace,
// or standing still while scrolled up.
func (l *chatList) view(c *ui.Context, style chatStyle) {
	now := c.Now()
	l.shownAt = now
	if l.away {
		if settled := now.Sub(l.scrolledAt); settled < chatSettle {
			c.After(chatSettle - settled) // to see where it comes to rest
		} else if !l.pos.Scrolling() && l.pos.MaxY-l.pos.Y < chatAtEnd {
			l.toEnd() // scrolled back down to the end
		}
	}
	if w := l.pace(now); w > 0 {
		c.After(w)
	}
	if !l.away {
		l.pos.Y = math.MaxFloat32
	}
	ui.Box(c.Key("chat-box")).Grow(1).MinHeight(0).Children(func() {
		ui.Scroll(c.Key("chat-scroll")).Fill().TrackScroll(&l.pos).HandleInput(l.input).Children(func() {
			ui.Column(c).Padding(6, 14, 22, 14).Gap(6).AlignItems(ui.Start).Children(func() {
				for _, ln := range l.lines {
					chatRow(c, ln, style)
				}
			})
		})
		panel := inksOf(c).panel // the list's edges fade into it
		ui.Box(c.Key("chat-fade-top")).Absolute().Top(0).Left(0).Right(0).Height(16).LinearGradient(ui.LinearGradient{From: panel, To: panel.Alpha(0), Angle: 180}).IgnoreInput(true)
		ui.Box(c.Key("chat-fade-bottom")).Absolute().Bottom(0).Left(0).Right(0).Height(20).LinearGradient(ui.LinearGradient{From: panel.Alpha(0), To: panel, Angle: 180}).IgnoreInput(true)
		if !l.away {
			return
		}
		// Round, an icon alone, as the app's buttons are: near white while
		// there is more to read, charcoal once it is only the way down.
		label := "回到最新"
		if len(l.queue) > 0 {
			label = "有新消息"
		}
		b := iconPill(c.Key("chat-new"), iconChevronDown, label, len(l.queue) > 0).Absolute().Bottom(16).Right(16).
			Shadow(0, 8, 24, 0, inksOf(c).shadow).Transition(chatRise)
		if b.Clicked() {
			l.toEnd()
		}
	})
}

// chatRow is one danmaku in a bubble of its own, hugging its text, as
// the platforms' own apps show their chat (chatStyle); one sent from here
// is ringed.
func chatRow(c *ui.Context, ln chatLine, style chatStyle) {
	t := c.Theme()
	row := ui.Box(c.Key(fmt.Sprint("chat-", ln.id))).Padding(6, 12).Radius(15).Background(chatBubble(c)).Shrink(0)
	if ln.rises {
		row.Transition(chatRise)
	}
	if ln.mine {
		row.Border(1, veil(c, 0.22))
	}
	row.Children(func() {
		spans, pics := style.on(t).spans(ln, t.Text.Alpha(0.95))
		text := ui.RichText(c, spans...).FontSize(chatTextSize).LineHeight(1.55).Selectable()
		if pics != nil {
			text.DrawObjects(pics.draw(c))
		}
	})
}

// sideView is the live window's side panel: the room's chat.
func (pw *playerWindow) sideView(c *ui.Context) {
	a := pw.app
	winW, _ := c.Size()
	w := a.sideWidth(winW)
	beside := winW >= sideStageMin+w+32
	titleRow := ownControls && pw.win != nil && !pw.win.IsFullScreen()
	wrap := ui.Themed(c.Key("side-wrap"), themeFor(pw.site.ID())).Background(ui.Transparent).Shrink(0).AlignItems(ui.Stretch)
	if titleRow {
		wrap.Padding(0, 16, 16, 16)
	} else {
		wrap.Padding(16)
	}
	resizing := false
	wrap.Children(func() {
		if beside {
			wrap.Background(inksOf(c).gutter)
		} else {
			wrap.Absolute().Top(0).Right(0).Bottom(0).ZIndex(40)
		}
		if titleRow {
			sideTitleRow(c, pw.win, beside)
		}
		ui.Column(c.Key("side")).Width(w).Grow(1).MinHeight(0).Radius(12).Clip().Background(inksOf(c).panel).Children(func() {
			chatSide(c, pw.chat, pw.site.ID(), pw.chatReader() != nil, func() { pw.side = false }, nil)
			resizing = resizeSide(c, a, w)
		})
	})
	if !resizing {
		wrap.Transition(sideMotion)
	}
}
