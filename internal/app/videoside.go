package app

// The panel beside a video's picture: its info, parts and collection, and
// related videos. Comments are in comments.go.

import (
	"fmt"
	"log"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	netimage "myvideo/internal/pics"
	"myvideo/internal/vod"
)

// The side panel, after MyDouyin's comments panel: a card with rounded
// corners beside the picture, inset 16 from the window's edges, its tabs
// along its top over a short bar that slides to the one chosen (Douyin's
// red in a Douyin window), and a close button at their end. Its left edge
// drags it wider or narrower, the width kept in settings.json; it slides
// in from the right. A window too narrow to keep the picture beside it
// lays it over the picture.

const (
	sideMinW, sideMaxW = 300, 720
	sideStageMin       = 360 // the least the picture keeps beside the panel
)

var sideMotion = ui.ElementTransition{
	Duration: 180 * time.Millisecond,
	Ease:     smoothstep,
	Position: true,
	Enter:    &ui.Motion{X: 16, XPercent: 100},
	Exit:     &ui.Motion{X: 16, XPercent: 100},
}

// stageMotion is the picture's width as the side panel slides in or out
// beside it, after MyDouyin's stage: it narrows or widens with the panel,
// over the same time, rather than jumps to make room.
var stageMotion = ui.ElementTransition{Width: true, Duration: sideMotion.Duration, Ease: smoothstep}

// stageFollow is what the picture's width (stageMotion) needs to know
// of the frames before: the window's size, when it last changed, and
// whether the panel's edge was held.
type stageFollow struct {
	w, h      float32
	dragging  bool
	resizedAt time.Time // when a frame last found the window resized
	now       time.Time // the frame's time
}

// resizeHold is how long after the window last changed size it is taken as
// being resized still. A drag of its edge goes in steps, with frames
// between them where its size is the same: were the motions set again in
// those, the next step would ease, the picture and the panel trailing
// behind the window, shaking, all through the drag.
const resizeHold = 400 * time.Millisecond

// stageSlides is whether the picture's width eases to its next (stageMotion),
// as when the side panel opens or shuts. Like CSS's, the motion must be
// set before the change it eases, so it stays set but while the window is
// resized (dragged, or full screen, and resizeHold after) or the panel's
// edge is dragged: the picture keeps to those at once, not trailing behind.
func (vw *videoWindow) stageSlides(c *ui.Context) bool {
	w, h := c.Size()
	f := &vw.stageWas
	f.now = c.Now()
	if w != f.w || h != f.h {
		if f.w != 0 || f.h != 0 { // not the window's first frame, its size not yet known
			f.resizedAt = f.now
		}
		f.w, f.h = w, h
	}
	if !f.still() {
		c.After(resizeHold) // the motions come back once the size holds
	}
	return f.still()
}

// still is whether, as the stage found the frame (stageSlides, which it
// asks before the side panel is built), nothing is being resized.
func (f *stageFollow) still() bool {
	return !f.dragging && f.now.Sub(f.resizedAt) >= resizeHold
}

// smoothstep eases a motion in and out.
func smoothstep(x float32) float32 { return x * x * (3 - 2*x) }

// sideDefaultW is the panel's width in a window winW wide, until its edge
// is dragged.
func sideDefaultW(winW float32) float32 {
	switch {
	case winW >= 1500:
		return 420
	case winW > 0 && winW < 1200:
		return 340
	}
	return 380
}

// sideWidth is the panel's width in a window winW wide: as its edge was
// dragged, short of taking the picture's sideStageMin, else sideDefaultW.
func (a *App) sideWidth(winW float32) float32 {
	if a.sideW <= 0 {
		return sideDefaultW(winW)
	}
	return max(sideMinW, min(a.sideW, sideMaxW, winW-32-sideStageMin))
}

// sideTab is a tab of the panel: its name, and which view (vw.side) it shows.
type sideTab struct {
	name string
	side int
}

// sideTabs are the panel's tabs. A swiped video, whose caption and rail
// say what 简介 would, has MyDouyin's: 评论, 选集 when it has parts, 相关推荐.
func (vw *videoWindow) sideTabs() []sideTab {
	comments := "评论"
	n := vw.comments.total
	if n <= 0 && vw.detail != nil {
		n = vw.detail.Stats.Comments
	}
	if n > 0 {
		comments += " " + count(n)
	}
	var list []sideTab
	if vw.swipe == nil {
		list = append(list, sideTab{"简介", 0})
	}
	if vw.hasParts() {
		list = append(list, sideTab{"选集", 1})
	}
	list = append(list, sideTab{comments, 2})
	if vw.swipe != nil {
		list = append(list, sideTab{"相关推荐", 3})
	} else {
		list = append(list, sideTab{"相关", 3})
	}
	return list
}

