package app

import (
	"net/http"
	"sync"
	"time"

	"github.com/egoist/mygo/ui/netimage"
)

// netimage has six workers for every picture in the app, and takes the
// last asked for first. A page of rooms is up to 120 (Huya's are), and
// handing them all to it at once kept every worker on covers far down the
// page while the first screen's waited: so what is ahead is fed to it a
// few at a time, from one goroutine, after the first screen has had its
// head start.
const (
	// firstScreen is about how many covers the first screen of a grid
	// shows: they load as they show, and the rest of a first page after.
	firstScreen = 12
	// coverHeadStart is how long a page's first screen has the workers to
	// itself before what is ahead of it is fed in.
	coverHeadStart = 600 * time.Millisecond
	// coverBatch covers are fed every coverPace: about what three workers
	// download in that time, so the other three are free for what shows.
	coverBatch = 3
	coverPace  = 250 * time.Millisecond
)

// coverFeed is the covers waiting to be preloaded, nearest first. A new
// page's replaces them: the list now read is the one in view, and what
// was left of another loads as it shows, if it does.
type coverFeed struct {
	mu   sync.Mutex
	urls []string
	gen  int // counts pushes, so the loop knows a new page came
	wake chan struct{}
}

var coverQueue = &coverFeed{wake: make(chan struct{}, 1)}

var startCovers sync.Once

// push puts urls in place of what waits and wakes the loop.
func (f *coverFeed) push(urls []string) {
	f.mu.Lock()
	f.urls = urls
	f.gen++
	f.mu.Unlock()
	select {
	case f.wake <- struct{}{}:
	default:
	}
}

// next takes up to n of what waits, and the push they came with.
func (f *coverFeed) next(n int) ([]string, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n = min(n, len(f.urls))
	batch := f.urls[:n:n]
	f.urls = f.urls[n:]
	return batch, f.gen
}

// run feeds what waits to preload, coverBatch at a time, waiting
// coverHeadStart after each new page first. It never returns.
func (f *coverFeed) run(preload func(...string), sleep func(time.Duration)) {
	fed := 0 // the push last fed from
	for range f.wake {
		for {
			batch, gen := f.next(coverBatch)
			if len(batch) == 0 {
				break
			}
			if gen != fed {
				// A new page: its first screen goes first. What came in
				// meanwhile is taken again, the nearest of the newest.
				fed = gen
				f.mu.Lock()
				if f.gen == gen {
					f.urls = append(batch, f.urls...)
				}
				f.mu.Unlock()
				sleep(coverHeadStart)
				continue
			}
			// netimage takes the last asked for first: the nearest last.
			for i, j := 0, len(batch)-1; i < j; i, j = i+1, j-1 {
				batch[i], batch[j] = batch[j], batch[i]
			}
			preload(batch...)
			sleep(coverPace)
		}
	}
}

// coversToPreload is what preloadCovers has downloaded of list. As each
// call takes the place of what waits from the one before, a page's covers
// are to be handed in one call, never one at a time.
func coversToPreload(list []string, later bool) []string {
	if !later {
		list = list[min(firstScreen, len(list)):]
	}
	var urls []string
	for _, u := range list {
		if u != "" {
			urls = append(urls, sized(u, coverSide))
		}
	}
	return urls
}

// preloadCovers has the covers of a page just read downloaded to disk
// before the grid scrolls to them, so that they show at once rather than
// fade in late; of a first page (later false), those after the first
// screen, which load as they show anyway. They are sized as the cards
// show them, at coverSide, so that the cards find them.
func preloadCovers(list []string, later bool) {
	urls := coversToPreload(list, later)
	startCovers.Do(func() {
		go coverQueue.run(netimage.Preload, time.Sleep)
	})
	coverQueue.push(urls)
}

func init() {
	// The default client keeps two idle connections to a host, and
	// netimage downloads six at a time from the same few CDNs: four of
	// every six would shake hands again. The proxy is the default's still.
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.MaxIdleConnsPerHost = 8
	netimage.SetClient(&http.Client{Transport: tr})
}
