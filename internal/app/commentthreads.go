package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// The talk under a reply stands, as Threads', in the reply's own column,
// avatar under avatar, a line linking each to the one above.
const (
	cmReplyWords = cmReplyIndent + cmReplyAvatar + 10 // the replies' words
	cmChainX     = cmReplyIndent + cmReplyAvatar/2    // the line down a talk
	// subBatch is how many more of the talk under a reply each click
	// shows: none till asked, and never all at once, so the replies after
	// it are not pushed far away.
	subBatch = 3
)

// replyItem is a row of a thread's replies as they show: a reply to the
// comment (step 1), one of the talk under it (step 2), or the way to the
// rest of that talk (fold).
type replyItem struct {
	cm    vod.Comment
	sub   bool   // in the talk under a reply
	group string // that reply, for one in its talk
	// fold, on the way to the rest of the talk under group, is how many
	// they are, and who.
	fold  bool
	n     int
	faces []vod.Author
	shown int // how many of the talk show above it
}

// arrangeReplies orders replies, as the platform gives them by time, as
// Threads shows a talk: those to the comment in their order, each with,
// under it, every reply that answers it or a reply under it, in the order
// of the talk (each after what it answers, by ParentID, else by whom it
// names), as many of them as shown has for the reply (none by default).
func arrangeReplies(replies []vod.Comment, shown map[string]int) []replyItem {
	parent := replyParents(replies)
	kids := make([][]int, len(replies))
	var tops []int
	for i := range replies {
		if parent[i] >= 0 {
			kids[parent[i]] = append(kids[parent[i]], i)
		} else {
			tops = append(tops, i)
		}
	}
	var talk func(i int, out []int) []int
	talk = func(i int, out []int) []int {
		for _, k := range kids[i] {
			out = talk(k, append(out, k))
		}
		return out
	}
	var out []replyItem
	for _, t := range tops {
		top := replies[t]
		out = append(out, replyItem{cm: top})
		under := talk(t, nil)
		show := under[:min(len(under), shown[top.ID])]
		prev := t
		for _, i := range show {
			r := replies[i]
			if parent[i] == prev {
				r.ReplyTo = "" // answering the one linked just above, as its place says
			}
			prev = i
			out = append(out, replyItem{cm: r, sub: true, group: top.ID})
		}
		if rest := under[len(show):]; len(rest) > 0 {
			f := replyItem{sub: true, group: top.ID, fold: true, n: len(rest), shown: len(show)}
			for _, i := range rest {
				if len(f.faces) < 3 {
					f.faces = append(f.faces, replies[i].Author)
				}
			}
			out = append(out, f)
		}
	}
	return out
}

// firstTops is items up to their nth reply to the comment, with the talk
// under each.
func firstTops(items []replyItem, n int) []replyItem {
	for i, it := range items {
		if !it.sub {
			if n == 0 {
				return items[:i]
			}
			n--
		}
	}
	return items
}

// replyParents is, for each of replies, the one before it that it
// answers (by ParentID, else the latest by whom it names), or -1 for one
// answering the comment.
func replyParents(replies []vod.Comment) []int {
	at := make(map[string]int, len(replies))
	parent := make([]int, len(replies))
	for i, r := range replies {
		parent[i] = -1
		if j, ok := at[r.ParentID]; ok && r.ParentID != "" {
			parent[i] = j
		} else if r.ReplyTo != "" {
			for j := i - 1; j >= 0; j-- {
				if replies[j].Author.Name == r.ReplyTo {
					parent[i] = j
					break
				}
			}
		}
		at[r.ID] = i
	}
	return parent
}

// countTops is how many of replies answer the comment itself.
func countTops(replies []vod.Comment) int {
	n := 0
	for _, p := range replyParents(replies) {
		if p < 0 {
			n++
		}
	}
	return n
}

// topOf is the reply to the comment whose talk id is in, among replies;
// id itself when it is one, or not there.
func topOf(replies []vod.Comment, id string) string {
	parent := replyParents(replies)
	for i, r := range replies {
		if r.ID != id {
			continue
		}
		for parent[i] >= 0 {
			i = parent[i]
		}
		return replies[i].ID
	}
	return id
}

