package app

// The pages of 我的, each laid out as its platform's app lays it out:
// the account's head over them; 历史 in sections by day, each cover with
// how far it got; 稍后再看 as a numbered queue to work through and clear;
// 收藏 as a shelf of folders; Douyin's lists as upright covers.

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

var (
	iconLock  = svgIcon(`<rect x="5.5" y="10.5" width="13" height="9" rx="2"/><path d="M8.5 10.5V8a3.5 3.5 0 0 1 7 0v2.5"/>`)
	iconPosts = svgIcon(`<rect x="4" y="4" width="7" height="7" rx="1.5"/><rect x="13" y="4" width="7" height="7" rx="1.5"/><rect x="4" y="13" width="7" height="7" rx="1.5"/><rect x="13" y="13" width="7" height="7" rx="1.5"/>`)
)

const (
	portraitMin  = 168 // an upright 9:16 cover of Douyin's
	portraitText = 62  // its two lines of title and its byline
	queueRowH    = 112 // a row of 稍后再看
	queueCoverW  = 168
)

// mineState is what 我的 keeps of a platform besides its lists: the
// account's page, read once, and each feed's shelf of folders.
type mineState struct {
	as      string // the account the profile is of
	profile *vod.Profile
	loading bool
	shelves map[string]*shelfState
}

// shelfState is a feed's folders: the shelf, the folder open, and, for a
// feed with videos of its own too, which of the two shows.
type shelfState struct {
	folders []vod.Folder
	loaded  bool
	loading bool
	err     error
	gen     int
	open    *vod.Folder
	seg     int // FoldersToo: 0 the feed's videos, 1 the shelf
	grid    ui.GridState
}

func (st *vodState) mineOf() *mineState {
	if st.mine == nil {
		st.mine = &mineState{shelves: map[string]*shelfState{}}
	}
	return st.mine
}

func (st *vodState) shelf(feedID string) *shelfState {
	m := st.mineOf()
	sh := m.shelves[feedID]
	if sh == nil {
		sh = &shelfState{}
		m.shelves[feedID] = sh
	}
	return sh
}

// folderList is the videos of folder id of feed f.
func (st *vodState) folderList(f vod.Feed, id string) *videoList {
	key := "folder:" + f.ID + "/" + id
	l := st.feeds[key]
	if l == nil {
		fb, _ := st.p.(vod.FolderBrowser)
		feedID := f.ID
		l = newVideoList(func(ctx context.Context, cursor string) (vod.Page, error) {
			if fb == nil {
				return vod.Page{}, nil
			}
			return fb.FolderVideos(ctx, feedID, id, cursor)
		})
		l.portrait = f.Portrait
		st.feeds[key] = l
	}
	return l
}

// refreshFeed reads anew what the page of f shows: the folder open, the
// shelf or the list, from the top.
func (st *vodState) refreshFeed(f vod.Feed) {
	if f.Folders != vod.NoFolders {
		sh := st.shelf(f.ID)
		switch {
		case sh.open != nil:
			l := st.folderList(f, sh.open.ID)
			l.reset()
			l.grid = ui.GridState{}
			return
		case f.Folders == vod.FoldersOnly || sh.seg == 1:
			sh.gen++
			sh.folders, sh.loaded, sh.loading, sh.err = nil, false, false, nil
			sh.grid = ui.GridState{}
			return
		}
	}
	l := st.list(f)
	l.reset()
	l.grid, l.rows = ui.GridState{}, ui.ListState{}
	if f.Group == "我的" && st.mine != nil {
		st.mine.profile, st.mine.as = nil, "" // the counts too
	}
}

// mineFeedView is the page of a feed of 我的 laid out its own way, if it
// is one: it reports whether it showed it.
func (a *App) mineFeedView(c *ui.Context, st *vodState, f vod.Feed) bool {
	switch {
	case f.Folders != vod.NoFolders:
		fb, ok := st.p.(vod.FolderBrowser)
		if !ok {
			return false
		}
		a.folderPage(c, st, f, fb)
	case f.Timeline:
		a.timelineView(c, st, st.list(f))
	case f.Queue:
		a.queueView(c, st, f, st.list(f))
	default:
		return false
	}
	return true
}

