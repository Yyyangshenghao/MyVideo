// Package webpage is a site's own page, in WebKit, kept hidden under a
// window: a platform's sign-in happens there, and its writes go from it,
// signed by the site's own scripts. It is let go when unused for a while and
// made again when asked.
//
// Ported from MyDouyin's internal/app/web.go, without its accounts and
// TikTok. It knows nothing of any one site: Options says which page to load
// and how to tell it is ready.
package webpage

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// Options are the site a Page is of.
type Options struct {
	// Home is the site's page, which the login shows on and whose origin a
	// signing host loads at.
	Home string
	// SignHTML, if set, is a lighter host of the site's signing scripts,
	// loaded at Home's origin before the full page is needed.
	SignHTML string
	// SignReadyJS tells, in a signing host, "ready", "wait", or "fallback"
	// to give up on the host for the full page.
	SignReadyJS string
	// FullReadyJS tells, in the full page, "ready" or "wait".
	FullReadyJS string
	// SignTimeout is how long the signing host may take before the full page
	// loads instead.
	SignTimeout time.Duration
	// UserAgentSuffix ends WebKit's own user agent.
	UserAgentSuffix string
	// Idle is how long the page stays unused before it is let go.
	Idle time.Duration
	// BlockMedia keeps the page from loading audio and video, as a live
	// room's page whose stream the app plays itself.
	BlockMedia bool
	// PreloadScript runs in each document before its own scripts.
	PreloadScript string
	// ReadyJS, the body of an async function, runs once the site's scripts
	// are up, before what is asked of the page; what it fails is left.
	ReadyJS string
}

// mediaRules block a page's audio and video, and live streams' pulls.
var mediaRules = sync.OnceValues(func() (*mygo.ContentRules, error) {
	return mygo.CompileContentRules("myvideo-no-media", `[
		{"trigger":{"url-filter":".*","resource-type":["media"]},"action":{"type":"block"}},
		{"trigger":{"url-filter":"^https?://pull-"},"action":{"type":"block"}}
	]`)
})

// Page is the hidden page. Its methods may be called from any goroutine
// but the window's main one, except View, Shown and SetShown, which are for
// that one.
type Page struct {
	win  *mygo.Window
	opts Options

	// On the main thread:
	v        *mygo.WebView
	signOnly bool        // the signing host, not the full page
	shown    bool        // laid out in a window, as for a login: not let go
	busy     int         // evaluations and loads still using it
	keep     func() bool // SetKeep's: while true, the page is not let go
	warming  bool        // Warm is making it
	idle     *time.Timer
	idleGen  int
	closed   bool

	mu sync.Mutex // orders Load against itself
}

// New is the page of opts, to make under win when first asked.
func New(win *mygo.Window, opts Options) *Page {
	if opts.Idle <= 0 {
		opts.Idle = 5 * time.Second
	}
	if opts.SignTimeout <= 0 {
		opts.SignTimeout = 6 * time.Second
	}
	p := &Page{win: win, opts: opts}
	win.OnClosed(func() {
		mygo.RunOnMain(func() {
			p.closed = true
			p.destroy()
		})
	})
	return p
}

// View is the page's view, to lay out in a window while it shows; nil when
// there is no page.
func (p *Page) View() *mygo.WebView { return p.v }

// SetShown says whether the window lays the page out: a page that shows is
// not let go.
func (p *Page) SetShown(shown bool) {
	p.shown = shown
	p.touch()
}

// pageOptions are the options the page is made with.
func (o Options) pageOptions() mygo.PageOptions {
	return mygo.PageOptions{UserAgentSuffix: o.UserAgentSuffix, PreloadScript: o.PreloadScript}
}

