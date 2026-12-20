package app

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"myvideo/internal/vod"
	"myvideo/internal/webpage"
)

// videoList is a list of videos read a page at a time by cursor.
type videoList struct {
	pager[vod.Video]
	fetch    func(ctx context.Context, cursor string) (vod.Page, error)
	next     string
	started  bool
	empty    int                  // pages in a row that brought nothing new
	ranked   bool                 // its covers carry their place, as a ranking's
	poster   bool                 // shown as upright posters, as a list of seasons
	portrait bool                 // shown as upright 9:16 covers, as Douyin's lists
	rows     ui.ListState         // where a list of rows (历史, 稍后再看) is scrolled
	roomsAt  map[string]time.Time // when each room on air it holds was read
}

// roomStale is how long a room on air read with a page may wait to be
// gone to: older, the streamer has likely gone off air meanwhile.
const roomStale = 5 * time.Minute

// dropStaleRooms lets go of the rooms after the i-th item read longer
// than roomStale before now, as after a long pause on one video, so that
// swiping on finds none gone off air (those near enough are read as gone
// to, and skipped if off air: swipelive.go).
func (l *videoList) dropStaleRooms(i int, now time.Time) {
	if i < 0 || i >= len(l.items) {
		return
	}
	kept := l.items[:i+1]
	for _, v := range l.items[i+1:] {
		if at, ok := l.roomsAt[v.ID]; ok && now.Sub(at) > roomStale {
			delete(l.roomsAt, v.ID) // stays in seen: the feed bringing it again does not add it
			continue
		}
		kept = append(kept, v)
	}
	l.items = kept
}

// maxEmptyPages is how many pages in a row may bring nothing new before a
// list ends (MyDouyin's maxEmptySkipBatches).
const maxEmptyPages = 3

func newVideoList(fetch func(ctx context.Context, cursor string) (vod.Page, error)) *videoList {
	l := &videoList{fetch: fetch}
	l.pager.reset()
	return l
}

func (l *videoList) more() bool { return !l.started || l.next != "" }

func (l *videoList) reset() {
	l.pager.reset()
	l.next, l.started, l.empty = "", false, 0
}

// load reads l's next page.
func (a *App) loadVideos(l *videoList) { loadVideosOn(a.win.Update, l) }

// loadVideosOn reads l's next page, then has update redraw the window
// that shows it: a video window of its own is not the browser's.
func loadVideosOn(update func(func()), l *videoList) {
	if !l.more() {
		return
	}
	cursor, next := l.next, ""
	l.pager.fetch(update, func(v vod.Video) string { return v.ID }, func(ctx context.Context) ([]vod.Video, error) {
		p, err := l.fetch(ctx, cursor)
		next = p.Next
		return p.Videos, err
	}, func(added int, err error) {
		l.started = true
		if err != nil {
			return // l.next stays the page that failed, to ask again
		}
		fresh := l.items[len(l.items)-added:]
		covers := make([]string, len(fresh))
		now := time.Now()
		for i, v := range fresh {
			covers[i] = v.Cover
			if v.LiveRoom != "" {
				if l.roomsAt == nil {
					l.roomsAt = map[string]time.Time{}
				}
				l.roomsAt[v.ID] = now
			}
		}
		preloadCovers(covers, len(l.items) > added)
		l.next = next
		// A page of only videos already shown, or of ads, as a recommend
		// feed often brings, is no end; three in a row would load forever.
		if added > 0 {
			l.empty = 0
		} else if l.empty++; l.empty >= maxEmptyPages {
			l.next = ""
		}
	})
}

// vodState is what the browser shows of one platform's videos.
type vodState struct {
	p          vod.Provider
	auth       vod.Auth      // nil for a platform without sign-in
	page       *webpage.Page // the platform's own page its sign-in and writes go through, if it has one
	feed       int
	feeds      map[string]*videoList
	query      string
	search     *videoList
	searched   string
	searches   map[string]*videoList   // what each query searched in this run found
	found      map[string]*searchFound // what each query found beyond its videos
	tab        searchTab               // 搜索's tab, where it has tabs (直播 is platform.liveSearch)
	filter     vod.SearchFilter        // 视频's sort and lengths
	author     *authorPage
	swipe      *swipePane // the Swipe feed's page, once shown
	swipeWin   *swipePane // the Swipe feed in a window of its own (刷视频窗口), while open
	coinsSpent float64    // coins given since the account was read, off its balance
	mine       *mineState // 我的's account page and shelves of folders
	aids       searchAids // 搜索's 热搜 and 联想
}