// ---- the account's head ----

// mineGroup says whether group g of p's pages is the account's own (我的).
func (p *platform) mineGroup(g pageGroup) bool {
	if p.vod == nil {
		return false
	}
	feeds := p.vod.p.Feeds()
	for _, n := range g.pages {
		if n >= len(feeds) || !feeds[n].NeedsLogin {
			return false
		}
	}
	return len(g.pages) > 0
}

// mineHeader is the account over the pages of 我的: its avatar, name,
// level and 大会员, signature, and its counts, as the apps' own 我的.
func (a *App) mineHeader(c *ui.Context, p *platform) {
	st := p.vod
	if st == nil || st.auth == nil {
		return
	}
	acct, ok := st.auth.Account()
	if !ok {
		return
	}
	m := st.mineOf()
	if acct.ID != "" && m.as != acct.ID && !m.loading {
		m.loading, m.as = true, acct.ID
		prov, id, update := st.p, acct.ID, a.win.Update
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			pr, err := prov.Profile(ctx, id)
			update(func() {
				m.loading = false
				if m.as != id {
					return
				}
				if err == nil {
					m.profile = &pr
				}
			})
		}()
	}
	pr := m.profile
	if pr != nil && pr.ID != "" && pr.ID != acct.ID {
		pr = nil
	}
	t := c.Theme()
	ui.Row(c.Key("mine-head-"+p.id)).Shrink(0).Padding(0, 24, 8).Gap(16).AlignItems(ui.Center).Transition(pageEnter).Children(func() {
		ui.Box(c).Size(60, 60).Radius(30).Shrink(0).Clip().Background(t.Surface).Border(2, t.Border).Children(func() {
			if !avatarImage(c, acct.Avatar, 60) {
				platformLogo(c, p, 60)
			}
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(6).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, acct.Name).FontSize(18).FontWeight(700).Shrink(1).SingleLine().Ellipsis("…")
				if pr != nil && pr.Level > 0 {
					ui.Text(c, fmt.Sprintf("LV%d", pr.Level)).FontSize(10).FontWeight(700).FontFeatures("tnum").TextColor(t.TextMuted).
						Padding(1, 5).Radius(4).Border(1, t.TextMuted.Alpha(0.7)).Shrink(0).SingleLine()
				}
				if acct.VIP {
					mediaTag(c, "大会员").Shrink(0)
				}
			})
			if pr != nil && pr.Sign != "" {
				ui.Text(c, pr.Sign).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
			}
		})
		ui.Row(c).Gap(28).Shrink(0).AlignItems(ui.Center).Children(func() {
			stat := func(label string, n int64, show bool) {
				if !show {
					return
				}
				ui.Column(c).AlignItems(ui.Center).Gap(2).Children(func() {
					ui.Text(c, count(n)).FontSize(17).FontWeight(700).FontFeatures("tnum").SingleLine()
					ui.Text(c, label).FontSize(12).TextColor(t.TextMuted).SingleLine()
				})
			}
			if pr == nil {
				if m.loading {
					for i := range 3 {
						ui.Column(c.Key(fmt.Sprint("mine-skel-", i))).AlignItems(ui.Center).Gap(6).Children(func() {
							ui.Box(c).Size(36, 14).Radius(4).Background(t.Surface)
							ui.Box(c).Size(24, 10).Radius(4).Background(t.Surface)
						})
					}
				}
				return
			}
			stat("关注", pr.Following, true)
			stat("粉丝", pr.Fans, true)
			stat("获赞", pr.Likes, pr.Likes > 0)
			if p.id == "bilibili" {
				stat("硬币", int64(acct.Coins-st.coinsSpent), acct.Coins > 0)
			}
			name := "作品"
			if p.id == "bilibili" {
				name = "投稿"
			}
			stat(name, pr.Videos, pr.Videos > 0)
		})
	})
}

// ---- upright covers ----

