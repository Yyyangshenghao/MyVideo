package app

import (
	"context"

	"github.com/egoist/mygo/ui"
)

// pager is what a list read a page at a time has whatever it lists: what
// it holds, in the order read, each once; the read in flight; the error
// that stopped it; and its grid's scroll. roomList and videoList add where
// their next page is.
type pager[T any] struct {
	items   []T
	seen    map[string]bool // the ids of items
	loading bool
	err     error
	gen     int // bumped by reset, so that a stale page is dropped
	grid    ui.GridState
	cancel  context.CancelFunc // the read in flight's
}

// reset empties p for reading again from the start, letting go of the
// read in flight.
func (p *pager[T]) reset() {
	p.gen++
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
	p.items, p.seen, p.loading, p.err = nil, map[string]bool{}, false, nil
}

// fetch reads a page with read off the main thread, then, on it through
// update, adds what it read not held already (by id; "" is left out) and
// hands done how many were new, or the error, for the list to move on —
// unless p was reset meanwhile. It reports whether it started: not while
// a read is in flight.
func (p *pager[T]) fetch(update func(func()), id func(T) string, read func(context.Context) ([]T, error), done func(added int, err error)) bool {
	if p.loading {
		return false
	}
	p.loading, p.err = true, nil
	gen := p.gen
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	go func() {
		items, err := read(ctx)
		cancel()
		update(func() {
			if gen != p.gen {
				return
			}
			p.loading = false
			if err != nil {
				p.err = err
				done(0, err)
				return
			}
			if p.seen == nil {
				p.seen = map[string]bool{}
			}
			added := 0
			for _, it := range items {
				k := id(it)
				if k == "" || p.seen[k] {
					continue
				}
				p.seen[k] = true
				p.items = append(p.items, it)
				added++
			}
			done(added, nil)
		})
	}()
	return true
}