// side_ is the panel beside the picture.
func (vw *videoWindow) side_(c *ui.Context) {
	a := vw.app
	winW, _ := c.Size()
	w := a.sideWidth(winW)
	beside := winW >= sideStageMin+w+32
	// Where the window draws its own buttons (Windows, Linux) they take a
	// row over the panel, which the picture's top bar leaves to them.
	titleRow := ownControls && vw.frameWin() != nil && !vw.win.IsFullScreen()
	wrap := ui.Themed(c.Key("side-wrap"), themeFor(vw.st.p.ID())).Background(ui.Transparent).Shrink(0).AlignItems(ui.Stretch)
	switch {
	case vw.embed != nil && vw.embed.own == nil && !vw.embed.full:
		wrap.Padding(0, 0, 0, 16) // the browser's swipe page is inset already
	case titleRow:
		wrap.Padding(0, 16, 16, 16)
	default:
		wrap.Padding(16)
	}
	resizing := false
	wrap.Children(func() {
		if beside {
			wrap.Background(inksOf(c).gutter)
		} else {
			wrap.Absolute().Top(0).Right(0).Bottom(0).ZIndex(40)
		}
		if titleRow {
			sideTitleRow(c, vw.win, beside)
		}
		panel := ui.Column(c.Key("side")).Width(w).Grow(1).MinHeight(0).Radius(12).Clip().Background(inksOf(c).panel)
		panel.Children(func() {
			// The uploader's page comes in over the tabs from the right, and
			// goes back the way it came.
			level, key := 0, "side-tabs-view"
			switch {
			case vw.author != nil:
				level, key = 1, "side-author-view"
			case vw.video.LiveRoom != "":
				key = "side-live-view"
			}
			sideViews(c, "side-views", key, sideStep(&vw.sideMoves.level, level), func() {
				switch {
				case vw.author != nil:
					vw.authorSide(c, vw.author)
				case vw.video.LiveRoom != "":
					// A room: its chat, not a video's comments or related, which
					// the platform reads none of by its ID.
					vw.roomSide(c)
				default:
					vw.sideTabsRow(c)
					// The tab chosen comes in from the side of it the one
					// before was on.
					sideViews(c, "side-tab-views", fmt.Sprint("side-tab-view-", vw.side), sideStep(&vw.sideMoves.tab, vw.side), func() {
						switch vw.side {
						case 0:
							vw.infoView(c)
						case 1:
							vw.partsView(c)
						case 2:
							vw.commentsView(c)
						case 3:
							vw.relatedView(c)
						}
					})
				}
			})
			resizing = vw.sideResizer(c, w)
			vw.stageWas.dragging = resizing
		})
	})
	// The whole of it slides in and out, its inset with it, as the picture
	// beside makes room (stageMotion): set on what holds the panel, whose
	// row the frame before showed, so that it comes in from the first
	// frame. Not while the window or the panel is resized, which it keeps
	// to at once.
	if !resizing && vw.stageWas.still() {
		wrap.Transition(sideMotion)
	}
}

// sideTitleRow is the row over the side panel with the window's own
// buttons: over the picture, when the panel is not beside it, they are the
// picture's.
func sideTitleRow(c *ui.Context, w *mygo.Window, beside bool) {
	t := c.Theme()
	if !beside {
		t = darkTheme
	}
	ui.Themed(c, t).Background(ui.Transparent).Row().Height(44).Shrink(0).AlignItems(ui.Center).DragWindow().Children(func() {
		ui.Spacer(c)
		windowControls(c, w)
	})
}

// sideMoves are the views the side panel showed last, by their order, for
// the way the next comes in (sideStep).
type sideMoves struct{ level, tab sideStepState }

// sideStepState is a view shown, by its order, and the way it came.
type sideStepState struct {
	at  int
	dir float32
}

// sideStep is the way to view now from the one before, 1 on, -1 back,
// kept till the next: a frame built over again has it as the first did.
func sideStep(s *sideStepState, now int) float32 {
	switch {
	case now > s.at:
		s.dir = 1
	case now < s.at:
		s.dir = -1
	}
	s.at = now
	return s.dir
}

// sideViewShift is how far a view of the side panel comes and goes.
const sideViewShift = 24