// portraitCard is a short video's upright cover, as Douyin lists them:
// its likes and length over a shade at its foot, 置顶 in its corner, then
// its title and author.
func (a *App) portraitCard(c *ui.Context, st *vodState, l *videoList, v vod.Video) {
	t := c.Theme()
	card, hovered := coverCard(c, v.Title)
	a.playCard(card, shareURL(st.p.ID(), v.ID), func() { a.openVideo(st, l, v) }).Children(func() {
		ui.Box(c).AspectRatio(9.0 / 16).Radius(8).Clip().Background(t.Surface).MarginBottom(6).Children(func() {
			cover(c, v.Cover, hovered)
			coverShade(c)
			ui.Row(c).Absolute().Left(8).Right(8).Bottom(7).Gap(8).AlignItems(ui.Center).IgnoreInput(true).Children(func() {
				if v.Likes > 0 {
					coverStat(c, iconHeart, v.Likes)
				}
				ui.Box(c).Grow(1)
				if v.Duration > 0 {
					coverText(c, clock(v.Duration))
				} else if v.Pictures > 0 {
					coverText(c, albumLabel(v.Pictures))
				}
			})
			if v.Pinned {
				mediaTag(c, "置顶").Absolute().Left(6).Top(6)
			}
			coverPlay(c, hovered)
		})
		const titleSize, titleLead = 13, 1.4
		ui.Text(c, v.Title).FontSize(titleSize).LineHeight(titleLead).MinHeight(2 * titleSize * titleLead).
			FontWeight(700).MaxLines(2).Ellipsis("…")
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, v.Author.Name).FontSize(12).TextColor(t.TextMuted).Grow(1).Shrink(1).SingleLine().Ellipsis("…")
			if when := published(v); when != "" {
				ui.Text(c, when).FontSize(12).TextColor(t.TextMuted).Shrink(0).SingleLine()
			}
		})
	})
}

// portraitSkeleton stands for a grid of upright covers while it loads.
func portraitSkeleton(c *ui.Context, key string, rowH float32) {
	t := c.Theme()
	cardGrid(c, func() ui.Element {
		return ui.GridView(c.Key(key), nil, 12, gridMin(c, portraitMin), rowH, func(int) {
			ui.Column(c).Grow(1).Gap(8).Padding(8).Children(func() {
				ui.Box(c).AspectRatio(9.0 / 16).Radius(8).Background(t.Surface).MarginBottom(2)
				ui.Box(c).Height(12).WidthPercent(78).Radius(4).Background(t.Surface)
				ui.Box(c).Height(10).WidthPercent(42).Radius(4).Background(t.Surface)
			})
		})
	}).IgnoreInput(true).Label("正在加载")
}

// ---- 历史: a timeline ----

// timelineRow is a row of the timeline: a day's heading, or cards
// from..to of the list.
type timelineRow struct {
	head     string
	n        int // the videos under the heading
	from, to int
}

// dayOf names the section of the timeline a video watched at falls in,
// seen at now.
func dayOf(at, now time.Time) string {
	if at.IsZero() {
		return "更早"
	}
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	switch {
	case !at.Before(today):
		return "今天"
	case !at.Before(today.AddDate(0, 0, -1)):
		return "昨天"
	case !at.Before(today.AddDate(0, 0, -6)):
		return "近一周"
	case !at.Before(today.AddDate(0, -1, 0)):
		return "一个月内"
	}
	return "更早"
}

// days are the sections of the timeline, the latest first.
var days = []string{"今天", "昨天", "近一周", "一个月内", "更早"}

// timelineRows lays vs out as headings and rows of cols cards. The
// sections only go back in time: a video out of the platform's order, as
// one of today's after yesterday's, stays in the section it came in, so
// that no heading shows twice.
func timelineRows(vs []vod.Video, cols int, now time.Time) []timelineRow {
	var rows []timelineRow
	cur := -1 // the section of days showing
	for i := 0; i < len(vs); {
		cur = max(cur, slices.Index(days, dayOf(vs[i].Watched, now)))
		j := i + 1
		for j < len(vs) && slices.Index(days, dayOf(vs[j].Watched, now)) <= cur {
			j++
		}
		rows = append(rows, timelineRow{head: days[cur], n: j - i})
		for k := i; k < j; k += cols {
			rows = append(rows, timelineRow{from: k, to: min(k+cols, j)})
		}
		i = j
	}
	return rows
}

