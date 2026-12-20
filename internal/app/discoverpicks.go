package app

import (
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"myvideo/internal/vod"
)

// 搜索's discover page shows a few of 大家都在看 picked at random: one
// large, its title over it, with the others in a column beside it to put
// in its place. The page around them stays achromatic: the covers alone
// bring color, nothing of them spills onto it.
const (
	discoverCount = 5                      // videos picked
	discoverSwap  = 280 * time.Millisecond // the crossfade as another takes the front
	discoverGap   = 12                     // between the front and the column, and down the column
)

// discoverPicks are the videos picked, the one in front, and the cover it
// replaced while that fades out.
type discoverPicks struct {
	picks []vod.Video
	from  *videoList // what picks were drawn from
	front int

	seen   map[string]bool // been on the stage since the page was entered
	below  map[string]bool // shown in 更多 under the stage, as last drawn
	wanted bool            // 换一批 waits on the list's next page for videos not seen

	was    string    // the cover of the one in front before, fading out
	swapAt time.Time // zero while still
}

// reroll has the picks drawn anew as the page next shows: on each way
// into 搜索, all of the list again to pick from.
func (d *discoverPicks) reroll() {
	d.picks, d.from, d.seen, d.below, d.wanted = nil, nil, nil, nil, false
}

// unseen is how many of l's videos have not been on the stage and do not
// show in 更多 under it: what 换一批 picks from first.
func (d *discoverPicks) unseen(l *videoList) (n int) {
	for _, v := range l.items {
		if !d.seen[v.ID] && !d.below[v.ID] {
			n++
		}
	}
	return n
}

// draw picks up to discoverCount of l's videos at random, the first in
// front: those not on the stage yet nor showing in 更多 first, then those
// in 更多, and those been on the stage only where l has no others.
func (d *discoverPicks) draw(l *videoList, rnd func(int) int, now time.Time) {
	if d.seen == nil {
		d.seen = map[string]bool{}
	}
	for _, v := range d.picks {
		d.seen[v.ID] = true
	}
	var fresh, below, again []vod.Video
	for _, v := range l.items {
		switch {
		case d.seen[v.ID]:
			again = append(again, v)
		case d.below[v.ID]:
			below = append(below, v)
		default:
			fresh = append(fresh, v)
		}
	}
	shuffleVideos(fresh, rnd)
	shuffleVideos(below, rnd)
	shuffleVideos(again, rnd)
	pool := append(append(fresh, below...), again...)
	d.fade(now)
	d.picks = pool[:min(discoverCount, len(pool))]
	d.from, d.front, d.wanted = l, 0, false
	for _, v := range d.picks {
		d.seen[v.ID] = true
	}
}

// shuffle is 换一批: others than seen so far, read from l's next page
// first where l has too few of them (Douyin's 精选 recommends anew each
// page), the picks staying till it comes.
func (a *App) discoverShuffle(d *discoverPicks, l *videoList, now time.Time) {
	if d.unseen(l) < discoverCount && l.more() && l.err == nil {
		d.wanted = true
		a.loadVideos(l)
		return
	}
	d.draw(l, rand.IntN, now)
}

// show puts pick i in front.
func (d *discoverPicks) show(i int, now time.Time) {
	if i == d.front || i < 0 || i >= len(d.picks) {
		return
	}
	d.fade(now)
	d.front = i
}

// fade starts the one in front fading out, if any shows.
func (d *discoverPicks) fade(now time.Time) {
	if d.front < len(d.picks) {
		d.was, d.swapAt = d.picks[d.front].Cover, now
	}
}

// swapped is how far the one in front has faded in, 1 once still.
func (d *discoverPicks) swapped(now time.Time) float32 {
	if d.swapAt.IsZero() {
		return 1
	}
	k := float32(now.Sub(d.swapAt)) / float32(discoverSwap)
	if k >= 1 {
		d.swapAt, d.was = time.Time{}, ""
		return 1
	}
	return k
}

func shuffleVideos(vs []vod.Video, rnd func(int) int) {
	for i := len(vs) - 1; i > 0; i-- {
		j := rnd(i + 1)
		vs[i], vs[j] = vs[j], vs[i]
	}
}

// discoverPeek is how much of the window the stage leaves to what is
// above it and below it: the bars, the search and the heading, and the top
// of 更多's grid, that the page is seen to go on.
const discoverPeek = 250