// lineState is what a line of a thread does on a row: nothing, run on
// through it, or end on it, curving into what it shows.
type lineState int

const (
	lineNone lineState = iota
	linePass
	lineBranch // running on through it, and curving into it too
	lineEnd
)

// threadRow is a row under a comment: a replyItem, or the field of a
// reply (field); with what the comment's line (mainLine) and the line of
// the reply it is in the talk of (subLine) do on it.
type threadRow struct {
	replyItem
	field     bool
	fieldLeft float32 // the field's left, by what it answers
	mainLine  lineState
	// The line down the talk under a reply: from the top of the row to
	// its avatar (chainUp), from its avatar to its bottom (chainDown), or
	// through it, beside the field of a reply (chainPass).
	chainUp, chainDown, chainPass bool
}

// threadRows lays items out with the field of a reply after row at (-1:
// before them all; -2: none), and where the lines run: the comment's down
// to its last reply, or past them all to the line of 展开 (links), curving
// into each reply to it; each reply's, avatar to avatar, down the talk
// under it.
func threadRows(items []replyItem, at int, links bool) []threadRow {
	var rows []threadRow
	// Under the comment, the field stands level with the replies'
	// avatars; under a reply, with its words.
	if at == -1 {
		rows = append(rows, threadRow{field: true, fieldLeft: cmReplyIndent})
	}
	for i, it := range items {
		rows = append(rows, threadRow{replyItem: it})
		if at == i {
			rows = append(rows, threadRow{field: true, fieldLeft: cmReplyWords})
		}
	}
	end := len(rows) // the main line runs past them all
	if !links {
		end = -1
		for i, r := range rows {
			if !r.field && !r.sub {
				end = i
			}
		}
	}
	for i := range rows {
		switch {
		case i < end && !rows[i].field && !rows[i].sub:
			rows[i].mainLine = lineBranch // each reply to the comment its own curve
		case i < end:
			rows[i].mainLine = linePass
		case i == end:
			rows[i].mainLine = lineEnd
		}
	}
	for i, r := range rows {
		if r.field || r.sub {
			continue
		}
		last := -1
		for j := i + 1; j < len(rows) && (rows[j].field || rows[j].sub); j++ {
			if !rows[j].field {
				last = j
			}
		}
		if last < 0 {
			continue
		}
		rows[i].chainDown = true
		for j := i + 1; j <= last; j++ {
			if rows[j].field {
				rows[j].chainPass = true
				continue
			}
			rows[j].chainUp, rows[j].chainDown = true, j < last
		}
	}
	return rows
}

// lineSeg adds a stretch of a line to a path.
type lineSeg func(p *ui.Path)

// linePaths is a thin line down a thread, x from the left of r, a row of
// the thread, from top down, as head and tail: through it to its bottom
// (linePass, all head), ending on it, curving into what stands at y,
// whose left is at to (lineEnd), or both, as Threads links each reply
// (lineBranch), the curve the head and the rest of the way down the tail.
func linePaths(r ui.Rect, x, top float32, st lineState, y, to float32) (head, tail lineSeg) {
	const bend = 10
	x += r.X
	switch st {
	case linePass:
		head = straight(x, top, r.Y+r.H)
	case lineBranch, lineEnd:
		head = func(p *ui.Path) {
			p.MoveTo(x, top).LineTo(x, y-bend).QuadTo(x, y, x+bend, y).LineTo(r.X+to-6, y)
		}
		if st == lineBranch {
			tail = straight(x, y-bend, r.Y+r.H)
		}
	}
	return head, tail
}

// straight is a line down from y0 to y1 at x.
func straight(x, y0, y1 float32) lineSeg {
	return func(p *ui.Path) { p.MoveTo(x, y0).LineTo(x, y1) }
}