// sideViews holds a view of the side panel, key; another in its place
// fades and slides out the other way as it fades and slides in, dir 1
// from the right, -1 from the left.
func sideViews(c *ui.Context, holder, key string, dir float32, view func()) {
	ui.Column(c.Key(holder)).Grow(1).MinHeight(0).ChildExit(ui.Motion{X: -sideViewShift * dir}).Children(func() {
		ui.Column(c.Key(key)).Grow(1).MinHeight(0).Transition(ui.ElementTransition{
			Duration: 220 * time.Millisecond,
			Ease:     smoothstep,
			Position: true, // its coming and going; not its size, which keeps to the panel dragged at once
			Enter:    &ui.Motion{X: sideViewShift * dir},
			Exit:     &ui.Motion{},
		}).Children(view)
	})
}

// sideTabsRow is the panel's tabs and its close button. The tab chosen is
// marked at once, under a bar that slides to it from the one before.
func (vw *videoWindow) sideTabsRow(c *ui.Context) {
	t := c.Theme()
	list := vw.sideTabs()
	on := false
	for _, tb := range list {
		on = on || tb.side == vw.side
	}
	if !on { // 简介 or 选集, which this video has not
		vw.side = list[0].side
	}
	mark := t.Text
	switch vw.st.p.ID() {
	case "douyin":
		mark = colDYRed
	case "bilibili":
		mark = colBiliPink
	}
	const padB, barW = 6, 14
	row := ui.Row(c.Key("side-tabs")).Shrink(0).Padding(10, 8, padB, 14).Gap(12).AlignItems(ui.Center).DragWindow().Role(ui.RoleTabList).Label("侧栏")
	row.Children(func() {
		barX := float32(-1)
		for _, tb := range list {
			on := tb.side == vw.side
			b := ui.ButtonBase(c.Key(fmt.Sprint("side-tab-", tb.side))).Column().Gap(4).AlignItems(ui.Center).FocusRing(false).
				Cursor(ui.CursorPointer).Label(tb.name).Role(ui.RoleTab).AccessSelected(on)
			b.Children(func() {
				ink := t.TextMuted
				switch {
				case on:
					ink = veil(c, 1)
				case b.Hovered():
					ink = t.Text
				}
				weight := 500
				if on {
					weight = 700
				}
				ui.Text(c, tb.name).FontSize(13.5).FontWeight(weight).FontFeatures("tnum").TextColor(ink).SingleLine()
				ui.Box(c).Width(barW).Height(2) // where the bar runs under it
			})
			if on {
				if bb, rb := b.Bounds(), row.Bounds(); bb.W > 0 && rb.W > 0 {
					barX = bb.X - rb.X + (bb.W-barW)/2
				} else {
					c.AnimationFrame() // laid out this frame: the bar shows in the next
				}
			}
			if b.Clicked() && !on {
				vw.side = tb.side
				if vw.swipe != nil {
					// The tabs would take ↑ ↓ from the swiping.
					vw.refocus = true
					c.After(time.Millisecond)
				}
			}
		}
		ui.Spacer(c)
		if sideClose(c).Clicked() {
			vw.sidebar = false
			vw.refocus = true
		}
		if barX < 0 {
			return
		}
		x := row.AnimateTo("bar", barX, ui.Animation{Duration: 260 * time.Millisecond, Ease: smoothstep})
		ui.Box(c.Key("side-tab-bar")).Absolute().Bottom(padB).Left(x).Width(barW).Height(2).Radius(1).Background(mark).IgnoreInput(true)
	})
}

// sideClose is the panel's close button: a muted ×, a soft circle under it
// in the pointer.
func sideClose(c *ui.Context) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key("side-close")).Size(32, 32).Shrink(0).Radius(16).Center().FocusRing(false).Cursor(ui.CursorPointer).
		Label("关闭侧栏").Tooltip("关闭侧栏")
	bg, fg := ui.Transparent, t.TextMuted
	if b.Hovered() {
		bg, fg = railHover, t.Text
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond})).TextColor(fg)
	return b.Children(func() { pressedIcon(c, b, iconClear, 18) })
}

// sideResizer is the strip along the panel's left edge, panelW wide, that
// the pointer drags to size it; a double click puts back the default. It
// reports whether it is pressed, as the panel then follows the pointer
// rather than slides.
func (vw *videoWindow) sideResizer(c *ui.Context, panelW float32) bool {
	return resizeSide(c, vw.app, panelW)
}

// resizeSide is sideResizer's strip, for any window's side panel.
func resizeSide(c *ui.Context, a *App, panelW float32) bool {
	strip := ui.Box(c.Key("side-resizer")).Absolute().Left(0).Top(0).Bottom(0).Width(8).ZIndex(10).
		Cursor(ui.CursorResizeEW).Label("侧栏宽度分隔条")
	if strip.DoubleClicked() {
		a.sideW = 0
		a.savePrefsSoon()
	} else if dx, _, ok := strip.Dragged(); ok && dx != 0 {
		a.sideW = min(max(panelW-dx, sideMinW), sideMaxW)
		a.savePrefsSoon()
	}
	return strip.Pressed()
}