// Open goes to url, making the page if there is none; from the main thread.
func (p *Page) Open(url string) error {
	if p.closed {
		return errors.New("窗口已关闭")
	}
	defer p.touch()
	if p.v != nil {
		if url == "" {
			return nil
		}
		p.signOnly = false
		return p.v.Page().LoadURL(url)
	}
	po := p.opts.pageOptions()
	if p.opts.BlockMedia {
		rules, err := mediaRules()
		if err != nil {
			return err
		}
		po.ContentRules = []*mygo.ContentRules{rules}
	}
	v, err := p.win.NewWebView(mygo.WebViewOptions{URL: url, Page: po})
	if err != nil {
		return err
	}
	v.Page().SetAudioMuted(true)
	p.v, p.signOnly = v, false
	return nil
}

// OpenNow is Open from any goroutine.
func (p *Page) OpenNow(url string) error {
	var err error
	mygo.RunOnMain(func() { err = p.Open(url) })
	return err
}

// Destroy lets the page go; the next use makes it again.
func (p *Page) Destroy() { mygo.RunOnMain(p.destroy) }

func (p *Page) destroy() {
	if p.v != nil {
		p.v.Destroy()
		p.v = nil
	}
	p.signOnly = false
	p.touch()
}

// touch puts off letting the page go; on the main thread.
func (p *Page) touch() {
	p.idleGen++
	if p.idle != nil {
		p.idle.Stop()
		p.idle = nil
	}
	if p.v == nil || p.closed {
		return
	}
	gen := p.idleGen
	p.idle = time.AfterFunc(p.opts.Idle, func() {
		mygo.RunOnMain(func() {
			if gen != p.idleGen || p.v == nil {
				return
			}
			if p.kept() {
				p.touch()
				return
			}
			p.destroy()
		})
	})
}

// kept tells whether the page is not to be let go though idle: in use,
// shown, or kept by SetKeep's func.
func (p *Page) kept() bool {
	return p.busy > 0 || p.shown || p.keep != nil && p.keep()
}

// SetKeep has the page kept, idle, while keep says so, as a page that
// passed the site's check is needed by what shows: let go, the next read
// would make one anew that has not, and be held back again. On the main
// thread; keep is asked there.
func (p *Page) SetKeep(keep func() bool) { p.keep = keep }

// Warm makes the page before it is asked for, so that what goes through it
// takes a read rather than a page made anew first. On the main thread;
// cheap when there is a page.
func (p *Page) Warm() {
	if p.v != nil || p.closed || p.warming {
		return
	}
	p.warming = true
	go func() {
		defer mygo.RunOnMain(func() { p.warming = false })
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		p.ready(ctx)
	}()
}

// use pins the page until the returned func runs.
func (p *Page) use() func() {
	mygo.RunOnMain(func() { p.busy++; p.touch() })
	return func() { mygo.RunOnMain(func() { p.busy--; p.touch() }) }
}

// ready is the page once the site's scripts are up: the signing host if
// there is no page yet and Options has one, else the full page.
func (p *Page) ready(ctx context.Context) (*mygo.Page, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var pg *mygo.Page
	var err error
	var startedSign, wantFull bool
	mygo.RunOnMain(func() {
		if p.v == nil {
			if p.opts.SignHTML == "" {
				err = p.Open(p.opts.Home)
			} else if err = p.Open(""); err == nil {
				p.signOnly, startedSign = true, true
				p.v.Page().LoadHTML(p.opts.SignHTML, p.opts.Home)
			}
		}
		if err == nil {
			wantFull = !p.signOnly
			p.touch()
			pg = p.v.Page()
		}
	})
	if err != nil {
		return nil, err
	}
	full := func() {
		startedSign, wantFull = false, true
		mygo.RunOnMain(func() {
			if ctx.Err() == nil {
				_ = p.Open(p.opts.Home)
			}
		})
	}
	start := time.Now()
	for {
		check := p.opts.SignReadyJS
		if wantFull {
			check = p.opts.FullReadyJS
		}
		state, err := pg.EvalContext(ctx, check)
		if err == nil {
			switch state {
			case "ready":
				if p.opts.ReadyJS != "" {
					// Fails only with the document going, which what is asked next finds.
					_, _ = eval(ctx, pg, p.opts.ReadyJS)
				}
				return pg, nil
			case "fallback":
				if startedSign && ctx.Err() == nil {
					full()
				}
			}
		}
		if startedSign && time.Since(start) > p.opts.SignTimeout && ctx.Err() == nil {
			full()
		}
		poll := 150 * time.Millisecond
		if time.Since(start) < time.Second {
			poll = 60 * time.Millisecond
		}
		select {
		case <-ctx.Done():
			return nil, errors.New("网页没载入")
		case <-time.After(poll):
		}
	}
}