// gridCols is how many cards at least min wide a grid as wide as the
// window has.
func gridCols(c *ui.Context, min float32) int {
	w, _ := c.Size()
	inner := w - 2*cardPadX
	return max(1, int((inner+cardGap)/(fitMin(inner, min)+cardGap)))
}

// watchedAt is when a video of the timeline was watched, under the
// heading of its day.
func watchedAt(at, now time.Time) string {
	switch dayOf(at, now) {
	case "今天", "昨天":
		return at.Format("15:04")
	}
	if at.Year() == now.Year() {
		return at.Format("1-2 15:04")
	}
	return at.Format("2006-1-2")
}

// timelineView is 历史: the videos the account watched under a heading
// for each day, each cover with a bar of how far it got.
func (a *App) timelineView(c *ui.Context, st *vodState, l *videoList) {
	if a.listPending(c, st, l) {
		return
	}
	t := c.Theme()
	now := time.Now()
	cols := gridCols(c, cardMin)
	rows := timelineRows(l.items, cols, now)
	tail := len(rows)
	l.rows.Key = func(i int) any {
		if i >= tail {
			return "tail"
		}
		r := rows[i]
		if r.head != "" {
			return "h:" + r.head
		}
		return fmt.Sprintf("r:%d:%s", cols, l.items[r.from].ID)
	}
	cardGrid(c, func() ui.Element {
		return ui.List(c.Key(fmt.Sprintf("timeline-%p", l)), &l.rows, tail+1, func(i int) {
			if i >= tail {
				a.listTail(c, st, l, "历史都在这里了")
				return
			}
			r := rows[i]
			if r.head != "" {
				ui.Row(c).Padding(i0(i, 4, 18), 8, 4).Gap(8).AlignItems(ui.Baseline).Children(func() {
					ui.Text(c, r.head).FontSize(16).FontWeight(700).SingleLine()
					ui.Text(c, fmt.Sprintf("%d 个视频", r.n)).FontSize(12).TextColor(t.TextMuted).SingleLine()
				})
				return
			}
			ui.Row(c).Gap(cardGap).Children(func() {
				for k := r.from; k < r.from+cols; k++ {
					ui.Column(c.Key(fmt.Sprint("cell-", k-r.from))).Grow(1).Basis(0).MinWidth(0).Children(func() {
						if k < r.to {
							a.timelineCard(c, st, l, l.items[k], now)
						}
					})
				}
			})
		})
	})
}

// i0 is first for the first row of a list, else rest.
func i0(i int, first, rest float32) float32 {
	if i == 0 {
		return first
	}
	return rest
}

// timelineCard is a video of 历史: a bar across its cover's foot of how
// far the account got, 已看完 when to the end, and when it watched.
func (a *App) timelineCard(c *ui.Context, st *vodState, l *videoList, v vod.Video, now time.Time) {
	t := c.Theme()
	card, hovered := coverCard(c, v.Title)
	a.playCard(card, shareURL(st.p.ID(), v.ID), func() { a.openVideo(st, l, v) }).Children(func() {
		ui.Box(c).AspectRatio(16.0 / 9).Radius(6).Clip().Background(t.Surface).MarginBottom(6).Children(func() {
			cover(c, v.Cover, hovered)
			coverShade(c)
			done := v.Progress < 0 || (v.Duration > 0 && v.Progress >= v.Duration-time.Second)
			ui.Row(c).Absolute().Left(8).Right(8).Bottom(10).AlignItems(ui.Center).IgnoreInput(true).Children(func() {
				ui.Box(c).Grow(1)
				switch {
				case done && v.Duration > 0:
					coverText(c, clock(v.Duration))
				case v.Progress > 0 && v.Duration > 0:
					coverText(c, clock(v.Progress)+" / "+clock(v.Duration))
				case v.Duration > 0:
					coverText(c, clock(v.Duration))
				}
			})
			if done {
				badge(c, "已看完").Absolute().Left(6).Top(6)
			}
			if frac := watchedFrac(v); frac > 0 {
				ui.Box(c).Absolute().Left(0).Right(0).Bottom(0).Height(3).Background(ui.RGBA(255, 255, 255, 0.22)).IgnoreInput(true).Children(func() {
					ui.Box(c).Height(3).WidthPercent(frac * 100).Background(t.Accent)
				})
			}
			coverPlay(c, hovered)
		})
		const titleSize, titleLead = 14, 1.4
		ui.Text(c, v.Title).FontSize(titleSize).LineHeight(titleLead).MinHeight(2 * titleSize * titleLead).
			FontWeight(700).MaxLines(2).Ellipsis("…")
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			if v.Author.Name != "" && st.p.ID() == "bilibili" {
				upTag(c)
			}
			ui.Text(c, v.Author.Name).FontSize(12).TextColor(t.TextMuted).Grow(1).Shrink(1).SingleLine().Ellipsis("…")
			if !v.Watched.IsZero() {
				ui.Text(c, watchedAt(v.Watched, now)).FontSize(12).FontFeatures("tnum").TextColor(t.TextMuted).Shrink(0).SingleLine()
			}
		})
	})
}