// strokeGrown draws a line of a row, head then tail, as far as it has
// grown: a row come in draws it all from the top down as grow goes to 1;
// a row there before has its head, and its tail as far as tailGrow says,
// once the line comes to run on past it.
func strokeGrown(p *ui.Painter, head, tail lineSeg, grow, tailGrow float32) {
	ink := inksIn(p.Theme()).thread
	path := func(segs ...lineSeg) *ui.Path {
		out := new(ui.Path)
		for _, s := range segs {
			if s != nil {
				s(out)
			}
		}
		return out
	}
	switch {
	case grow < 1:
		if grow > 0 && (head != nil || tail != nil) {
			p.StrokePath(path(head, tail).Trim(0, grow), 1.5, ink)
		}
		return
	case head != nil:
		p.StrokePath(path(head), 1.5, ink)
	}
	if tail != nil && tailGrow > 0 {
		p.StrokePath(path(tail).Trim(0, min(tailGrow, 1)), 1.5, ink)
	}
}

// lineStep is how long the line down a thread takes over each row it comes
// down: the rows opened, it runs down them one after another, curving into
// each as it comes to it.
const lineStep = 45 * time.Millisecond

// lineTurns is the most turns the rows opened wait for: past it, they come
// in together, not one after another for seconds.
const lineTurns = 6

// lineGrowth is how far the lines of row, key under the comment, have
// grown: fresh, it is new, opened, and draws them in its turn, the kth
// of those (after what was there grows its tail, in the first turn); not,
// they show whole. tails says, of the comment's line and the talk's, which
// run on past it, growing as they come to.
func (vw *videoWindow) lineGrowth(c *ui.Context, row ui.Element, key string, fresh bool, k int, tails [2]bool) (grow float32, tail [2]float32, shown float32) {
	cl := &vw.comments
	if cl.lineAt == nil {
		cl.lineAt = map[string]time.Time{}
	}
	now := c.Now()
	at, seen := cl.lineAt[key]
	if !seen {
		if fresh {
			at = now.Add(lineStep * time.Duration(min(k, lineTurns)+1))
		}
		cl.lineAt[key] = at
	}
	grow, shown = 1, 1
	if !at.IsZero() {
		d := now.Sub(at)
		if d < lineStep {
			grow = max(0, float32(d)/float32(lineStep))
		}
		// What it shows comes in as the line reaches its avatar.
		if e := d - lineStep/3; e < contentIn {
			shown = smoothstep(max(0, float32(e)/float32(contentIn)))
		}
		if grow < 1 || shown < 1 {
			c.After(16 * time.Millisecond) // on, a frame at a time
		}
	}
	for i, on := range tails {
		v := float32(0)
		if on {
			v = 1
		}
		tail[i] = row.AnimateTo(fmt.Sprint("tail-", i), v, ui.Animation{Duration: lineStep, Ease: ui.Linear})
	}
	return grow, tail, shown
}

// contentIn is how long what a row opened shows takes to come in.
const contentIn = 150 * time.Millisecond

// lineSeen tells whether the row key under the comment has shown before.
func (vw *videoWindow) lineSeen(key string) bool {
	_, ok := vw.comments.lineAt[key]
	return ok
}

// linkReply draws, on row, while the reply being written answers it (on),
// a line from under its avatar, centred x from the row's left and ending
// bottom from its top, down into the field of the reply under the row,
// whose left is at field: it draws itself on as the field flies in, to
// show the reply going under the one it answers.
func linkReply(c *ui.Context, row ui.Element, on bool, x, bottom, field float32) {
	if !on {
		row.Jump("reply-link", 0)
		return
	}
	ink := inksOf(c).replyLink
	grow := row.AnimateTo("reply-link", 1, ui.Animation{Duration: 320 * time.Millisecond, Delay: 120 * time.Millisecond})
	row.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if grow <= 0 {
			return
		}
		const bend = 10
		ax, top := r.X+x, r.Y+bottom+4
		y := r.Y + r.H + cmReplyPadY + cmFieldH/2 // the field's middle, under the row
		path := new(ui.Path).MoveTo(ax, top).LineTo(ax, y-bend).QuadTo(ax, y, ax+bend, y).LineTo(r.X+field-6, y)
		p.StrokePath(path.Trim(0, grow), 1.5, ink)
	})
}
