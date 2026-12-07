package app

import (
	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// A Swiper's videos (Douyin's) play in one window that steps through the
// list they were chosen from, ↑ and ↓ or 上一条 and 下一条, and goes on to
// the next when one ends.

// swipeQueue is where in a list a swiping window is. The list is the
// browser's own, so that both read its pages through the same cursor.
type swipeQueue struct {
	list *videoList
	idx  int
}

// swipeAhead is how near its end a list reads its next page.
const swipeAhead = 3

// fixedList is a list of vs that reads no more.
func fixedList(vs []vod.Video) *videoList {
	l := newVideoList(nil)
	l.started = true
	for _, v := range vs {
		if !l.seen[v.ID] {
			l.seen[v.ID] = true
			l.videos = append(l.videos, v)
		}
	}
	return l
}

// openSwipe plays v in the platform's swiping window, stepping through l.
func (a *App) openSwipe(st *vodState, l *videoList, v vod.Video) {
	if l == nil || !l.seen[v.ID] {
		l = fixedList([]vod.Video{v})
	}
	q := &swipeQueue{list: l}
	for i, x := range l.videos {
		if x.ID == v.ID {
			q.idx = i
		}
	}
	key := st.p.ID() + "/swipe"
	if vw := a.videos[key]; vw != nil && !vw.win.IsDestroyed() {
		vw.swipe = q
		vw.show(q.idx)
		vw.win.Focus()
		return
	}
	a.newVideoWindow(st, key, v, q)
	a.readAhead(q)
}

// readAhead reads the list's next page when the window nears its end.
func (a *App) readAhead(q *swipeQueue) {
	if q.idx >= len(q.list.videos)-swipeAhead && q.list.fetch != nil {
		a.loadVideos(q.list)
	}
}

// step goes d videos on, and says whether there was one to go to.
func (vw *videoWindow) step(d int) bool {
	q := vw.swipe
	if q == nil {
		return false
	}
	i := q.idx + d
	if i < 0 || i >= len(q.list.videos) {
		switch {
		case d < 0:
			vw.say("已经是第一条")
		case q.list.loading:
			vw.say("正在加载更多…")
		default:
			vw.say("没有更多了")
		}
		vw.app.readAhead(q)
		return false
	}
	vw.show(i)
	return true
}

// show plays the list's i-th video in place of the one playing.
func (vw *videoWindow) show(i int) {
	q := vw.swipe
	if i < 0 || i >= len(q.list.videos) {
		return
	}
	vw.report(true)
	q.idx = i
	v := q.list.videos[i]
	vw.video, vw.detail, vw.part, vw.stream = v, nil, 0, vod.Stream{}
	vw.related, vw.relLoaded, vw.ix = nil, false, interactState{}
	vw.win.SetTitle(v.Title)
	vw.load(0, 0, -1)
	vw.app.readAhead(q)
}

// swipeButtons are 上一条 and 下一条, and where in the list the window is.
func (vw *videoWindow) swipeButtons(c *ui.Context) {
	q := vw.swipe
	if q == nil {
		return
	}
	if iconButton(c.Key("swipe-prev"), iconPrev, "上一条（↑）", nil).Disabled(q.idx <= 0).Clicked() {
		vw.step(-1)
	}
	if iconButton(c.Key("swipe-next"), iconNext, "下一条（↓）", nil).Clicked() {
		vw.step(1)
	}
}
