package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"myvideo/internal/vod"
	"myvideo/internal/webpage"
)

// videoList is a list of videos read a page at a time by cursor.
type videoList struct {
	fetch   func(ctx context.Context, cursor string) (vod.Page, error)
	videos  []vod.Video
	seen    map[string]bool
	next    string
	started bool
	loading bool
	err     error
	gen     int
	empty   int // pages in a row that brought nothing new
	grid    ui.GridState
}

// maxEmptyPages is how many pages in a row may bring nothing new before a
// list ends (MyDouyin's maxEmptySkipBatches).
const maxEmptyPages = 3

func newVideoList(fetch func(ctx context.Context, cursor string) (vod.Page, error)) *videoList {
	return &videoList{fetch: fetch, seen: map[string]bool{}}
}

func (l *videoList) more() bool { return !l.started || l.next != "" }

func (l *videoList) reset() {
	l.gen++
	l.videos, l.seen, l.next, l.started, l.loading, l.err, l.empty = nil, map[string]bool{}, "", false, false, nil, 0
}

// load reads l's next page.
func (a *App) loadVideos(l *videoList) {
	if l.loading || !l.more() {
		return
	}
	l.loading, l.err = true, nil
	gen, cursor := l.gen, l.next
	go func() {
		p, err := l.fetch(context.Background(), cursor)
		a.win.Update(func() {
			if gen != l.gen {
				return
			}
			l.loading, l.started = false, true
			if err != nil {
				l.err = err // l.next stays the page that failed, to ask again
				return
			}
			added := 0
			for _, v := range p.Videos {
				if v.ID == "" || l.seen[v.ID] {
					continue
				}
				l.seen[v.ID] = true
				l.videos = append(l.videos, v)
				added++
			}
			l.next = p.Next
			// A page of only videos already shown, or of ads, as a recommend
			// feed often brings, is no end; three in a row would load forever.
			if added > 0 {
				l.empty = 0
			} else if l.empty++; l.empty >= maxEmptyPages {
				l.next = ""
			}
		})
	}()
}

// vodState is what the browser shows of one platform's videos.
type vodState struct {
	p        vod.Provider
	auth     vod.Auth      // nil for a platform without sign-in
	page     *webpage.Page // the platform's own page its sign-in and writes go through, if it has one
	feed     int
	feeds    map[string]*videoList
	query    string
	search   *videoList
	searched string
	author   *authorPage
	swipe    *swipePane // the Swipe feed's page, once shown
}

type authorPage struct {
	id      string
	profile *vod.Profile
	err     error
	videos  *videoList
}

func (st *vodState) list(f vod.Feed) *videoList {
	l := st.feeds[f.ID]
	if l == nil {
		p, id := st.p, f.ID
		l = newVideoList(func(ctx context.Context, cursor string) (vod.Page, error) { return p.Feed(ctx, id, cursor) })
		st.feeds[f.ID] = l
	}
	return l
}

func (st *vodState) resetFeeds() {
	for _, l := range st.feeds {
		l.reset()
	}
}

// showAuthor opens an uploader's page in the browser and brings it forward.
func (a *App) showAuthor(st *vodState, author vod.Author) {
	if author.ID == "" {
		return
	}
	p := st.p
	ap := &authorPage{id: author.ID, profile: &vod.Profile{Author: author}}
	ap.videos = newVideoList(func(ctx context.Context, cursor string) (vod.Page, error) {
		return p.AuthorVideos(ctx, author.ID, cursor)
	})
	st.author = ap
	for i, x := range a.vods {
		if x == st {
			a.selectVOD(i)
		}
	}
	a.win.Focus()
	go func() {
		pr, err := p.Profile(context.Background(), author.ID)
		a.win.Update(func() {
			if err == nil {
				ap.profile = &pr
			}
			ap.err = err
		})
	}()
}

func (a *App) vodView(c *ui.Context, st *vodState) {
	if ap := st.author; ap != nil {
		a.authorView(c, st, ap)
		return
	}
	feeds := st.p.Feeds()
	if st.feed >= len(feeds) { // what the search in the title bar found
		if st.search == nil {
			ui.Column(c).Grow(1).Center().Children(func() {
				emptyNote(c, "在右上角输入关键词后按回车搜索；粘贴视频或番剧链接会直接打开")
			})
			return
		}
		ui.Row(c).Padding(0, 24, 16-cardPadTop).Gap(16).AlignItems(ui.Center).Children(func() {
			pageTitle(c, "搜索“"+st.searched+"”").Shrink(1)
			if clearSearch(c, "clear-vod").Clicked() {
				a.cur.closeSearch()
			}
		})
		a.videoGrid(c, st, st.search)
		return
	}
	f := feeds[st.feed]
	if f.NeedsLogin && st.auth != nil {
		if _, ok := st.auth.Account(); !ok {
			ui.Column(c.Key("need-login")).Grow(1).Center().Gap(10).Children(func() {
				emptyNote(c, "登录"+st.p.Name()+"后才能看「"+f.Name+"」")
				if pill(ui.PrimaryButton(c.Key("login-"+f.ID), "扫码登录")).Clicked() {
					a.openLogin(st)
				}
			})
			return
		}
	}
	if f.Swipe {
		a.swipeView(c, st, st.list(f))
		return
	}
	a.videoGrid(c, st, st.list(f))
}