// watchedFrac is how much of v the account watched, 0 to 1.
func watchedFrac(v vod.Video) float32 {
	switch {
	case v.Progress < 0:
		return 1
	case v.Progress == 0 || v.Duration <= 0:
		return 0
	}
	return min(1, float32(v.Progress)/float32(v.Duration))
}

// ---- 稍后再看: a queue ----

// queueView is 稍后再看: numbered rows, each a cover beside its title,
// uploader and counts, with a button to take it off the list under the
// pointer.
func (a *App) queueView(c *ui.Context, st *vodState, f vod.Feed, l *videoList) {
	if a.listPending(c, st, l) {
		return
	}
	t := c.Theme()
	n := len(l.items)
	l.rows.Key = func(i int) any {
		switch {
		case i == 0:
			return "head"
		case i > n:
			return "tail"
		}
		return l.items[i-1].ID
	}
	cardGrid(c, func() ui.Element {
		return ui.List(c.Key(fmt.Sprintf("queue-%p", l)), &l.rows, n+2, func(i int) {
			switch {
			case i == 0:
				ui.Row(c).Padding(4, 8, 6).Gap(8).AlignItems(ui.Baseline).Children(func() {
					ui.Text(c, "待看").FontSize(16).FontWeight(700).SingleLine()
					ui.Text(c, fmt.Sprintf("%d 个视频", n)).FontSize(12).TextColor(t.TextMuted).SingleLine()
				})
			case i > n:
				a.listTail(c, st, l, "看完这些就清空了")
			default:
				a.queueRow(c, st, f, l, i-1)
			}
		})
	})
}