// hasParts is whether the video has more than one part, or a collection,
// for the 选集 tab.
func (vw *videoWindow) hasParts() bool {
	d := vw.detail
	return d != nil && (len(d.Parts) > 1 || d.Series != "" || len(d.SeriesItems) > 0)
}

func (vw *videoWindow) infoView(c *ui.Context) {
	d := vw.detail
	ui.Scroll(c.Key("info")).Grow(1).Padding(16).Gap(16).Children(func() {
		if d == nil {
			ui.Spinner(c)
			return
		}
		// What it is: its title, and under it how much it was watched and
		// when, in one quiet line.
		ui.Column(c).Gap(8).Children(func() {
			title := ui.Text(c, d.Title).FontWeight(700).FontSize(17).LineHeight(1.45).Selectable()
			if d.Desc != "" && strings.Contains(d.Desc, strings.TrimSpace(d.Title)) {
				title.MaxLines(3) // 抖音的标题就是简介开头，全文在下面的简介卡里
			}
			infoMeta(c, d)
		})
		vw.authorRow(c, d)
		if vw.hasActions() {
			vw.actionBar(c)
		} else {
			vw.statGrid(c, d.Stats)
		}
		vw.descCard(c, d)
	})
}

// infoMeta is a video's views, danmaku and when it came out, each a small
// grey icon or word and its count, in one line.
func infoMeta(c *ui.Context, d *vod.Detail) {
	t := c.Theme()
	ui.Row(c).Wrap().Gap(14).AlignItems(ui.Center).TextColor(t.TextMuted).Children(func() {
		item := func(icon *ui.SVG, n int64) {
			if n <= 0 {
				return
			}
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icon).Size(15, 15)
				ui.Text(c, count(n)).FontSize(12).FontFeatures("tnum").TextColor(t.TextMuted).SingleLine()
			})
		}
		item(iconViews, d.Stats.Views)
		item(iconDanmaku, d.Stats.Danmaku)
		if when := published(d.Video); when != "" {
			ui.Text(c, when+" 发布").FontSize(12).FontFeatures("tnum").TextColor(t.TextMuted).SingleLine()
		}
	})
}

// descLines is how many lines of a video's words show till it is unfolded.
const descLines = 4

// descCard is the video's words, folded to descLines when long, and its
// tags, on a surface card; nothing when it has neither.
func (vw *videoWindow) descCard(c *ui.Context, d *vod.Detail) {
	t := c.Theme()
	desc := strings.TrimSpace(d.Desc)
	if desc == strings.TrimSpace(d.Title) {
		desc = ""
	}
	if desc == "" && len(d.Tags) == 0 {
		return
	}
	open := vw.descOpen == d.ID
	long := strings.Count(desc, "\n") >= descLines || len([]rune(desc)) > 110
	ui.Column(c.Key("desc")).Padding(14).Gap(12).Radius(12).Background(t.Surface).Children(func() {
		if desc != "" {
			txt := vw.descWords(c, d, desc)
			if long && !open {
				txt.MaxLines(descLines).Ellipsis("…")
			}
		}
		if len(d.Tags) > 0 && (open || !long) {
			ui.Row(c).Wrap().Gap(6).Children(func() {
				for _, tag := range d.Tags {
					vw.tagChip(c, tag)
				}
			})
		}
		if long {
			icon, label := iconChevronDown, "展开"
			if open {
				icon, label = iconCollapse, "收起"
			}
			b := ui.ButtonBase(c.Key("desc-fold")).Height(24).Radius(pillRadius).Padding(0, 8).Center().
				AlignSelf(ui.Center).Cursor(ui.CursorPointer).Label(label).Tooltip(label).TextColor(t.TextMuted).Transition(hoverFade)
			if b.Hovered() {
				b.Background(t.SurfaceHover).TextColor(t.Text)
			}
			b.Children(func() { ui.Icon(c, icon).Size(16, 16) })
			if b.Clicked() {
				if open {
					vw.descOpen = ""
				} else {
					vw.descOpen = d.ID
				}
			}
		}
	})
}