// Eval runs js, the body of an async function, once the site's scripts are
// up, and returns the JSON of what it returns.
func (p *Page) Eval(ctx context.Context, js string) ([]byte, error) {
	defer p.use()()
	pg, err := p.ready(ctx)
	if err != nil {
		return nil, err
	}
	return eval(ctx, pg, js)
}

// EvalNow is Eval in the full page as it is now, not waiting for it, as
// for reading a login's state; an error if there is no full page.
func (p *Page) EvalNow(ctx context.Context, js string) ([]byte, error) {
	defer p.use()()
	var pg *mygo.Page
	var err error
	mygo.RunOnMain(func() {
		switch {
		case p.v == nil:
			err = errors.New("网页没打开")
		case p.signOnly:
			err = errors.New("网页还是签名页")
		default:
			p.touch()
			pg = p.v.Page()
		}
	})
	if err != nil {
		return nil, err
	}
	return eval(ctx, pg, js)
}

func eval(ctx context.Context, pg *mygo.Page, js string) ([]byte, error) {
	v, err := pg.EvalContext(ctx, "return JSON.stringify(await (async () => {\n"+js+"\n})())")
	s, _ := v.(string)
	return []byte(s), err
}

// Load goes to url and waits for its scripts; shown lays it out meanwhile,
// for scripts that find things by their place.
func (p *Page) Load(ctx context.Context, url string, shown bool) error {
	defer p.use()()
	p.mu.Lock()
	defer p.mu.Unlock()
	var err error
	var there bool
	mygo.RunOnMain(func() {
		p.shown = shown
		if url != "" && p.v != nil && !p.signOnly {
			at, _, _ := strings.Cut(p.v.Page().URL(), "?") // the page may add a query of its own
			there = at == url
		}
		if !there {
			err = p.Open(url)
		}
	})
	if err != nil || url == "" || there {
		return err
	}
	select { // past the page before, still complete
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(500 * time.Millisecond):
	}
	_, err = p.ready(ctx)
	return err
}

// readMark is a cookie kept in WebKit's store for no site: a read that
// holds it is whole. WebKit answers a read with no cookies right after its
// network process restarts, which taken for the store loses the login.
var readMark = mygo.Cookie{Name: "myvideo_whole_read", Value: "1", Domain: "whole-read.myvideo.invalid", Path: "/"}

func isReadMark(k mygo.Cookie) bool { return k.Name == readMark.Name }

// Cookies are the default store's cookies of site and its subdomains, from
// a whole read.
func Cookies(site string) ([]mygo.Cookie, error) {
	s := mygo.DefaultSession()
	list := func() ([]mygo.Cookie, error) { return s.Cookies.List(mygo.CookieFilter{}) }
	all, err := list()
	if err == nil && runtime.GOOS == "darwin" && !slices.ContainsFunc(all, isReadMark) {
		if err = s.Cookies.Set(readMark); err == nil {
			if all, err = list(); err == nil && !slices.ContainsFunc(all, isReadMark) {
				err = errors.New("WebKit 的 cookie 没读全")
			}
		}
	}
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(k mygo.Cookie) bool {
		host := strings.TrimPrefix(k.Domain, ".")
		return host != site && !strings.HasSuffix(host, "."+site)
	}), nil
}

// ClearCookies deletes the default store's cookies of site.
func ClearCookies(site string) error {
	list, err := Cookies(site)
	if err != nil {
		return err
	}
	for _, k := range list {
		if e := mygo.DefaultSession().Cookies.Delete(k); e != nil {
			err = e
		}
	}
	return err
}