type authorPage struct {
	id      string
	profile *vod.Profile
	read    bool // profile is the platform's, not only what the video knew
	err     error
	videos  *videoList // newest first, the pinned atop

	// The page beside a video sorts them newest (0) or hottest (1) first:
	// hot is the platform's own list of the most played, when it has one;
	// else byLikes is videos ordered by likes, as of len(videos.items) of
	// them.
	sort     int
	sortOpen bool // the choice of the two is open
	hot      *videoList
	byLikes  []vod.Video
}

// hotList is the list of ap's videos for 最热, and whether the platform
// lists them so; nil without it.
func (ap *authorPage) hotList(p vod.Provider) *videoList {
	hl, ok := p.(vod.AuthorHotLister)
	if !ok {
		return nil
	}
	if ap.hot == nil {
		id := ap.id
		ap.hot = newVideoList(func(ctx context.Context, cursor string) (vod.Page, error) {
			return hl.AuthorHotVideos(ctx, id, cursor)
		})
	}
	return ap.hot
}

// likedFirst is ap's videos read so far, most liked first.
func (ap *authorPage) likedFirst() []vod.Video {
	items := ap.videos.items
	if len(ap.byLikes) != len(items) {
		ap.byLikes = slices.Clone(items)
		slices.SortStableFunc(ap.byLikes, func(a, b vod.Video) int { return cmp.Compare(b.Likes, a.Likes) })
	}
	return ap.byLikes
}

func (st *vodState) list(f vod.Feed) *videoList {
	l := st.feeds[f.ID]
	if l == nil {
		p, id := st.p, f.ID
		l = newVideoList(func(ctx context.Context, cursor string) (vod.Page, error) { return p.Feed(ctx, id, cursor) })
		l.ranked, l.poster, l.portrait = f.Ranked, f.Poster, f.Portrait
		st.feeds[f.ID] = l
	}
	return l
}

func (st *vodState) resetFeeds() {
	for _, l := range st.feeds {
		l.reset()
	}
	st.mine = nil
}

// showAuthor opens an uploader's page in the browser and brings it forward.
func (a *App) showAuthor(st *vodState, author vod.Author) {
	if author.ID == "" {
		return
	}
	st.author = newAuthorPage(st.p, author, a.update)
	for i, x := range a.vods {
		if x == st {
			a.selectVOD(i)
		}
	}
	if a.win != nil {
		a.win.Focus()
	}
}

// update runs f on the browser's thread and redraws it; with no browser
// (a test's), it goes to the test's post, or is dropped.
func (a *App) update(f func()) {
	if a.post != nil {
		a.post(f)
	} else if a.win != nil {
		a.win.Update(f)
	}
}

// newAuthorPage starts reading an uploader's profile; update redraws the
// window that shows it once it comes.
func newAuthorPage(p vod.Provider, author vod.Author, update func(func())) *authorPage {
	ap := &authorPage{id: author.ID, profile: &vod.Profile{Author: author}}
	ap.videos = newVideoList(func(ctx context.Context, cursor string) (vod.Page, error) {
		return p.AuthorVideos(ctx, author.ID, cursor)
	})
	go func() {
		pr, err := p.Profile(context.Background(), author.ID)
		update(func() {
			if err == nil {
				ap.profile, ap.read = &pr, true
			}
			ap.err = err
		})
	}()
	return ap
}