// descWords are a description's words: its @mentions open the person's
// page beside the video, its #topics search and its links open.
func (vw *videoWindow) descWords(c *ui.Context, d *vod.Detail, desc string) ui.Element {
	t := c.Theme()
	ink := t.Text.Alpha(0.86)
	toks := wordTokens(wordsOf{text: desc, links: d.Links, topics: true})
	if !slices.ContainsFunc(toks, token.goes) {
		return ui.Text(c, desc).FontSize(13).LineHeight(1.65).TextColor(ink).Selectable()
	}
	return vw.richWords(c, desc, toks, wordStyle{size: 13, lineHeight: 1.65, ink: ink, link: vw.linkInk(c), mention: t.Text,
		topic: vw.linkInk(c), author: vw.openAuthor}).Selectable()
}

// tagChip is one of a video's tags; a click searches it in the browser.
func (vw *videoWindow) tagChip(c *ui.Context, tag string) {
	t := c.Theme()
	tg := ui.Text(c.Key("tag-"+tag), "#"+tag).FontSize(12).TextColor(t.TextMuted).Padding(4, 10).Radius(pillRadius).
		Background(t.SurfaceHover).Cursor(ui.CursorPointer).Transition(hoverFade)
	if tg.Hovered() {
		tg.Background(t.SurfacePressed).TextColor(t.Text)
	}
	tg.OnClick(func() {
		vw.st.query = tag
		vw.st.feed = len(vw.st.p.Feeds())
		vw.app.submitSearch(vw.st)
		for i, x := range vw.app.vods {
			if x == vw.st {
				vw.app.selectVOD(i)
			}
		}
		vw.app.win.Focus()
	})
}

var iconChevronRight = svgIcon(`<path d="M10 7l5 5-5 5"/>`)

// authorRow is the author's avatar, name and fans, a click opening their
// page, then the button that follows them.
func (vw *videoWindow) authorRow(c *ui.Context, d *vod.Detail) {
	t := c.Theme()
	vw.loadUploader(d.Author)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		au := ui.Row(c.Key("author")).Grow(1).Shrink(1).Padding(6).Margin(0, 0, 0, -6).Gap(12).Radius(12).AlignItems(ui.Center).
			Cursor(ui.CursorPointer).Label("作者主页").Tooltip("作者主页").Transition(hoverFade)
		bg := t.SurfaceHover.Alpha(0)
		if au.Hovered() {
			bg = t.SurfaceHover
		}
		au.Background(bg).OnClick(func() { vw.openAuthor(d.Author) }).Children(func() {
			face := func() {
				ui.Box(c).Size(42, 42).Radius(21).Shrink(0).Clip().Background(t.SurfaceHover).Center().Children(func() {
					if !avatarImage(c, d.Author.Avatar, 42) {
						ui.Text(c, firstRune(d.Author.Name)).FontSize(16).FontWeight(700).TextColor(t.TextMuted)
					}
				})
			}
			// On air, marked so; a click still opens their page, whose avatar takes you to their room.
			if pr := vw.uploader; pr != nil && pr.ID == d.Author.ID && vw.app.onAirRoom(vw.st.p.ID(), pr) != "" {
				onAirFace(c, 42, face)
			} else {
				face()
			}
			ui.Column(c).Grow(1).Shrink(1).Gap(3).Children(func() {
				ui.Text(c, d.Author.Name).FontSize(14).FontWeight(700).SingleLine().Ellipsis("…")
				if pr := vw.uploader; pr != nil && pr.ID == d.Author.ID && pr.Fans > 0 {
					sub := count(pr.Fans) + " 粉丝"
					if pr.Videos > 0 {
						sub += " · " + count(pr.Videos) + " 个作品"
					}
					ui.Text(c, sub).FontSize(12).FontFeatures("tnum").TextColor(t.TextMuted).SingleLine().Ellipsis("…")
				}
			})
		})
		vw.followButton(c, d.Author)
	})
}

// loadUploader reads the counts of the author of the video showing, once
// per author, for authorRow.
func (vw *videoWindow) loadUploader(au vod.Author) {
	if au.ID == "" || vw.uploaderFor == au.ID {
		return
	}
	vw.uploaderFor = au.ID
	p, ctx, update := vw.st.p, vw.context(), vw.win.Update
	go func() {
		pr, err := p.Profile(ctx, au.ID)
		if err != nil {
			return
		}
		update(func() {
			if vw.uploaderFor == au.ID {
				vw.uploader = &pr
			}
		})
	}()
}

// stat is a count and its name, as a statCard shows it.
type stat struct {
	label string
	n     int64
}

// statGrid is the video's counts the platform gives.
func (vw *videoWindow) statGrid(c *ui.Context, s vod.Stats) {
	var all []stat
	for _, x := range []stat{{"播放", s.Views}, {"弹幕", s.Danmaku}, {"点赞", s.Likes}, {"评论", s.Comments},
		{"投币", s.Coins}, {"收藏", s.Favorites}, {"分享", s.Shares}} {
		if x.n > 0 {
			all = append(all, x)
		}
	}
	statCard(c, all)
}