// queueRow is the i-th video of 稍后再看.
func (a *App) queueRow(c *ui.Context, st *vodState, f vod.Feed, l *videoList, i int) {
	t := c.Theme()
	v := l.items[i]
	row := ui.Row(c).Height(queueRowH).Padding(8).Gap(14).Radius(10).AlignItems(ui.Center).Transition(hoverFade)
	hovered := row.Hovered()
	bg := t.SurfaceHover.Alpha(0)
	if hovered {
		bg = t.SurfaceHover
	}
	row.Background(bg).Children(func() {
		ui.Text(c, fmt.Sprint(i+1)).FontSize(14).FontWeight(700).FontFeatures("tnum").TextColor(t.TextMuted).
			Width(28).Shrink(0).TextAlign(ui.Center).SingleLine()
		body := ui.Row(c).Grow(1).Shrink(1).MinWidth(0).AlignSelf(ui.Stretch).Gap(14).AlignItems(ui.Center).
			Cursor(ui.CursorPointer).Label(v.Title).Focusable()
		a.playCard(body, shareURL(st.p.ID(), v.ID), func() { a.openVideo(st, l, v) }).Children(func() {
			ui.Box(c).Width(queueCoverW).AspectRatio(16.0 / 9).Shrink(0).Radius(6).Clip().Background(t.Surface).Children(func() {
				cover(c, v.Cover, hovered)
				if v.Duration > 0 {
					coverShade(c)
					coverText(c, clock(v.Duration)).Absolute().Right(6).Bottom(4)
				}
			})
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(6).Children(func() {
				ui.Text(c, v.Title).FontSize(14).FontWeight(700).LineHeight(1.4).MaxLines(2).Ellipsis("…")
				ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
					if v.Author.Name != "" && st.p.ID() == "bilibili" {
						upTag(c)
					}
					ui.Text(c, v.Author.Name).FontSize(12).TextColor(t.TextMuted).Shrink(1).SingleLine().Ellipsis("…")
				})
				ui.Row(c).Gap(14).AlignItems(ui.Center).TextColor(t.TextMuted).Children(func() {
					mutedStat := func(icon *ui.SVG, n int64) {
						ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, icon).Size(14, 14)
							ui.Text(c, count(n)).FontSize(12).FontFeatures("tnum").TextColor(t.TextMuted).SingleLine()
						})
					}
					if v.Views > 0 {
						mutedStat(iconViews, v.Views)
					}
					if v.Danmaku > 0 {
						mutedStat(iconDanmaku, v.Danmaku)
					}
					if when := published(v); when != "" {
						ui.Text(c, when).FontSize(12).TextColor(t.TextMuted).SingleLine()
					}
				})
			})
		})
		rm, ok := st.p.(vod.Remover)
		if !ok {
			return
		}
		shown := float32(0)
		if hovered {
			shown = 1
		}
		b := iconPill(c.Key("queue-rm-"+v.ID), iconTrash, "从"+f.Name+"移除", false)
		b.Opacity(b.AnimateTo("shown", shown, ui.Animation{Duration: 140 * time.Millisecond}))
		if b.Clicked() {
			a.removeFromQueue(st, f, l, v, rm)
		}
	})
}

// removeFromQueue takes v off l at once and off the platform's list,
// putting it back where it was if the platform says no.
func (a *App) removeFromQueue(st *vodState, f vod.Feed, l *videoList, v vod.Video, rm vod.Remover) {
	at := slices.IndexFunc(l.items, func(x vod.Video) bool { return x.ID == v.ID })
	if at < 0 {
		return
	}
	l.items = slices.Delete(l.items, at, at+1)
	delete(l.seen, v.ID)
	gen, update := l.gen, a.win.Update
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := rm.Remove(ctx, f.ID, v.ID)
		update(func() {
			if err == nil {
				a.toast("已从" + f.Name + "移除")
				return
			}
			if l.gen == gen && !l.seen[v.ID] {
				l.items = slices.Insert(l.items, min(at, len(l.items)), v)
				l.seen[v.ID] = true
			}
			a.toast("移除失败：" + humanErr(err))
		})
	}()
}

// ---- lists' shared states ----

// listPending shows l's first page loading, failing or empty, and reports
// whether it did, so that the caller has items to lay out otherwise.
func (a *App) listPending(c *ui.Context, st *vodState, l *videoList) bool {
	if len(l.items) > 0 {
		return false
	}
	key := fmt.Sprintf("lempty-%p", l)
	switch {
	case l.err != nil:
		emptyState(c, key, iconEmptyError, humanErr(l.err), func() {
			a.retryButton(c, st, "lempty", l.err, func() {
				if l.next != "" {
					l.err = nil
				} else {
					l.reset()
				}
			}, "重试")
		})
	case l.loading || l.more():
		a.loadVideos(l)
		skeletonGrid(c, key, videoText)
	default:
		emptyState(c, key, iconEmptyVideo, "这里还没有视频")
	}
	return true
}