// discoverMoreMax is how many more of the list 更多 shows under the
// stage; 查看全部 has the rest.
const discoverMoreMax = 24

// discoverMore is the rest of l under the stage, those not been on it, as
// cards in rows as the list's own page has them, cols to a row. Short of
// discoverMoreMax it reads l's next page; while more is to come only full
// rows show, a row of skeletons after them, so a page of a few (Douyin's
// are) never leaves a card alone in a row.
func (a *App) discoverMore(c *ui.Context, st *vodState, l *videoList, cols int) {
	d := &st.discover
	var rest []vod.Video // not on the stage now nor before
	for _, v := range l.items {
		if !d.seen[v.ID] && len(rest) < discoverMoreMax {
			rest = append(rest, v)
		}
	}
	cols = max(1, cols)
	coming := l.more() && l.err == nil && len(rest) < discoverMoreMax
	if coming {
		a.loadVideos(l)
		rest = rest[:len(rest)/cols*cols]
	}
	d.below = map[string]bool{}
	for _, v := range rest {
		d.below[v.ID] = true
	}
	t := c.Theme()
	row := func(key string, cell func(j int)) {
		ui.Row(c.Key(key)).Gap(cardGap).AlignItems(ui.Start).Children(func() {
			for j := range cols {
				ui.Column(c.Key(fmt.Sprint(key, "-", j))).Grow(1).Basis(0).MinWidth(0).Children(func() { cell(j) })
			}
		})
	}
	ui.Column(c).Gap(cardGap).Padding(0, cardPadX, 24).Children(func() {
		for i := 0; i < len(rest); i += cols {
			row(fmt.Sprint("discover-more-", i), func(j int) {
				if i+j < len(rest) {
					a.videoCard(c, st, l, rest[i+j], 0)
				}
			})
		}
		if coming {
			ui.Column(c).IgnoreInput(true).Label("正在加载").Children(func() {
				row("discover-more-skeleton", func(int) {
					ui.Column(c).Gap(8).Padding(8).Children(func() {
						ui.Box(c).AspectRatio(16.0 / 9).Radius(6).Background(t.Surface).MarginBottom(2)
						ui.Box(c).Height(12).WidthPercent(78).Radius(4).Background(t.Surface)
						ui.Box(c).Height(10).WidthPercent(42).Radius(4).Background(t.Surface)
					})
				})
			})
		}
	})
}

// discoverSizes lays the front and the column of four out in w by h: the
// front 16:9 and as tall as the column, the column's covers 16:9 too.
// heroH = 4 covers + 3 gaps, so the width taken is 16/9·heroH + gap +
// 16/9·(heroH-3·gap)/4.
func discoverSizes(w, h float32) (heroW, heroH, thumbW, thumbH float32) {
	const r = 16.0 / 9
	heroH = (w - discoverGap + r*3*discoverGap/4) / (r * 1.25)
	heroH = max(160, min(heroH, h))
	thumbH = (heroH - 3*discoverGap) / 4
	return heroH * r, heroH, thumbH * r, thumbH
}

// discoverStage shows the picks from l, drawing them first if l is not
// what they came from.
func (a *App) discoverStage(c *ui.Context, st *vodState, l *videoList) {
	d := &st.discover
	if d.from != l || len(d.picks) == 0 {
		d.from = nil
		d.draw(l, rand.IntN, time.Time{})
		d.swapAt, d.was = time.Time{}, ""
	}
	if d.wanted { // 换一批, its page come or not to come
		if d.unseen(l) >= discoverCount || !l.more() || l.err != nil {
			d.draw(l, rand.IntN, c.Now())
		} else {
			a.loadVideos(l)
		}
	}
	k := float32(1)
	if !c.Preferences().ReduceMotion {
		if k = d.swapped(c.Now()); k < 1 {
			c.AnimationFrame()
		}
	} else {
		d.swapAt, d.was = time.Time{}, ""
	}
	front := d.picks[d.front]
	// In the page's scroll, the stage is as tall as its width makes it,
	// but short enough of the window that what follows it shows under it.
	stage := ui.Box(c.Key("discover-stage-"+st.p.ID())).Shrink(0).Margin(8, cardPadX+8, 24, cardPadX+8)
	w := stage.Bounds().W
	if w <= 0 {
		w = 720
	}
	_, winH := c.Size()
	heroW, heroH, thumbW, thumbH := discoverSizes(w, winH-discoverPeek)
	stage.Children(func() {
		ui.Row(c).Gap(discoverGap).AlignItems(ui.Start).Children(func() {
			a.discoverHero(c, st, l, front, d.was, k, heroW, heroH)
			ui.Column(c).Gap(discoverGap).Shrink(0).Children(func() {
				for i, v := range d.picks {
					if i == d.front {
						continue
					}
					discoverThumb(c, v, thumbW, thumbH).OnClick(func() { d.show(i, c.Now()) })
				}
			})
		})
	})
}