func (a *App) vodView(c *ui.Context, st *vodState) {
	if ap := st.author; ap != nil {
		a.authorView(c, st, ap)
		return
	}
	feeds := st.p.Feeds()
	if st.feed >= len(feeds) { // 搜索
		if p := a.platformFor(st.p.ID()); p != nil {
			a.searchPage(c, p)
		}
		return
	}
	f := feeds[st.feed]
	if f.NeedsLogin && st.auth != nil {
		if _, ok := st.auth.Account(); !ok {
			emptyState(c, "need-login", iconEmptyLogin, "登录"+st.p.Name()+"后才能看「"+f.Name+"」", func() {
				if iconPill(c.Key("login-"+f.ID), iconQR, "扫码登录", true).Clicked() {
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
	if a.mineFeedView(c, st, f) {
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
	if a.openLink(q) { // a video's or a room's link, of any platform
		return
	}
	if p := a.platformFor(st.p.ID()); p != nil {
		a.searchNow(p, false, q)
	}
}

func (a *App) videoGrid(c *ui.Context, st *vodState, l *videoList) {
	t := c.Theme()
	min, rowH := float32(cardMin), cardRowHeight(c, videoText)
	switch {
	case l.poster:
		min, rowH = posterMin, gridRowHeight(c, posterMin, 4.0/3, posterText)
	case l.portrait:
		min, rowH = portraitMin, gridRowHeight(c, portraitMin, 16.0/9, portraitText)
	}
	if len(l.items) == 0 && l.err == nil && (l.loading || l.more()) {
		a.loadVideos(l)
		if l.portrait {
			portraitSkeleton(c, fmt.Sprintf("vskel-%p", l), rowH)
		} else if l.poster {
			posterSkeleton(c, fmt.Sprintf("vskel-%p", l), rowH)
		} else {
			skeletonGrid(c, fmt.Sprintf("vskel-%p", l), videoText)
		}
		return
	}
	if len(l.items) == 0 {
		key := fmt.Sprintf("vempty-%p", l)
		switch {
		case l.err != nil:
			msg := humanErr(l.err)
			emptyState(c, key, iconEmptyError, msg, func() {
				a.retryButton(c, st, "vempty", l.err, func() {
					if l.next != "" {
						l.err = nil // the page that failed, again
					} else {
						l.reset()
					}
				}, "重试")
			})
		case l.more():
			a.loadVideos(l)
			ui.Column(c.Key(key)).Grow(1).Center().Children(func() { ui.Spinner(c) })
		default:
			emptyState(c, key, iconEmptyVideo, "这里还没有视频")
		}
		return
	}
	n := len(l.items)
	if l.more() || l.err != nil {
		n++
	}
	l.grid.Key = func(i int) any {
		if i < len(l.items) {
			return l.items[i].ID
		}
		return "tail"
	}
	cardGrid(c, func() ui.Element {
		return ui.GridView(c.Key(fmt.Sprintf("vgrid-%p", l)), &l.grid, n, gridMin(c, min), rowH, func(i int) {
			if i >= len(l.items) {
				ui.Column(c).Grow(1).Center().Children(func() {
					if l.err != nil {
						ui.Text(c, humanErr(l.err)).FontSize(12).TextColor(t.TextMuted).MaxLines(2)
						a.retryButton(c, st, "vmore", l.err, func() { l.err = nil }, "加载失败，重试")
						return
					}
					a.loadVideos(l)
					ui.Spinner(c)
				})
				return
			}
			switch {
			case l.portrait:
				a.portraitCard(c, st, l, l.items[i])
			case l.poster:
				a.posterCard(c, st, l, l.items[i])
			case l.ranked:
				a.videoCard(c, st, l, l.items[i], i+1)
			default:
				a.videoCard(c, st, l, l.items[i], 0)
			}
		})
	})
}

// videoCard is a video's 16:9 cover, its counts and length over a shade
// at its foot, then its title and byline; rank, if not 0, is its place.
func (a *App) videoCard(c *ui.Context, st *vodState, l *videoList, v vod.Video, rank int) {
	t := c.Theme()
	card, hovered := coverCard(c, v.Title)
	a.playOnClick(card, func() { a.openVideo(st, l, v) }).Children(func() {
		ui.Box(c).AspectRatio(16.0 / 9).Radius(6).Clip().Background(t.Surface).MarginBottom(6).Children(func() {
			cover(c, v.Cover, hovered)
			if v.Views > 0 || v.Danmaku > 0 || v.Duration > 0 {
				coverShade(c)
				ui.Row(c).Absolute().Left(8).Right(8).Bottom(6).Gap(10).AlignItems(ui.Center).IgnoreInput(true).Children(func() {
					if v.Views > 0 {
						coverStat(c, iconViews, v.Views)
					}
					if v.Danmaku > 0 {
						coverStat(c, iconDanmaku, v.Danmaku)
					}
					ui.Box(c).Grow(1)
					if v.Duration > 0 {
						coverText(c, clock(v.Duration))
					}
				})
			}
			if rank > 0 {
				rankBadge(c, rank).Absolute().Left(6).Top(6)
			}
			coverPlay(c, hovered)
		})
		// The title keeps two lines' room, so the bylines of a row line up
		// whether a title takes one line or two.
		const titleSize, titleLead = 14, 1.4
		ui.Text(c, v.Title).FontSize(titleSize).LineHeight(titleLead).MinHeight(2 * titleSize * titleLead).
			FontWeight(700).MaxLines(2).Ellipsis("…")
		by := v.Author.Name
		if by == "" { // a season: its score and episodes
			by = v.Reason
			if v.Score != "" {
				by = strings.TrimSpace(v.Score + "分 " + by)
			}
		}
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			if v.Author.Name != "" && st.p.ID() == "bilibili" {
				upTag(c)
			}
			ui.Text(c, by).FontSize(12).TextColor(t.TextMuted).Grow(1).Shrink(1).SingleLine().Ellipsis("…")
			if when := published(v); when != "" {
				ui.Text(c, when).FontSize(12).TextColor(t.TextMuted).Shrink(0).SingleLine()
			}
		})
	})
}

// posterCard is a season's upright poster, its rating at its foot and
// the platform's word on it (独家, 会员…) in its corner, then its title
// and episodes.
func (a *App) posterCard(c *ui.Context, st *vodState, l *videoList, v vod.Video) {
	t := c.Theme()
	card, hovered := coverCard(c, v.Title)
	a.playOnClick(card, func() { a.openVideo(st, l, v) }).Children(func() {
		ui.Box(c).AspectRatio(3.0 / 4).Radius(6).Clip().Background(t.Surface).MarginBottom(6).Children(func() {
			cover(c, v.Cover, hovered)
			if v.Score != "" {
				coverShade(c)
				ui.Row(c).Absolute().Right(8).Bottom(6).AlignItems(ui.End).Gap(1).IgnoreInput(true).Children(func() {
					ui.Text(c, v.Score).FontSize(18).FontWeight(700).FontFeatures("tnum").TextColor(colOnMedia).SingleLine()
					ui.Text(c, "分").FontSize(11).FontWeight(700).TextColor(colOnMedia).MarginBottom(2).SingleLine()
				})
			}
			if v.PubText != "" {
				mediaTag(c, v.PubText).Absolute().Right(6).Top(6)
			}
			coverPlay(c, hovered)
		})
		ui.Text(c, v.Title).FontSize(14).FontWeight(700).SingleLine().Ellipsis("…")
		ui.Text(c, v.Reason).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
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
	ui.Column(c).Padding(4, 24, 16-cardPadTop).Gap(12).Children(func() {
		ui.Row(c).Children(func() {
			if backPill(c.Key("author-back"), "返回").Clicked() {
				st.author = nil
			}
		})
		authorBanner(c, ap)
	})
	a.videoGrid(c, st, ap.videos)
}

// authorBanner is the head of an uploader's page, after their space on
// Bilibili: their top photo across (or their avatar blurred, when they
// have none), shaded at its foot under their avatar, name, level and
// counts.
func authorBanner(c *ui.Context, ap *authorPage) {
	t := c.Theme()
	pr := ap.profile
	ui.Box(c).Height(164).Radius(12).Clip().Background(t.Surface).Children(func() {
		switch {
		case pr.Banner != "":
			netPic(c, pr.Banner, netimage.Options{MaxSide: 1600}).Fill().IgnoreInput(true)
		case pr.Avatar != "":
			netPic(c, pr.Avatar, netimage.Options{MaxSide: 192}).Absolute().Top(-80).Left(-80).Right(-80).Bottom(-80).
				Blur(56).Opacity(0.55).IgnoreInput(true)
		}
		ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).IgnoreInput(true).
			LinearGradient(ui.LinearGradient{From: ui.RGBA(0, 0, 0, 0.05), To: ui.RGBA(0, 0, 0, 0.72), Angle: 180, Start: 0.15, End: 1})
		ui.Row(c).Absolute().Left(20).Right(24).Bottom(18).Gap(16).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(76, 76).Radius(38).Shrink(0).Clip().Background(t.SurfaceHover).Border(2, ui.RGBA(255, 255, 255, 0.85)).Children(func() {
				if pr.Avatar != "" {
					avatarImage(c, pr.Avatar, 76)
				}
			})
			ui.Column(c).Grow(1).Shrink(1).Gap(4).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					pageTitle(c, pr.Name).TextColor(colOnMedia).Shrink(1)
					if pr.Level > 0 {
						ui.Text(c, fmt.Sprintf("LV%d", pr.Level)).FontSize(10).FontWeight(700).FontFeatures("tnum").TextColor(colOnMedia).
							Padding(1, 5).Radius(4).Border(1, colOnMediaMuted).Shrink(0).SingleLine()
					}
				})
				if pr.Official != "" {
					ui.Text(c, pr.Official).FontSize(12).TextColor(colOnMedia).SingleLine().Ellipsis("…")
				}
				note := pr.Sign
				if ap.err != nil {
					note = humanErr(ap.err)
				}
				if note != "" {
					ui.Text(c, note).FontSize(12).TextColor(colOnMediaMuted).SingleLine().Ellipsis("…")
				}
			})
			if ap.err == nil {
				ui.Row(c).Gap(24).Shrink(0).Children(func() {
					for _, s := range []struct {
						label string
						n     int64
					}{{"粉丝", pr.Fans}, {"关注", pr.Following}, {"获赞", pr.Likes}, {"视频", pr.Videos}} {
						ui.Column(c).AlignItems(ui.Center).Gap(2).Children(func() {
							ui.Text(c, count(s.n)).FontSize(16).FontWeight(700).FontFeatures("tnum").TextColor(colOnMedia).SingleLine()
							ui.Text(c, s.label).FontSize(12).TextColor(colOnMediaMuted).SingleLine()
						})
					}
				})
			}
		})
	})
}