// statCard is counts four to a row on a surface card: the number over its
// name.
func statCard(c *ui.Context, all []stat) {
	if len(all) == 0 {
		return
	}
	t := c.Theme()
	const per = 4
	ui.Column(c).Padding(12, 4).Gap(12).Radius(10).Background(t.Surface).Children(func() {
		for i := 0; i < len(all); i += per {
			ui.Row(c).Children(func() {
				for j := i; j < i+per; j++ {
					col := ui.Column(c).Grow(1).Basis(0).AlignItems(ui.Center).Gap(2)
					if j >= len(all) {
						continue // keeps the columns of a short last row in line
					}
					col.Children(func() {
						ui.Text(c, count(all[j].n)).FontSize(15).FontWeight(700).FontFeatures("tnum").SingleLine()
						ui.Text(c, all[j].label).FontSize(11).TextColor(t.TextMuted).SingleLine()
					})
				}
			})
		}
	})
}

func (vw *videoWindow) partsView(c *ui.Context) {
	d := vw.detail
	if d == nil {
		ui.Column(c).Grow(1).Center().Children(func() { ui.Spinner(c) })
		return
	}
	vw.loadSeries(d)
	if len(d.Parts) <= 1 && len(d.SeriesItems) == 0 && d.Series == "" {
		emptyState(c, "parts-empty", iconEmptyVideo, "这个视频只有一个分P")
		return
	}
	ui.Scroll(c.Key("parts")).Grow(1).Padding(4, 8, 16).Gap(2).Children(func() {
		if len(d.Parts) > 1 {
			partsHead(c, "分P", fmt.Sprintf("%d", len(d.Parts)), "")
			for i, p := range d.Parts {
				if partRow(c, "part-"+p.ID, i+1, p.Title, p.Duration, i == vw.part) && i != vw.part {
					vw.load(i, 0, -1)
				}
			}
		}
		if d.Series == "" {
			return
		}
		n := ""
		if len(d.SeriesItems) > 0 {
			n = fmt.Sprintf("%d", len(d.SeriesItems))
		}
		partsHead(c, "合集", n, d.Series)
		if len(d.SeriesItems) == 0 {
			ui.Row(c).Padding(16).Center().Children(func() { ui.Spinner(c) })
			return
		}
		for _, v := range d.SeriesItems {
			cur := v.ID == vw.video.ID
			vw.app.playCard(seriesRow(c, v, cur), shareURL(vw.st.p.ID(), v.ID), func() {
				if !cur {
					vw.app.openVideo(vw.st, fixedList(d.SeriesItems), v)
				}
			})
		}
	})
}

// partsHead heads a list of the 选集 tab: its name 15/700 and faint count,
// then what it is called, if it is a collection.
func partsHead(c *ui.Context, name, n, sub string) {
	ui.Column(c).Padding(14, 8, 8).Gap(3).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Baseline).Children(func() {
			ui.Text(c, name).FontSize(15).FontWeight(700)
			if n != "" {
				ui.Text(c, n).FontSize(13).FontFeatures("tnum").TextColor(inksOf(c).faint)
			}
		})
		if sub != "" {
			ui.Text(c, sub).FontSize(12).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…")
		}
	})
}

// partRow is a part of a multi-part video: its number in a square, near
// white with a play mark on the one playing, then its title and length.
// It reports a click.
func partRow(c *ui.Context, key string, n int, title string, length time.Duration, cur bool) bool {
	t := c.Theme()
	row := ui.Row(c.Key(key)).Padding(8).Gap(12).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Label(title).AccessSelected(cur).Transition(hoverFade)
	hovered := row.Hovered()
	switch {
	case cur:
		row.Background(t.Surface)
	case hovered:
		row.Background(t.SurfaceHover)
	default:
		row.Background(t.SurfaceHover.Alpha(0))
	}
	row.Children(func() {
		sq := ui.Box(c).Size(28, 28).Radius(6).Shrink(0).Center()
		switch {
		case cur:
			sq.Background(t.Accent).TextColor(t.AccentText).Children(func() {
				ui.Icon(c, iconPlay).Size(12, 12)
			})
		default:
			bg := t.Surface
			if hovered {
				bg = t.SurfacePressed
			}
			sq.Background(bg).Children(func() {
				ui.Text(c, fmt.Sprintf("%d", n)).FontSize(12).FontWeight(700).FontFeatures("tnum").TextColor(t.TextMuted)
			})
		}
		ink, w := t.TextMuted, 400
		switch {
		case cur:
			ink, w = t.Text, 700
		case hovered:
			ink = t.Text
		}
		ui.Text(c, title).FontSize(13).FontWeight(w).TextColor(ink).LineHeight(1.4).MaxLines(2).Ellipsis("…").Grow(1).Shrink(1)
		if length > 0 {
			ui.Text(c, clock(length)).FontSize(12).FontFeatures("tnum").TextColor(inksOf(c).faint).Shrink(0)
		}
	})
	return row.Clicked()
}