// listTail is the last row of a list: the next page loading, its error,
// or end, said when the list has come to its end.
func (a *App) listTail(c *ui.Context, st *vodState, l *videoList, end string) {
	t := c.Theme()
	ui.Column(c).Padding(16, 8, 8).AlignItems(ui.Center).Gap(8).Children(func() {
		switch {
		case l.err != nil:
			ui.Text(c, humanErr(l.err)).FontSize(12).TextColor(t.TextMuted).MaxLines(2)
			a.retryButton(c, st, "ltail", l.err, func() { l.err = nil }, "加载失败，重试")
		case l.more():
			a.loadVideos(l)
			ui.Spinner(c)
		default:
			ui.Text(c, end).FontSize(12).TextColor(t.TextMuted).SingleLine()
		}
	})
}

// ---- 收藏: a shelf of folders ----

// shelfCovers are the covers of a shelf's folders, a page's to preload:
// handed one at a time, each left none (the first screen's are not
// preloaded) and took the place of the covers the page before waited on.
func shelfCovers(fs []vod.Folder) []string {
	covers := make([]string, 0, len(fs))
	for _, f := range fs {
		covers = append(covers, f.Cover)
	}
	return covers
}

// loadShelf reads the folders of feed f, once.
func (a *App) loadShelf(st *vodState, f vod.Feed, fb vod.FolderBrowser, sh *shelfState) {
	if sh.loaded || sh.loading {
		return
	}
	sh.loading = true
	gen, update, id := sh.gen, a.win.Update, f.ID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		fs, err := fb.FeedFolders(ctx, id)
		update(func() {
			if sh.gen != gen {
				return
			}
			sh.loading, sh.loaded, sh.folders, sh.err = false, err == nil, fs, err
			preloadCovers(shelfCovers(fs), false)
		})
	}()
}

// folderPage is 收藏: a folder open, its videos under its name and a way
// back; else the shelf of folders, beside the feed's own videos for a
// feed that has them too.
func (a *App) folderPage(c *ui.Context, st *vodState, f vod.Feed, fb vod.FolderBrowser) {
	sh := st.shelf(f.ID)
	if sh.open != nil {
		fd := *sh.open
		t := c.Theme()
		ui.Row(c).Shrink(0).Padding(0, 24, 4).Gap(12).AlignItems(ui.Center).Children(func() {
			if backPill(c.Key("folder-back"), "返回"+f.Name).Clicked() {
				sh.open = nil
			}
			ui.Text(c, fd.Title).FontSize(18).FontWeight(700).Shrink(1).SingleLine().Ellipsis("…")
			if fd.Private {
				ui.Icon(c, iconLock).Size(14, 14).TextColor(t.TextMuted)
			}
			if fd.Count >= 0 {
				ui.Text(c, fmt.Sprintf("%d 个内容", fd.Count)).FontSize(12).TextColor(t.TextMuted).Shrink(0).SingleLine()
			}
		})
		c.OnWindowShortcut(0, ui.KeyEscape, func() { sh.open = nil })
		a.videoGrid(c, st, st.folderList(f, fd.ID))
		return
	}
	if f.Folders == vod.FoldersToo {
		ui.Row(c).Shrink(0).Padding(0, 24, 4).Children(func() {
			segmented(c, "folder-seg-"+f.ID, &sh.seg, "全部视频", "收藏夹")
		})
		if sh.seg == 0 {
			a.videoGrid(c, st, st.list(f))
			return
		}
	}
	a.shelfView(c, st, f, fb, sh)
}

// shelfView is the shelf of f's folders: each a cover over a stack, its
// name, count and lock when private.
func (a *App) shelfView(c *ui.Context, st *vodState, f vod.Feed, fb vod.FolderBrowser, sh *shelfState) {
	a.loadShelf(st, f, fb, sh)
	key := "shelf-" + st.p.ID() + "-" + f.ID
	switch {
	case sh.err != nil:
		emptyState(c, key+"-err", iconEmptyError, humanErr(sh.err), func() {
			a.retryButton(c, st, "shelf", sh.err, func() {
				sh.gen++
				sh.err, sh.loaded, sh.loading = nil, false, false
			}, "重试")
		})
		return
	case !sh.loaded:
		skeletonGrid(c, key+"-skel", 40)
		return
	case len(sh.folders) == 0:
		emptyState(c, key+"-empty", iconFolder, "还没有收藏夹")
		return
	}
	tall := float32(9.0 / 16)
	if f.Portrait {
		tall = 4.0 / 3
	}
	const minW, text = 200, 48
	rowH := gridRowHeight(c, minW, tall, text) + 8 // the stack's lip
	sh.grid.Key = func(i int) any { return sh.folders[i].ID }
	cardGrid(c, func() ui.Element {
		return ui.GridView(c.Key(key), &sh.grid, len(sh.folders), gridMin(c, minW), rowH, func(i int) {
			fd := sh.folders[i]
			if a.folderCard(c, fd, tall) {
				sh.open = &fd
			}
		})
	})
}