// submitSearch searches, or opens a pasted BV id or video link.
func (a *App) submitSearch(st *vodState) {
	q := strings.TrimSpace(st.query)
	if q == "" {
		return
	}
	if r, ok := st.p.(vod.LinkResolver); ok {
		if id, ok := r.Resolve(q); ok {
			a.openVideo(st, nil, vod.Video{ID: id, Title: q})
			return
		}
	}
	p := st.p
	st.searched = q
	st.search = newVideoList(func(ctx context.Context, cursor string) (vod.Page, error) { return p.Search(ctx, q, cursor) })
	st.feed = len(p.Feeds()) // the results take the place of the feeds
}

func (a *App) videoGrid(c *ui.Context, st *vodState, l *videoList) {
	t := c.Theme()
	if len(l.videos) == 0 && l.err == nil && (l.loading || l.more()) {
		a.loadVideos(l)
		skeletonGrid(c, fmt.Sprintf("vskel-%p", l), videoText)
		return
	}
	if len(l.videos) == 0 {
		ui.Column(c.Key(fmt.Sprintf("vempty-%p", l))).Grow(1).Center().Gap(10).Children(func() {
			switch {
			case l.err != nil:
				msg := l.err.Error()
				if errors.Is(l.err, vod.ErrLoginRequired) {
					msg = "需要登录"
				}
				emptyNote(c, msg).MaxLines(3)
				a.retryButton(c, st, "vempty", l.err, func() {
					if l.next != "" {
						l.err = nil // the page that failed, again
					} else {
						l.reset()
					}
				}, "重试")
			case l.more():
				a.loadVideos(l)
				ui.Spinner(c)
			default:
				emptyNote(c, "这里还没有视频")
			}
		})
		return
	}
	n := len(l.videos)
	if l.more() || l.err != nil {
		n++
	}
	l.grid.Key = func(i int) any {
		if i < len(l.videos) {
			return l.videos[i].ID
		}
		return "tail"
	}
	cardGrid(c, ui.GridView(c.Key(fmt.Sprintf("vgrid-%p", l)), &l.grid, n, cardMin, cardRowHeight(c, videoText), func(i int) {
		if i >= len(l.videos) {
			ui.Column(c).Grow(1).Center().Children(func() {
				if l.err != nil {
					ui.Text(c, l.err.Error()).FontSize(12).TextColor(t.TextMuted).MaxLines(2)
					a.retryButton(c, st, "vmore", l.err, func() { l.err = nil }, "加载失败，重试")
					return
				}
				a.loadVideos(l)
				ui.Spinner(c)
			})
			return
		}
		a.videoCard(c, st, l, l.videos[i])
	}))
}

func (a *App) videoCard(c *ui.Context, st *vodState, l *videoList, v vod.Video) {
	t := c.Theme()
	card := ui.Column(c).Grow(1).Gap(4).Padding(8).Radius(8).Cursor(ui.CursorPointer).Label(v.Title)
	hovered := card.Hovered()
	if hovered {
		card.Background(t.SurfaceHover)
	}
	card.OnClick(func() { a.openVideo(st, l, v) }).Children(func() {
		ui.Box(c).AspectRatio(16.0 / 9).Radius(6).Clip().Background(t.Surface).MarginBottom(6).Children(func() {
			cover(c, v.Cover, hovered)
			coverPlay(c, hovered)
			if v.Duration > 0 {
				badge(c, clock(v.Duration)).Absolute().Right(6).Bottom(6)
			}
			if v.Views > 0 {
				badge(c, "▶ "+count(v.Views)).Absolute().Left(6).Bottom(6)
			}
		})
		ui.Text(c, v.Title).FontSize(14).FontWeight(700).MaxLines(2).Ellipsis("…")
		by := v.Author.Name
		if by == "" {
			by = v.Reason // a season: its score and episodes
		}
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, by).FontSize(12).TextColor(t.TextMuted).Grow(1).Shrink(1).SingleLine().Ellipsis("…")
			if when := published(v); when != "" {
				ui.Text(c, when).FontSize(12).TextColor(t.TextMuted).Shrink(0).SingleLine()
			}
		})
	})
}

func published(v vod.Video) string {
	if v.Published.IsZero() {
		return v.PubText
	}
	d := time.Since(v.Published)
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%d分钟前", max(1, int(d.Minutes())))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d小时前", int(d.Hours()))
	case v.Published.Year() == time.Now().Year():
		return v.Published.Format("1-2")
	}
	return v.Published.Format("2006-1-2")
}

// clock is a duration as 1:02:03 or 2:03.
func clock(d time.Duration) string {
	s := int(d.Round(time.Second) / time.Second)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func (a *App) authorView(c *ui.Context, st *vodState, ap *authorPage) {
	t := c.Theme()
	pr := ap.profile
	ui.Row(c).Padding(4, 24, 20-cardPadTop).Gap(16).AlignItems(ui.Center).Children(func() {
		if backPill(c.Key("author-back"), "返回").Clicked() {
			st.author = nil
		}
		if pr.Avatar != "" {
			netimage.Image(c, pr.Avatar, netimage.Options{MaxSide: 192}).Size(72, 72).Radius(36)
		}
		ui.Column(c).Grow(1).Shrink(1).Gap(4).Children(func() {
			pageTitle(c, pr.Name)
			info := fmt.Sprintf("粉丝 %s　关注 %s　获赞 %s　视频 %d", count(pr.Fans), count(pr.Following), count(pr.Likes), pr.Videos)
			if ap.err != nil {
				info = ap.err.Error()
			}
			ui.Text(c, info).FontSize(12).TextColor(t.TextMuted)
			if pr.Sign != "" {
				ui.Text(c, pr.Sign).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
			}
		})
	})
	a.videoGrid(c, st, ap.videos)
}