// seriesRow is a video of a collection: a 16:9 picture with its length,
// its title and plays beside; the one playing on surface, its picture
// dimmed under a play mark. It is the row, for its click.
func seriesRow(c *ui.Context, v vod.Video, cur bool) ui.Element {
	t := c.Theme()
	row := ui.Row(c.Key("series-" + v.ID)).Padding(6).Gap(12).Radius(8).Cursor(ui.CursorPointer).
		Label(v.Title).AccessSelected(cur).Transition(hoverFade)
	hovered := row.Hovered()
	switch {
	case cur:
		row.Background(t.Surface)
	case hovered:
		row.Background(t.SurfaceHover)
	default:
		row.Background(t.SurfaceHover.Alpha(0))
	}
	row.Children(func() {
		ui.Box(c).Size(112, 63).Shrink(0).Radius(6).Clip().Background(t.Surface).Children(func() {
			cover(c, v.Cover, hovered && !cur)
			if cur {
				ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Background(colScrim).IgnoreInput(true).Children(func() {
					ui.Box(c).Size(26, 26).Radius(13).Background(t.Accent).TextColor(t.AccentText).Center().Children(func() {
						ui.Icon(c, iconPlay).Size(12, 12)
					})
				})
			} else if v.Duration > 0 {
				badge(c, clock(v.Duration)).Absolute().Right(4).Bottom(4)
			}
		})
		ui.Column(c).Grow(1).Shrink(1).Gap(6).PaddingTop(2).Children(func() {
			ink, w := t.TextMuted, 400
			switch {
			case cur:
				ink, w = t.Text, 700
			case hovered:
				ink = t.Text
			}
			ui.Text(c, v.Title).FontSize(13).FontWeight(w).TextColor(ink).LineHeight(1.4).MaxLines(2).Ellipsis("…")
			ui.Row(c).Gap(4).AlignItems(ui.Center).TextColor(inksOf(c).faint).Children(func() {
				switch {
				case cur:
					ui.Text(c, "正在播放").FontSize(11).FontWeight(700).TextColor(t.TextMuted)
				case v.Views > 0:
					ui.Icon(c, iconViews).Size(13, 13)
					ui.Text(c, count(v.Views)).FontSize(11).FontFeatures("tnum").TextColor(inksOf(c).faint)
				}
			})
		})
	})
	return row
}

// loadSeries reads d's collection, which a vod.SeriesLoader's Detail
// leaves out, the first time the 选集 tab shows it.
func (vw *videoWindow) loadSeries(d *vod.Detail) {
	sl, ok := vw.st.p.(vod.SeriesLoader)
	if !ok || d.Series == "" || len(d.SeriesItems) > 0 || vw.seriesFor == d {
		return
	}
	vw.seriesFor = d
	id, ctx := d.ID, vw.context()
	go func() {
		vs, err := sl.SeriesItems(ctx, id)
		if err != nil {
			log.Printf("%s series: %v", id, err)
		}
		vw.win.Update(func() {
			d.SeriesItems = vs
			if len(vs) == 0 {
				d.Series = "" // no spinner forever: the collection is gone, or did not come
			}
		})
	}()
}

