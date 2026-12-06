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
	grid    ui.GridState
}

func newVideoList(fetch func(ctx context.Context, cursor string) (vod.Page, error)) *videoList {
	return &videoList{fetch: fetch, seen: map[string]bool{}}
}

func (l *videoList) more() bool { return !l.started || l.next != "" }

func (l *videoList) reset() {
	l.gen++
	l.videos, l.seen, l.next, l.started, l.loading, l.err = nil, map[string]bool{}, "", false, false, nil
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
			if added == 0 {
				l.next = "" // a page of only videos already shown would load forever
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
	t := c.Theme()
	if ap := st.author; ap != nil {
		a.authorView(c, st, ap)
		return
	}
	feeds := st.p.Feeds()
	ui.Row(c).Padding(10, 12).Gap(10).AlignItems(ui.Center).Children(func() {
		names := make([]string, len(feeds)+1)
		for i, f := range feeds {
			names[i] = f.Name
		}
		names[len(feeds)] = "搜索"
		ui.Segmented(c.Key("feed-"+st.p.ID()), &st.feed, names...).Label("列表")
		ui.Spacer(c)
		a.accountButton(c, st)
	})
	if st.feed >= len(feeds) {
		ui.Row(c).Padding(0, 12, 10).Gap(8).AlignItems(ui.Center).Children(func() {
			if ui.SearchField(c.Key("vq-"+st.p.ID()), &st.query).Placeholder("搜索" + st.p.Name() + "视频、番剧，或粘贴链接").Width(360).Submitted() {
				a.submitSearch(st)
			}
		})
		if st.search == nil {
			ui.Column(c).Grow(1).Center().Children(func() {
				ui.Text(c, "输入关键词后按回车搜索；粘贴视频或番剧链接直接打开").TextColor(t.TextMuted)
			})
			return
		}
		a.videoGrid(c, st, st.search)
		return
	}
	f := feeds[st.feed]
	if f.NeedsLogin && st.auth != nil {
		if _, ok := st.auth.Account(); !ok {
			ui.Column(c.Key("need-login")).Grow(1).Center().Gap(10).Children(func() {
				ui.Text(c, f.Name+"需要登录").TextColor(t.TextMuted)
				if ui.PrimaryButton(c.Key("login-"+f.ID), "扫码登录").Clicked() {
					a.openLogin(st)
				}
			})
			return
		}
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
}

func (a *App) accountButton(c *ui.Context, st *vodState) {
	if st.auth == nil {
		return
	}
	acct, ok := st.auth.Account()
	if !ok {
		if ui.Button(c.Key("login-"+st.p.ID()), "登录"+st.p.Name()).Clicked() {
			a.openLogin(st)
		}
		return
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if acct.Avatar != "" {
			netimage.Image(c, acct.Avatar, netimage.Options{MaxSide: 64}).Size(24, 24).Radius(12)
		}
		ui.Text(c, acct.Name).FontSize(13)
		if ui.Button(c.Key("logout-"+st.p.ID()), "退出").Clicked() {
			a.logout(st.auth)
		}
	})
}

func (a *App) videoGrid(c *ui.Context, st *vodState, l *videoList) {
	t := c.Theme()
	if len(l.videos) == 0 {
		ui.Column(c.Key(fmt.Sprintf("vempty-%p", l))).Grow(1).Center().Gap(10).Children(func() {
			switch {
			case l.err != nil:
				msg := l.err.Error()
				if errors.Is(l.err, vod.ErrLoginRequired) {
					msg = "需要登录"
				}
				ui.Text(c, msg).TextColor(t.TextMuted).MaxLines(3)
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
				ui.Text(c, "没有视频").TextColor(t.TextMuted)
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
	ui.GridView(c.Key(fmt.Sprintf("vgrid-%p", l)), &l.grid, n, 240, 230, func(i int) {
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
	}).Grow(1).Padding(12).Gap(12)
}

func (a *App) videoCard(c *ui.Context, st *vodState, l *videoList, v vod.Video) {
	t := c.Theme()
	card := ui.Column(c).Grow(1).Gap(5).Padding(6).Radius(10).Cursor(ui.CursorPointer).Label(v.Title)
	if card.Hovered() {
		card.Background(t.SurfaceHover)
	}
	card.OnClick(func() { a.openVideo(st, l, v) }).Children(func() {
		ui.Box(c).AspectRatio(16.0 / 9).Radius(8).Children(func() {
			netimage.Image(c, v.Cover, netimage.Options{MaxSide: 480}).Fill().Radius(8)
			if v.Duration > 0 {
				badge(c, clock(v.Duration)).Absolute().Right(6).Bottom(6)
			}
			if v.Views > 0 {
				badge(c, "▶ "+count(v.Views)).Absolute().Left(6).Bottom(6)
			}
		})
		ui.Text(c, v.Title).MaxLines(2).Ellipsis("…")
		meta := v.Author.Name
		if meta == "" {
			meta = v.Reason // a season: its score and episodes
		}
		if when := published(v); when != "" {
			meta += " · " + when
		}
		ui.Text(c, meta).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
	})
}

func badge(c *ui.Context, s string) ui.Element {
	return ui.Text(c, s).FontSize(11).TextColor(ui.RGB(255, 255, 255)).Padding(2, 6).Radius(4).Background(ui.RGBA(0, 0, 0, 0.6))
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
	ui.Row(c).Padding(12).Gap(12).AlignItems(ui.Center).Children(func() {
		if ui.Button(c.Key("author-back"), "‹ 返回").Clicked() {
			st.author = nil
		}
		if pr.Avatar != "" {
			netimage.Image(c, pr.Avatar, netimage.Options{MaxSide: 128}).Size(48, 48).Radius(24)
		}
		ui.Column(c).Grow(1).Shrink(1).Gap(3).Children(func() {
			ui.Text(c, pr.Name).Bold().FontSize(16)
			info := fmt.Sprintf("粉丝 %s · 关注 %s · 获赞 %s · 视频 %d", count(pr.Fans), count(pr.Following), count(pr.Likes), pr.Videos)
			if ap.err != nil {
				info = ap.err.Error()
			}
			ui.Text(c, info).FontSize(12).TextColor(t.TextMuted)
			if pr.Sign != "" {
				ui.Text(c, pr.Sign).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
			}
		})
	})
	ui.Divider(c)
	a.videoGrid(c, st, ap.videos)
}
