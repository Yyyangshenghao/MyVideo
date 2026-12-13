package app

// Links pasted to open: a live room's (虎牙, B 站直播, 抖音直播), a video's
// (B 站 BV / ss, 抖音), and the share short links that point at them
// (b23.tv, v.douyin.com), whichever platform the window shows.

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"myvideo/internal/site"
	"myvideo/internal/vod"
)

// linkTarget is what a link opens: a live room, or a video.
type linkTarget struct {
	live  site.Site
	room  string
	vod   *vodState
	video string
}

// liveLinks are the live rooms' links, by site id.
var liveLinks = []struct {
	site string
	re   *regexp.Regexp
}{
	{"bilibili", regexp.MustCompile(`live\.bilibili\.com/(?:h5/|blanc/)?(\d+)`)},
	{"douyin", regexp.MustCompile(`live\.douyin\.com/(\d+)`)},
	{"huya", regexp.MustCompile(`(?:^|[/.])huya\.com/([A-Za-z0-9_]+)(?:[/?#]|$)`)},
}

// huyaPaths are huya.com's own pages, not rooms.
var huyaPaths = map[string]bool{"g": true, "l": true, "video": true, "cache": true, "m": true, "e": true, "myfollow": true, "search": true}

// shortLink is a share short link, which redirects to the page it is for.
var shortLink = regexp.MustCompile(`https?://(?:v\.douyin\.com|b23\.tv)/[\w-]+/?`)

// resolveLink is what text opens without asking the network: a live
// room's link, or a video a platform's LinkResolver reads (the platform
// showing first).
func (a *App) resolveLink(text string) (linkTarget, bool) {
	s := strings.TrimSpace(text)
	if s == "" {
		return linkTarget{}, false
	}
	for _, l := range liveLinks {
		m := l.re.FindStringSubmatch(s)
		if m == nil || l.site == "huya" && huyaPaths[strings.ToLower(m[1])] {
			continue
		}
		if p := a.platformFor(l.site); p != nil && p.live != nil {
			return linkTarget{live: p.live, room: m[1]}, true
		}
	}
	vods := append([]*vodState(nil), a.vods...)
	if a.cur != nil && a.cur.vod != nil { // the platform showing reads it first
		for i, st := range vods {
			if st == a.cur.vod {
				vods[0], vods[i] = vods[i], vods[0]
			}
		}
	}
	for _, st := range vods {
		if r, ok := st.p.(vod.LinkResolver); ok {
			if id, ok := r.Resolve(s); ok {
				return linkTarget{vod: st, video: id}, true
			}
		}
	}
	return linkTarget{}, false
}

// followLink is what text opens, following a share short link in it to
// where it points first.
func (a *App) followLink(ctx context.Context, text string) (linkTarget, bool, error) {
	if t, ok := a.resolveLink(text); ok {
		return t, true, nil
	}
	short := shortLink.FindString(text)
	if short == "" {
		return linkTarget{}, false, nil
	}
	to, err := followRedirects(ctx, short)
	if err != nil {
		return linkTarget{}, false, err
	}
	t, ok := a.resolveLink(to)
	return t, ok, nil
}

// redirects is a client that hands back each redirect rather than follow it.
var redirects = &http.Client{
	Timeout:       10 * time.Second,
	Transport:     site.HTTP.Transport,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// followRedirects is where rawURL's redirects end, not loading the page at
// their end.
func followRedirects(ctx context.Context, rawURL string) (string, error) {
	u := rawURL
	for range 5 {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return "", err
		}
		req.Header.Set("User-Agent", site.UserAgent)
		resp, err := redirects.Do(req)
		if err != nil {
			return "", err
		}
		resp.Body.Close()
		loc := resp.Header.Get("Location")
		if resp.StatusCode < 300 || resp.StatusCode >= 400 || loc == "" {
			return u, nil
		}
		next, err := url.Parse(loc)
		if err != nil {
			return "", err
		}
		u = resp.Request.URL.ResolveReference(next).String()
	}
	return u, nil
}

// open opens t: its room, or its video.
func (a *App) open(t linkTarget) {
	switch {
	case t.live != nil:
		a.wake(a.platformFor(t.live.ID()))
		a.openRoom(t.live, site.Room{ID: t.room, Title: t.room, User: t.room})
	case t.vod != nil:
		a.wake(a.platformFor(t.vod.p.ID())) // Douyin reads through its page
		a.openVideo(t.vod, nil, vod.Video{ID: t.video, Title: "正在打开…"})
	}
}

// openLink opens what text links to, reporting whether it is a link at
// all; a short link is followed off the main thread, and what it ends at
// opened then.
func (a *App) openLink(text string) bool {
	if t, ok := a.resolveLink(text); ok {
		a.open(t)
		return true
	}
	if !shortLink.MatchString(text) {
		return false
	}
	a.toast("正在打开链接…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		t, ok, err := a.followLink(ctx, text)
		a.win.Update(func() {
			switch {
			case err != nil:
				a.toast("链接打不开：" + humanErr(err))
			case !ok:
				a.toast("这个链接不是能播放的视频或直播间")
			default:
				a.toast("")
				a.open(t)
			}
		})
	}()
	return true
}

// openWebLink opens a link clicked in some words: in the app when it plays
// what the link is to, else in the system's browser.
func (a *App) openWebLink(u string) {
	if t, ok := a.resolveLink(u); ok {
		a.open(t)
		return
	}
	if !shortLink.MatchString(u) {
		openExternal(u)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		t, ok, err := a.followLink(ctx, u)
		a.win.Update(func() {
			if err == nil && ok {
				a.open(t)
			} else {
				openExternal(u)
			}
		})
	}()
}

// openExternal opens u in the system's browser; a test's own.
var openExternal = func(u string) { _ = mygo.Shell.OpenExternal(u) }

// openClipboardLink opens the link on the clipboard (⌘L).
func (a *App) openClipboardLink() {
	text := strings.TrimSpace(mygo.Clipboard.ReadText())
	if text == "" || !a.openLink(text) {
		a.toast("剪贴板里没有能打开的视频或直播间链接")
	}
}