// relatedView is the related videos: while they come, shapes where they
// will be, gently breathing; then the rows, rising in one after another
// as the shapes fade; or why none came, and a retry.
func (vw *videoWindow) relatedView(c *ui.Context) {
	t := c.Theme()
	vw.loadRelated()
	switch {
	case !vw.relDone:
		relatedSkeleton(c)
		return
	case vw.relErr != nil && len(vw.related) == 0:
		emptyState(c, "rel-error", iconEmptyError, humanErr(vw.relErr), func() {
			vw.app.retryButton(c, vw.st, "rel-retry", vw.relErr, func() {
				vw.win.Update(func() { vw.relLoaded, vw.relDone, vw.relErr = false, false, nil })
			}, "重试")
		})
		return
	case len(vw.related) == 0:
		emptyState(c, "rel-empty", iconEmptyVideo, "暂时没有相关推荐")
		return
	}
	if vw.relShown.IsZero() {
		vw.relShown = c.Now()
	}
	since := c.Now().Sub(vw.relShown)
	if since < relatedComing {
		c.AnimationFrame()
	}
	ui.Scroll(c.Key("related")).Grow(1).Padding(8).Gap(4).Children(func() {
		for i, v := range vw.related {
			row := ui.Row(c.Key("rel-" + v.ID)).Gap(10).Padding(6).Radius(10).Cursor(ui.CursorPointer).Transition(hoverFade)
			if k := relatedIn(since, i); k < 1 {
				row.Opacity(k).Translate(0, 10*(1-k))
			}
			if row.Hovered() {
				row.Background(t.SurfaceHover)
			}
			vw.app.playCard(row, shareURL(vw.st.p.ID(), v.ID), func() { vw.app.openVideo(vw.st, fixedList(vw.related), v) }).Children(func() {
				ui.Box(c).Size(136, 76).Shrink(0).Radius(8).Clip().Background(t.Surface).Children(func() {
					netPic(c, v.Cover, netimage.Options{MaxSide: 320}).Fill()
					if v.Duration > 0 {
						badge(c, clock(v.Duration)).Absolute().Right(4).Bottom(4)
					}
				})
				ui.Column(c).Grow(1).Shrink(1).MinHeight(76).Gap(4).Children(func() {
					ui.Text(c, v.Title).FontSize(13).FontWeight(700).LineHeight(1.4).MaxLines(2).Ellipsis("…")
					ui.Box(c).Grow(1)
					ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
						if v.Author.Name != "" && vw.st.p.ID() == "bilibili" {
							upTag(c)
						}
						ui.Text(c, v.Author.Name).FontSize(12).TextColor(t.TextMuted).Shrink(1).SingleLine().Ellipsis("…")
					})
					ui.Row(c).Gap(10).AlignItems(ui.Center).TextColor(t.TextMuted).Children(func() {
						for _, s := range []struct {
							icon *ui.SVG
							n    int64
						}{{iconViews, v.Views}, {iconDanmaku, v.Danmaku}} {
							if s.n <= 0 {
								continue
							}
							ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
								ui.Icon(c, s.icon).Size(13, 13)
								ui.Text(c, count(s.n)).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted).SingleLine()
							})
						}
					})
				})
			})
		}
	})
}

// The related rows come in one after another as the skeleton fades: each
// rises 10 and fades in over relatedRise, a beat after the one above,
// the rows past the ninth with it.
const (
	relatedRise     = 240 * time.Millisecond
	relatedBeat     = 35 * time.Millisecond
	relatedLastBeat = 8
	relatedComing   = relatedRise + relatedLastBeat*relatedBeat
)

// relatedIn is how far in the i-th related row is, from 0 to 1, since
// the rows showed.
func relatedIn(since time.Duration, i int) float32 {
	d := since - time.Duration(min(i, relatedLastBeat))*relatedBeat
	return smoothstep(float32(min(max(d, 0), relatedRise)) / float32(relatedRise))
}

// relatedSkeletonRows is how many rows the skeleton shows.
const relatedSkeletonRows = 8

// relatedSkeleton stands for the related videos while they come: a
// picture's and lines' shapes where each row will be, breathing slowly
// from dim to less, and fading as the rows come in over it.
func relatedSkeleton(c *ui.Context) {
	t := c.Theme()
	// A breath every 1.6 s, between 0.45 and 1.
	phase := float64(c.Now().UnixMilli()%1600) / 1600
	breath := float32(0.725 + 0.275*math.Cos(2*math.Pi*phase))
	c.AnimationFrame()
	ui.Column(c.Key("rel-skel")).Grow(1).Padding(8).Gap(4).IgnoreInput(true).Label("正在加载").Opacity(breath).
		Transition(ui.ElementTransition{Colors: true, Duration: 200 * time.Millisecond, Exit: &ui.Motion{Opacity: 0}}).Children(func() {
		for i := range relatedSkeletonRows {
			ui.Row(c).Gap(10).Padding(6).Children(func() {
				ui.Box(c).Size(136, 76).Shrink(0).Radius(8).Background(t.Surface)
				ui.Column(c).Grow(1).Shrink(1).MinHeight(76).Gap(8).PaddingTop(2).Children(func() {
					ui.Box(c).Height(12).WidthPercent(92).Radius(4).Background(t.Surface)
					ui.Box(c).Height(12).WidthPercent([]float32{58, 72, 46, 64}[i%4]).Radius(4).Background(t.Surface)
					ui.Box(c).Grow(1)
					ui.Box(c).Height(10).Width(72).Radius(4).Background(t.Surface)
					ui.Box(c).Height(10).Width(96).Radius(4).Background(t.Surface)
				})
			})
		}
	})
}