// folderCard is a folder on the shelf: its cover over two edges of the
// stack behind it, then its name and how many it holds. It reports a
// click.
func (a *App) folderCard(c *ui.Context, fd vod.Folder, tall float32) bool {
	t := c.Theme()
	card, hovered := coverCard(c, fd.Title)
	card.Children(func() {
		ui.Column(c).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Height(3).WidthPercent(80).Radius(3, 3, 0, 0).Background(t.SurfacePressed.Alpha(0.6))
			ui.Box(c).Height(3).WidthPercent(90).MarginBottom(2).Radius(3, 3, 0, 0).Background(t.SurfacePressed)
			ui.Box(c).AlignSelf(ui.Stretch).AspectRatio(1 / tall).Radius(8).Clip().Background(t.Surface).Children(func() {
				if fd.Cover != "" {
					cover(c, fd.Cover, hovered)
				} else {
					ui.Column(c).Fill().Center().TextColor(t.TextMuted).Children(func() {
						ui.Icon(c, iconFolder).Size(32, 32)
					})
				}
				if fd.Count >= 0 {
					coverShade(c)
					ui.Row(c).Absolute().Right(8).Bottom(6).Gap(4).AlignItems(ui.Center).IgnoreInput(true).Children(func() {
						coverText(c, fmt.Sprint(fd.Count))
						ui.Icon(c, iconPosts).Size(13, 13).TextColor(colOnMedia)
					})
				}
			})
		})
		ui.Row(c).Gap(6).MarginTop(4).AlignItems(ui.Center).Children(func() {
			ui.Text(c, fd.Title).FontSize(14).FontWeight(700).Shrink(1).SingleLine().Ellipsis("…")
			if fd.Private {
				ui.Icon(c, iconLock).Size(13, 13).TextColor(t.TextMuted).Shrink(0)
			}
		})
		sub := "收藏夹"
		switch {
		case fd.Count >= 0 && fd.Private:
			sub = fmt.Sprintf("%d 个内容 · 私密", fd.Count)
		case fd.Count >= 0:
			sub = fmt.Sprintf("%d 个内容 · 公开", fd.Count)
		}
		ui.Text(c, sub).FontSize(12).TextColor(t.TextMuted).SingleLine()
	})
	return card.Clicked()
}

// segmented is a pill of labels side by side, one of them *chosen in near
// white sliding over: a small choice between two views of one page. It
// reports a new choice.
func segmented(c *ui.Context, key string, chosen *int, labels ...string) bool {
	t := c.Theme()
	changed := false
	ui.Row(c.Key(key)).Padding(3).Gap(2).Radius(pillRadius).Background(t.Surface).Role(ui.RoleTabList).Children(func() {
		for i, l := range labels {
			on := i == *chosen
			b := ui.ButtonBase(c.Key(key+"-"+l)).Padding(5, 14).Radius(pillRadius).Cursor(ui.CursorPointer).
				Label(l).Role(ui.RoleTab).AccessSelected(on).Transition(hoverFade)
			bg, ink := t.Surface.Alpha(0), t.TextMuted
			switch {
			case on:
				bg, ink = accentFill(t).rest, t.AccentText
			case b.Hovered():
				ink = t.Text
			}
			b.Background(bg).Children(func() {
				w := 400
				if on {
					w = 700
				}
				ui.Text(c, l).FontSize(13).FontWeight(w).TextColor(ink).SingleLine()
			})
			if b.Clicked() && !on {
				*chosen, changed = i, true
			}
		}
	})
	return changed
}
