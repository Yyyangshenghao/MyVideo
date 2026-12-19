package app

// A list of rooms is kept fresh as it shows, read again in the background
// and swapped in whole once read, the old shown meanwhile, rather than
// emptied and read again (stale-while-revalidate): 关注 every
// followPageFresh while it shows, so who went live shows; 推荐 once it is
// recommendPageFresh old, as the window comes back or the page is chosen
// again, swapped in only with its top in view, so what is being looked at
// further down does not change under the pointer.

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/site"
)

const (
	followPageFresh    = time.Minute     // 关注's rooms are read again this often while it shows
	recommendPageFresh = 5 * time.Minute // 推荐's, once this old
	freshPages         = 3               // the most pages of 推荐 read again: those further down are read as they come
	freshPagesAnywhere = 10              // of 关注, swapped in wherever it is scrolled: those past are kept as they were
	freshTimeout       = 20 * time.Second
)

// freshRooms is a list's rooms read again, waiting to be swapped in.
type freshRooms struct {
	rooms []site.Room
	page  int
	more  bool
	at    time.Time
}

// keepFresh, as l shows (with rooms), swaps in what was read again where it
// may, and reads it again once due, while the window is in front: a
// window behind waits, as the view is built again as it comes back.
func (a *App) keepFresh(c *ui.Context, l *roomList) { keepFreshOn(c, a.win.Update, l) }

// keepFreshOn is keepFresh, reading again through update to the main thread.
func keepFreshOn(c *ui.Context, update func(func()), l *roomList) {
	if l.fresh != nil && (l.anywhere || l.topInView) {
		l.applyFresh()
	}
	due := l.due
	if !due && l.stale > 0 && !l.readAt.IsZero() {
		left := l.stale - time.Since(l.readAt)
		if left > 0 {
			c.After(left) // to read it again then
			return
		}
		due = true
	}
	if due && l.fresh == nil && c.WindowActive() {
		revalidate(update, l)
	}
}

// expire has l read again as it next shows, wherever it is in its time.
func (l *roomList) expire() { l.due = true }

// revalidate reads l's rooms again in the background, as many pages as it
// holds (up to freshPages), for keepFresh to swap in, through update on the
// main thread: nothing while a page
// is being read, or it is read again already. A failed read keeps what is
// shown, saying nothing, and tries again when due again.
func revalidate(update func(func()), l *roomList) {
	if l.revalidating || l.loading {
		return
	}
	l.revalidating, l.due = true, false
	most := freshPages
	if l.anywhere {
		most = freshPagesAnywhere
	}
	gen, pages, fetch := l.gen, max(1, min(l.page, most)), l.fetch
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), freshTimeout)
		defer cancel()
		var f freshRooms
		var err error
		for page := 1; page <= pages; page++ {
			var p site.RoomPage
			if p, err = fetch(ctx, page); err != nil {
				break
			}
			f.rooms, f.page, f.more = append(f.rooms, p.Rooms...), page, p.HasMore
			if !p.HasMore {
				break
			}
		}
		f.at = time.Now()
		update(func() {
			l.revalidating = false
			switch {
			case gen != l.gen: // emptied and read anew meanwhile
			case err != nil:
				l.readAt = f.at // tried: again when due again
			default:
				l.fresh = &f
				preloadCovers(roomCovers(f.rooms), false)
			}
		})
	}()
}

// applyFresh swaps the rooms read again in for those shown, letting go of
// a page being read past them. Read again short of the pages shown (past
// freshPagesAnywhere, with more to come), those shown past what was read
// again stay, as they were, so that the list does not shrink under the
// pointer.
func (l *roomList) applyFresh() {
	f := l.fresh
	l.fresh = nil
	old, page, more := l.items, l.page, l.more
	l.pager.reset()
	for _, r := range f.rooms {
		if r.ID != "" && !l.seen[r.ID] {
			l.seen[r.ID] = true
			l.items = append(l.items, r)
		}
	}
	l.page, l.more, l.readAt = f.page, f.more, f.at
	if f.more && f.page < page {
		for _, r := range old {
			if r.ID != "" && !l.seen[r.ID] {
				l.seen[r.ID] = true
				l.items = append(l.items, r)
			}
		}
		l.page, l.more = page, more
	}
}