// discoverHero is the one in front: its cover, the one before fading out
// over it, and its title and numbers over a shade at its foot. A click
// plays it.
func (a *App) discoverHero(c *ui.Context, st *vodState, l *videoList, v vod.Video, was string, k, w, h float32) {
	t := c.Theme()
	hero := ui.ButtonBase(c.Key("discover-hero")).Size(w, h).Shrink(0).Radius(12).Clip().Background(t.Surface).
		FocusRing(false).Cursor(ui.CursorPointer).Label(v.Title)
	hovered := hero.Hovered()
	a.playOnClick(hero, func() { a.openVideo(st, l, v) }).Children(func() {
		ui.Box(c.Key("discover-hero-" + v.ID)).Absolute().Top(0).Left(0).Right(0).Bottom(0).Children(func() {
			cover(c, v.Cover, hovered)
		})
		if was != "" && k < 1 {
			netPic(c.Key("discover-hero-was"), was, netimage.Options{MaxSide: coverSide}).Fill().Absolute().Opacity(1 - k).IgnoreInput(true)
		}
		ui.Box(c).Absolute().Left(0).Right(0).Bottom(0).HeightPercent(58).IgnoreInput(true).
			LinearGradient(ui.LinearGradient{From: ui.RGBA(0, 0, 0, 0), To: ui.RGBA(0, 0, 0, 0.78), Angle: 180})
		ui.Column(c).Absolute().Left(22).Right(22).Bottom(18).Gap(8).IgnoreInput(true).Opacity(k).Children(func() {
			ui.Text(c, v.Title).FontSize(22).FontWeight(700).LineHeight(1.3).MaxLines(2).Ellipsis("…").TextColor(colOnMedia)
			ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
				if v.Author.Name != "" {
					ui.Text(c, v.Author.Name).FontSize(13).TextColor(colOnMediaMuted).SingleLine().Ellipsis("…").Shrink(1)
				}
				if v.Views > 0 {
					coverStat(c, iconViews, v.Views)
				}
				if v.Duration > 0 {
					coverText(c, clock(v.Duration))
				}
			})
		})
		coverPlay(c, hovered)
	})
}

// discoverThumbDim is how far a pick beside the front is dimmed, the
// pointer off it: enough to keep the front first, not so much the covers
// go to mud.
const discoverThumbDim = 0.15

// discoverThumbTitleH is how tall a pick beside the front must be for its
// title to show over its foot; shorter, the title is its tooltip only.
const discoverThumbTitleH = 72

// discoverThumb is a pick waiting beside the front: its cover, a little
// dimmed until the pointer is over it, and where it is tall enough its
// title over a shade at its foot; its title shows as a tooltip too.
func discoverThumb(c *ui.Context, v vod.Video, w, h float32) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key("discover-thumb-"+v.ID)).Size(w, h).Shrink(0).Radius(8).Clip().Background(t.Surface).
		FocusRing(false).Cursor(ui.CursorPointer).Label(v.Title).Tooltip(v.Title)
	dim := float32(discoverThumbDim)
	if b.Hovered() {
		dim = 0
	}
	return b.Children(func() {
		netPic(c, v.Cover, netimage.Options{MaxSide: coverSide}).Fill()
		shade := ui.Box(c.Key("dim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).IgnoreInput(true)
		shade.Background(ui.RGBA(0, 0, 0, shade.AnimateTo("dim", dim, coverZoom)))
		if h < discoverThumbTitleH {
			return
		}
		ui.Box(c).Absolute().Left(0).Right(0).Bottom(0).HeightPercent(60).IgnoreInput(true).
			LinearGradient(ui.LinearGradient{From: ui.RGBA(0, 0, 0, 0), To: ui.RGBA(0, 0, 0, 0.72), Angle: 180})
		ui.Text(c, v.Title).Absolute().Left(10).Right(10).Bottom(8).FontSize(12).FontWeight(700).
			SingleLine().Ellipsis("…").TextColor(colOnMedia).IgnoreInput(true)
	})
}
