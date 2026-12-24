package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

const (
	candidateTimeout = 15 * time.Second
	reportEvery      = 15 * time.Second
)

// videoWindow is one video in a window of its own, with its parts,
// danmaku, comments and related videos beside it.
type videoWindow struct {
	app   *App
	st    *vodState
	key   string
	video vod.Video
	win   *mygo.Window
	post  func(func()) // act's in place of win's Update, for a test to run what it posts

	detail      *vod.Detail
	part        int
	stream      vod.Stream
	cand        int
	quality     string // the chosen quality's name, for the Select
	player      *streamPlayer
	danmaku     *danmakuLayer
	status      string
	loadAt      time.Time // when its cover first showed as it loads, for spinnerAfter
	err         error
	muted       bool
	volume      float64
	speed       float64 // how fast it plays, but while → is held
	sidebar     bool
	stageWas    stageFollow // what stageSlides saw of the frame before
	sideMoves   sideMoves   // the side panel's views shown last, for sideViews
	side        int         // 0 简介 1 选集 2 评论 3 相关
	author      *authorPage // the uploader's page the side panel shows over its tabs; nil: the tabs
	authorPos   ui.ScrollState
	uploader    *vod.Profile // the counts of the author of the video showing, for 简介
	uploaderFor string       // the author they were asked for
	descOpen    string       // the video whose words 简介 shows unfolded
	reported    time.Time
	comments    commentList
	related     []vod.Video
	relLoaded   bool
	relDone     bool        // the related videos came, or did not (relErr)
	relErr      error       // why they did not
	relShown    time.Time   // when the related rows first showed, for relatedEnter
	seriesFor   *vod.Detail // the detail whose collection was asked for (vod.SeriesLoader)
	ix          interactState
	swipe       *swipeQueue // the list the window steps through, for a Swiper; nil: one video
	embed       *swipePane  // the browser's swipe page it plays in, with win the browser's; nil: a window of its own
	paged       *swipePane  // the pages of the list in a window of its own, which the wheel turns; nil: one video, or embed has them
	capOpen     string      // the swiped video whose caption is unfolded
	viewer      picViewer   // a comment's pictures, opened over the window
	drag        stageDrag   // a press on the stage, as it drags
	album       *albumShow  // a 图文 post showing in place of a stream (album.go); nil for a video
	room        *swipeRoom  // the room on air showing, its stream in player (swipelive.go); nil for a video
	seq         int         // the order it opened in, for 播放窗口
	hud         hud
	refocus     bool    // give the focus back to the picture, which a side tab took, for ↑ ↓
	hudHeld     bool    // the pointer is on the controls, or a danmaku is being typed
	typing      bool    // a danmaku is being typed: the letters are its
	fwdHeld     bool    // → is down: let go soon it seeks, held it plays at boostSpeed
	boost       bool    // → is held: plays at boostSpeed until it is let go of
	boostSpeed  float64 // how fast it plays while → is held
	wheel       speedWheel
	bar         barState
	surface     nativeSurface // where its picture's layer shows, in a window of its own
	pip         pipState      // 小窗: what it was before

	ctx    context.Context    // the window's: its reads beside the video end with it
	cancel context.CancelFunc // the video's load in flight
	done   context.CancelFunc // ends ctx, as the window closes

	parked      *parkedVideo // its player was let go of out of sight (park); nil otherwise
	startPaused bool         // what is opening is to stay paused (unparkPaused)

	nextAt       time.Time // when the next video plays, the video having ended (autoplay.go)
	nextCanceled bool      // 取消连播 was clicked: it stays ended
}

type commentList struct {
	items    []vod.Comment
	next     string
	started  bool
	loading  bool
	err      error
	newest   bool
	total    int64
	limited  bool
	gen      int
	target   vod.Target              // what the comments are on: an episode of a season has its own
	threads  map[string]*replyThread // the replies opened, by the comment they answer
	branches map[string]int          // how many of the talk under a reply show, by its ID
	lineAt   map[string]time.Time    // the rows under the comments shown, by key, and when their line comes down to them (lineGrowth)
	likes    map[string]commentLike  // the likes given or taken back here, by comment ID, over what was read
	pos      ui.ScrollState

	searchHint, searchWord string // the word to search atop them (大家都在搜), once asked
	searchAsked            bool

	verified bool // a check was passed for its last read (autoVerify)
}

// openVideo plays v in a window of its own, or, for a Swiper, in the
// platform's one window that steps through l (nil: v alone).
func (a *App) openVideo(st *vodState, l *videoList, v vod.Video) {
	a.pauseSwipes()
	if _, ok := st.p.(vod.Swiper); ok {
		a.openSwipe(st, l, v)
		return
	}
	key := st.p.ID() + "/" + v.ID
	if vw := a.videos[key]; vw != nil && !vw.win.IsDestroyed() {
		vw.win.Focus()
		return
	}
	a.newVideoWindow(st, key, v, nil)
}

func (a *App) newVideoWindow(st *vodState, key string, v vod.Video, swipe *swipeQueue) *videoWindow {
	old := a.windowToReplace()
	vw := &videoWindow{app: a, st: st, key: key, video: v, volume: a.volume(), muted: a.sound.Muted, speed: a.speed(), boostSpeed: boostDefault, sidebar: true, status: "正在读取视频…", swipe: swipe}
	if swipe != nil {
		vw.paged = &swipePane{a: a, st: st, vw: vw}
	}
	a.videos[key] = vw
	vw.win = mygo.NewWindow(inPlaceOf(old, framed(mygo.WindowOptions{
		Title:           v.Title,
		Width:           1240,
		Height:          720,
		MinWidth:        int(videoLeast.w),
		MinHeight:       int(videoLeast.h),
		BackgroundColor: "#000000",
		Content:         ui.View(vw.view),
	}, hudBarH))) // the picture runs to the top: the title bar is the HUD's
	watchFrame(vw.win)
	vw.seq = a.track(vw)
	vw.win.OnClosed(func() {
		if vw.done != nil {
			vw.done()
		}
		a.untrack(vw)
		vw.report(true)
		vw.stop()
		vw.closeRoom()
		if vw.swipe != nil {
			vw.swipe.closeWarm()
		}
		if a.videos[key] == vw {
			delete(a.videos, key)
		}
		a.playerClosed()
	})
	takePlace(old, vw.win)
	vw.load(0, 0, -1)
	return vw
}

func (vw *videoWindow) stop() {
	if vw.cancel != nil {
		vw.cancel()
		vw.cancel = nil
	}
	if vw.album != nil {
		vw.album.close()
		vw.album = nil
	}
	if vw.player != nil {
		vw.player.Close()
		vw.player = nil
	}
}

func (vw *videoWindow) partID() string {
	if vw.detail == nil || vw.part >= len(vw.detail.Parts) {
		return ""
	}
	return vw.detail.Parts[vw.part].ID
}

// load plays part at quality (0: 默认清晰度 of 设置; pinnedAuto: the
// platform's own pick), from candidate cand on, at pos (< 0: where the
// account left it).
func (vw *videoWindow) load(part, quality int, pos time.Duration) {
	vw.loadFrom(part, quality, pos, 0, false)
}

func (vw *videoWindow) loadFrom(part, quality int, pos time.Duration, cand int, sameStream bool) {
	vw.report(false)
	vw.stop()
	vw.parked, vw.startPaused = nil, false
	ctx, cancel := context.WithCancel(context.Background())
	vw.cancel = cancel
	vw.err = nil
	if !sameStream {
		vw.status = "正在读取视频…"
		vw.loadAt = time.Time{} // stillView stamps it, on the UI's clock
	}
	if vw.video.LiveRoom != "" { // a room on air plays in its place (swipelive.go)
		vw.loadRoom(ctx, cand, sameStream)
		return
	}
	vw.closeRoom()
	p, videoID, detail, stream := vw.st.p, vw.video.ID, vw.detail, vw.stream
	if n, ok := p.(vod.ShownNoter); ok {
		n.Shown(videoID) // now, not once it plays: swiped past while it loads, it was shown too
	}
	auto, pref := quality == 0, vw.app.qualityFor(vw.st.p.ID())
	if !auto {
		pref = "" // chosen in the bar: that one
	}
	if quality == pinnedAuto {
		quality = 0
	}
	if q := vw.swipe; q != nil && !sameStream && cand == 0 && auto {
		if r := q.takeWarm(videoID); r != nil {
			vw.adopt(r) // opened ahead (swipe.go): it plays at once
			return
		}
		if r := q.opening(videoID); r != nil {
			// Being opened ahead: wait for it rather than open it twice.
			r.then = func() {
				if ctx.Err() != nil {
					return // the window went on meanwhile: it stays ready for it
				}
				if r := q.takeWarm(videoID); r != nil {
					vw.adopt(r)
				} else {
					delete(q.ready, videoID)
					vw.loadFrom(part, quality, pos, cand, false)
				}
			}
			return
		}
	}
	fresh := detail == nil && part == 0 && pos < 0 && vw.embed == nil // just opened: go on where it was left
	go func() {
		var err error
		if detail == nil {
			if detail, err = p.Detail(ctx, videoID); err != nil {
				vw.fail(ctx, err)
				return
			}
			if len(detail.Parts) == 0 {
				vw.fail(ctx, errors.New("视频没有可播放的分P"))
				return
			}
			vw.update(func() {
				if ctx.Err() != nil {
					return // the window went on to another video
				}
				vw.detail, vw.video = detail, detail.Video
				vw.setTitle(detail.Title)
			})
		}
		if detail.Album != nil { // a 图文 post: its pictures, no stream
			vw.update(func() {
				if ctx.Err() == nil {
					vw.startAlbum(detail.Album)
				}
			})
			return
		}
		var left time.Duration // where 观看记录 has it left, when the platform says not
		if fresh {
			lpart, lpos := vw.app.watchLog.resume(p.ID(), videoID)
			for i, pt := range detail.Parts {
				if lpart != "" && pt.ID == lpart {
					part, left = i, lpos
				}
			}
		}
		part = min(max(part, 0), len(detail.Parts)-1)
		partID := detail.Parts[part].ID
		if !sameStream {
			if stream, err = openStreamAt(ctx, p, videoID, partID, quality, pref); err != nil {
				vw.fail(ctx, err)
				return
			}
		}
		vw.update(func() {
			if ctx.Err() == nil {
				vw.useStream(part, partID, stream)
			}
		})
		if pos < 0 {
			pos = 0
			r := stream.Resume
			if r <= 0 {
				r = left
			}
			if r > 5*time.Second && (stream.Duration == 0 || r < stream.Duration-watchedTail) {
				pos = r
			}
		}
		for i := cand; i < len(stream.Candidates); i++ {
			c := stream.Candidates[i]
			vw.setStatus(fmt.Sprintf("正在缓冲（%s，线路 %d/%d）…", stream.Quality.Name, i+1, len(stream.Candidates)))
			cctx, ccancel := context.WithTimeout(ctx, candidateTimeout)
			pl, err := openMedia(cctx, c.URL, c.Options, true, true)
			ccancel()
			if ctx.Err() != nil {
				if pl != nil {
					pl.Close()
				}
				return
			}
			if err != nil {
				log.Printf("%s candidate %d: %v", vw.key, i+1, err)
				continue
			}
			vw.update(func() {
				if ctx.Err() != nil {
					pl.Close()
					return
				}
				vw.play(pl, i, pos)
			})
			return
		}
		vw.fail(ctx, errors.New("所有线路都无法播放"))
	}()
}

// adopt plays r, a video of the list opened ahead.
func (vw *videoWindow) adopt(r *readyVideo) {
	vw.detail, vw.video = r.detail, r.detail.Video
	vw.setTitle(r.detail.Title)
	vw.useStream(0, r.detail.Parts[0].ID, r.stream)
	vw.play(r.pl, r.cand, 0)
}

// useStream notes stream as what plays part partID, with its danmaku.
func (vw *videoWindow) useStream(part int, partID string, stream vod.Stream) {
	if vw.danmaku == nil || vw.danmaku.partID != partID {
		on := vw.danmaku == nil && vw.embed == nil && !vw.app.danmaku.Hide || vw.danmaku != nil && vw.danmaku.on // Douyin's own page shows none
		vw.danmaku = newDanmakuLayer(vw.context(), vw.st.p, partID, &vw.app.danmaku, vw.update)
		vw.danmaku.on = on
	}
	vw.part, vw.stream, vw.quality = part, stream, stream.Quality.Name
}

// play plays pl, of the stream's candidate cand, from pos (0: where it is).
func (vw *videoWindow) play(pl *streamPlayer, cand int, pos time.Duration) {
	pl.SetMuted(vw.muted)
	pl.SetVolume(vw.volume)
	pl.SetSpeed(min(vw.speed, pl.MaxSpeed()))
	if pos > 0 {
		pl.Seek(pos)
	}
	if sw := vw.embed; sw != nil && sw.own == nil && sw.shown != vw.app.frame {
		sw.resume = true // the browser went to another page meanwhile: play on its return
	} else {
		pl.Play()
	}
	if vw.startPaused {
		pl.Pause()
		vw.startPaused = false
	}
	vw.player, vw.cand, vw.status = pl, cand, ""
	vw.nextAt, vw.nextCanceled = time.Time{}, false
	vw.reported = time.Now()
}

// pane is the pages vw is one of, which the wheel and a drag turn: its
// swipe page's, or a swiping window's own. nil: there is no other video to
// go to.
func (vw *videoWindow) pane() *swipePane {
	if vw.embed != nil {
		return vw.embed
	}
	return vw.paged
}

// surf is where vw's picture's layer shows: its window's, or its swipe page's.
func (vw *videoWindow) surf() *nativeSurface {
	if vw.embed != nil {
		return vw.embed.surf()
	}
	return &vw.surface
}

// frameWin is the window whose frame vw draws, nil when it plays in the
// browser's swipe page.
func (vw *videoWindow) frameWin() *mygo.Window {
	if vw.embed != nil && vw.embed.own == nil {
		return nil
	}
	return vw.win
}

func (vw *videoWindow) setTitle(s string) {
	if vw.embed == nil && vw.win != nil { // a test's has none
		vw.win.SetTitle(s)
	}
}

func (vw *videoWindow) setStatus(s string) { vw.update(func() { vw.status = s }) }

func (vw *videoWindow) fail(ctx context.Context, err error) {
	if ctx.Err() != nil {
		return
	}
	if errors.Is(err, vod.ErrLoginRequired) {
		err = errors.New("需要登录才能观看")
	}
	vw.update(func() { vw.err, vw.status = err, "" })
}

// report tells the platform where the account left the part, at most
// every reportEvery unless now.
func (vw *videoWindow) report(now bool) {
	pl := vw.player
	if pl == nil || vw.detail == nil || (!now && time.Since(vw.reported) < reportEvery) {
		return
	}
	vw.reported = time.Now()
	p, id, part, at := vw.st.p, vw.video.ID, vw.partID(), pl.Position()
	vw.noteWatched(part, at, pl.Duration())
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := p.ReportProgress(ctx, id, part, at); err != nil {
			log.Printf("%s progress: %v", id, err)
		}
	}()
}

// noteWatched puts the video in 观看记录, left at at of part. A video
// swiped past in the browser is noted only once watched a while.
func (vw *videoWindow) noteWatched(part string, at, dur time.Duration) {
	if vw.embed != nil && at < 10*time.Second {
		return
	}
	if dur <= 0 {
		dur = vw.stream.Duration
	}
	v := vw.video
	vw.app.watchLog.note(watchEntry{
		Platform: vw.st.p.ID(), ID: v.ID, Title: v.Title, Cover: v.Cover,
		User: v.Author.Name, UserID: v.Author.ID, Avatar: v.Author.Avatar,
		Part: part, Pos: at, Dur: dur,
	})
}

func (vw *videoWindow) view(c *ui.Context) {
	devFrame("视频窗口")
	vw.app.fitContent(c, videoLeast)
	centerLights(c, vw.win, hudBarH)
	c.SetTheme(playerTheme)
	if vw.embed == nil {
		vw.app.watch(vw)
	}
	vw.surface.begin(vw.win)
	defer vw.surface.end()
	vw.surface.background(c, colSidebar)
	// The root is clear for the picture's layer; the widgets in it, their
	// menus and tooltips, take the platform's theme.
	ui.Themed(c, mediaTheme(vw.st.p.ID())).Fill().Background(ui.Transparent).Children(func() {
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
			if vw.paged != nil {
				vw.paged.pages(c, false)
			} else {
				vw.stage(c)
			}
			if vw.sidebar {
				vw.side_(c)
			}
		})
		vw.dialogs(c)
	})
	if vw.paged != nil && vw.swipe.idx < len(vw.swipe.list.items) {
		vw.paged.settle(c)
	}
	vw.keys(c)
}

// dialogs are what opens over the window: the picture viewer, dark as the
// picture's stage, and the coin sheet, in the app's theme.
func (vw *videoWindow) dialogs(c *ui.Context) {
	id := vw.st.p.ID()
	ui.Themed(c, mediaTheme(id)).Absolute().Background(ui.Transparent).Children(func() { vw.picViewerView(c) })
	ui.Themed(c, themeFor(id)).Absolute().Background(ui.Transparent).Children(func() { vw.coinSheetView(c) })
}

// keys are the player's keys, wherever the focus is in its window.
func (vw *videoWindow) keys(c *ui.Context) {
	b := &vw.bar
	if vw.embed == nil { // the browser's swipe page has the browser's
		vw.app.devKeys(c)
	}
	c.OnWindowShortcut(0, ui.KeyLeft, func() { vw.nudge(-5 * time.Second) })
	// → let go of at once seeks; held, the video plays fast until it is.
	c.OnWindowShortcut(0, ui.KeyRight, func() {
		if !c.ShortcutRepeated() {
			vw.fwdHeld = true
			return
		}
		if vw.fwdHeld && !vw.boost && vw.room == nil && vw.player != nil && !vw.player.Paused() && !vw.player.Ended() {
			vw.startBoost()
		}
	})
	if vw.fwdHeld && !c.KeyDown(ui.KeyRight) {
		vw.fwdHeld = false
		if vw.boost {
			vw.stopBoost()
		} else {
			vw.nudge(5 * time.Second)
		}
	}
	if vw.frameWin() != nil && vw.win.IsFullScreen() {
		c.OnWindowShortcut(0, ui.KeyEscape, func() { vw.win.SetFullScreen(false) })
	}
	switch {
	case vw.boost: // ↑ ↓ are how fast while → is held
		c.OnWindowShortcut(0, ui.KeyUp, func() { vw.stepSpeed(1) })
		c.OnWindowShortcut(0, ui.KeyDown, func() { vw.stepSpeed(-1) })
	case vw.swipe != nil:
		c.OnWindowShortcut(0, ui.KeyUp, func() { vw.step(-1) })
		c.OnWindowShortcut(0, ui.KeyDown, func() { vw.step(1) })
	default:
		c.OnWindowShortcut(0, ui.KeyUp, func() { vw.hud.poke(time.Now()); nudgeVolume(b, &vw.muted, &vw.volume, 0.1, vw.setSound) })
		c.OnWindowShortcut(0, ui.KeyDown, func() { vw.hud.poke(time.Now()); nudgeVolume(b, &vw.muted, &vw.volume, -0.1, vw.setSound) })
	}
	if vw.typing {
		return // the letters are the danmaku's
	}
	c.OnWindowShortcut(0, ui.KeySpace, vw.togglePlay)
	c.OnWindowShortcut(0, ui.KeyM, func() { toggleMute(b, &vw.muted, &vw.volume, vw.setSound) })
	c.OnWindowShortcut(0, ui.KeyF, vw.toggleFull)
	c.OnWindowShortcut(0, ui.KeyD, vw.toggleDanmaku)
	if vw.embed == nil { // the browser's swipe page is no window to shrink
		pipKeys(c, vw)
	}
	if vw.room != nil {
		return // a room plays live, at its own speed
	}
	c.OnWindowShortcut(0, ui.KeyBracketLeft, func() { vw.stepSpeed(-1) })
	c.OnWindowShortcut(0, ui.KeyBracketRight, func() { vw.stepSpeed(1) })
	c.OnWindowShortcut(0, ui.KeyEqual, func() { vw.setSpeed(1, true) })
}

// stage is the picture filling what the side panel leaves, with the title
// and the controls over it while the pointer moves.
func (vw *videoWindow) stage(c *ui.Context) {
	pl := vw.player
	stage := ui.Box(c.Key("stage")).Bind(&stageFocus).Grow(1).Shrink(1).Center().Clip().TabStop(false)
	if vw.swipe == nil && vw.stageSlides(c) { // swiped, the scroll holding the pages narrows instead
		stage.Transition(stageMotion)
	}
	if vw.refocus {
		vw.refocus = false
		stage.Focus()
	}
	hold := vw.hudHeld
	switch {
	case vw.album != nil:
		hold = hold || vw.album.paused || vw.album.navHot
	case pl == nil || pl.Paused() || pl.Ended():
		hold = true
	}
	shown := vw.hud.show(c, stage, hold)
	if vw.frameWin() != nil {
		trafficLights(vw.win, shown)
	}
	if !shown {
		stage.Cursor(ui.CursorNone)
	}
	sb := stage.Bounds() // a drag where nothing else takes it, as on a video still opening
	stage.HandleInput(func(ev ui.InputEvent) bool { return vw.stageInput(ev, sb.W, sb.H) })
	stage.Children(func() {
		vw.picture(c)
		// With the side panel open, the window's buttons are at its top.
		var win *mygo.Window
		if !vw.sidebar {
			win = vw.frameWin()
		}
		buttons := hudTop(c, shown, win, vw.frameWin() != nil, func() {
			title := vw.video.Title
			if vw.detail != nil && vw.detail.Title != "" {
				title = vw.detail.Title
			}
			if vw.swipe == nil { // a swiped video says it in its caption
				hudTitle(c, title)
			}
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				// A swiped room's live badge stays where this would be.
				if vw.swipe == nil || vw.room == nil && vw.video.LiveRoom == "" {
					hudPlatform(c, vw.st.p.ID(), vw.st.p.Name())
				}
				if vw.swipe == nil && vw.detail != nil && vw.detail.Author.Name != "" {
					hudDot(c)
					ui.Text(c, vw.detail.Author.Name).FontSize(12).TextColor(colOnMediaMuted).Shrink(1).SingleLine().Ellipsis("…")
				}
				if vw.detail != nil && len(vw.detail.Parts) > 1 {
					p := vw.detail.Parts[vw.part]
					hudDot(c)
					ui.Text(c, fmt.Sprintf("P%d %s", vw.part+1, p.Title)).FontSize(12).TextColor(colOnMediaMuted).Shrink(1).SingleLine().Ellipsis("…")
				}
			})
		}, func() {
			switch {
			case vw.embed == nil:
				windowActions(c, vw.app, vw.win, vw)
			case vw.embed.own != nil: // 刷视频窗口: no small window of its own
				if iconButton(c.Key("home"), iconHome, "放回主窗口", nil).Clicked() {
					vw.app.dockBack(vw.embed)
				}
				top := vw.win.IsAlwaysOnTop()
				if iconButton(c.Key("top"), iconPin, "置顶", &top).Clicked() {
					vw.win.SetAlwaysOnTop(!top)
				}
			}
		})
		overlay := false // the pointer on the caption or the rail keeps them, as on the controls
		switch {
		case vw.room != nil && vw.player != nil:
			overlay = vw.roomCaption(c, shown)
			overlay = vw.roomRail(c, shown, stage.Bounds().H) || overlay
		case vw.video.LiveRoom != "": // its card says who streams
		case vw.swipe != nil && (vw.player != nil || vw.album != nil):
			overlay = vw.swipeCaption(c, shown)
			overlay = vw.actionRail(c, shown, stage.Bounds().H) || overlay
		}
		bottom, visible := fadeShows(hudBottom(c), shown)
		vw.hudHeld = overlay || bottom.Hovered() || vw.typing || vw.bar.held()
		if visible { // faded out, its clock would redraw the window for nothing
			bottom.Children(func() { vw.controls(c) })
		}
		switch {
		case vw.room != nil:
			vw.room.chat.hov.avoid(buttons, hudControls(bottom, shown))
		case vw.danmaku != nil:
			vw.danmaku.hov.avoid(buttons, hudControls(bottom, shown))
		}
		vw.bar.flashView(c)
		vw.speedView(c)
		vw.noticeView(c)
	})
}

// picture is the video with the danmaku over it, or what keeps it.
func (vw *videoWindow) picture(c *ui.Context) {
	pl := vw.player
	if vw.album != nil {
		vw.albumView(c)
		return
	}
	if vw.video.LiveRoom != "" {
		vw.roomPicture(c)
		return
	}
	still := vw.swipe != nil || vw.video.Poster != ""
	if pl == nil && vw.err == nil && still {
		vw.stillView(c)
		return
	}
	if pl == nil {
		stageWait(c, vw.video.Cover, func() {
			if vw.err != nil {
				stageError(c, vw.err)
				if iconPill(c.Key("vretry"), iconReload, "重试", true).Clicked() {
					vw.detail = nil
					vw.load(vw.part, 0, -1)
				}
				return
			}
			ui.Spinner(c)
			ui.Text(c, vw.status).TextColor(colOnMediaMuted)
		})
		return
	}
	vw.stagePicture(vw.surf().picture(c, pl, !vw.hud.shown))
	if still {
		vw.coverUntilShown(c, pl)
	}
	if vw.starved(pl) {
		return
	}
	if err := pl.Err(); err != nil {
		// This line failed: go on from the next at the same place.
		log.Printf("%s candidate %d: %v", vw.key, vw.cand+1, err)
		if vw.cand+1 < len(vw.stream.Candidates) {
			vw.loadFrom(vw.part, 0, pl.Position(), vw.cand+1, true)
		} else {
			vw.stop()
			vw.err = fmt.Errorf("播放中断：%s", humanErr(err))
		}
		return
	}
	if vw.swipe != nil {
		vw.preloadNext()
		if vw.app.smooth && pl.stalling() {
			c.After(500 * time.Millisecond) // to open more once it moves on
		}
	}
	if pl.Ended() {
		if vw.detail != nil && vw.part+1 < len(vw.detail.Parts) {
			vw.load(vw.part+1, 0, 0)
			return
		}
		if vw.swipe != nil && vw.step(1) {
			return
		}
		vw.endedView(c, pl)
		return
	}
	if vw.danmaku != nil {
		vw.danmaku.view(c, pl.Position, func() bool { return !pl.Paused() }, dmHost{vw.app, vw.say, vw.surf()})
	}
	if pl.Seeking() {
		ui.Spinner(c).Absolute()
	}
	if !pl.Paused() {
		vw.report(false)
	}
}

// spinnerAfter is how long a video opening shows only its cover before a
// spinner says it is still loading: one opened ahead, or quickly, comes in
// with nothing flashing over its cover.
const spinnerAfter = 600 * time.Millisecond

// stillView is the stage while the video opens: its cover as the picture
// will show (stagePoster), the very one its swipe page showed while
// scrolling in, and a spinner once it takes long.
func (vw *videoWindow) stillView(c *ui.Context) {
	stagePoster(c, vw.video)
	if vw.app.smooth {
		vw.preloadNext() // those after it need not wait for it
	}
	if vw.loadAt.IsZero() {
		vw.loadAt = c.Now()
	}
	if wait := spinnerAfter - c.Now().Sub(vw.loadAt); wait > 0 {
		c.After(wait)
		return
	}
	// On a pill of its own, to read on any cover without shading it whole.
	ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Padding(24).IgnoreInput(true).Children(func() {
		ui.Column(c).Gap(10).AlignItems(ui.Center).Padding(14, 18, 14, 18).Radius(12).Background(ui.RGBA(0, 0, 0, 0.55)).Children(func() {
			ui.Spinner(c)
			ui.Text(c, vw.status).TextColor(colOnMedia)
		})
	})
}

// toggleFull goes in and out of full screen: the browser's swipe page, or
// the window of its own.
func (vw *videoWindow) toggleFull() {
	if vw.embed != nil && vw.embed.own == nil {
		vw.embed.toggleFull()
	} else {
		vw.win.ToggleFullScreen()
	}
}

func (vw *videoWindow) togglePlay() {
	if s := vw.album; s != nil {
		if s.paused {
			s.play(s.now())
			vw.bar.say(iconPlay, "")
		} else {
			s.pause(s.now())
			vw.bar.say(iconPause, "")
		}
		return
	}
	pl := vw.player
	if pl == nil {
		vw.unpark()
		return
	}
	switch {
	case pl.Ended():
		pl.Seek(0)
		pl.Play()
		vw.bar.say(iconPlay, "")
	case pl.Paused():
		vw.playOn()
		vw.bar.say(iconPlay, "")
	default:
		vw.pausePlayer()
		vw.report(true)
		vw.bar.say(iconPause, "")
	}
}

// controls are the progress and the bar over the bottom of the picture:
// what plays on the left, how on the right; typing a danmaku, the speed,
// the definition and the danmaku give way, in that order, as it narrows.
func (vw *videoWindow) controls(c *ui.Context) {
	pl := vw.player
	b := &vw.bar
	if vw.album != nil {
		vw.albumControls(c)
		return
	}
	if vw.video.LiveRoom != "" {
		vw.roomControls(c)
		return
	}
	var pos, dur time.Duration
	if pl != nil {
		pos, dur = pl.Position(), pl.Duration()
	}
	if dur <= 0 {
		dur = vw.stream.Duration
	}
	seekBar(c, b, pos, dur, pl != nil, func(at time.Duration) {
		if vw.player != nil {
			vw.player.Seek(at)
		}
	})
	vw.typing = false
	barRow(c, b, func() {
		// Always: play, the time, the volume, the side panel, full screen,
		// and stepping through the list or the parts.
		base := float32(38 + 8 + 104 + 34*3 + 4*7)
		if vw.swipe != nil {
			base += 34 * 2
		}
		if vw.embed != nil && vw.embed.own == nil {
			base += 34 * 2 // 独立播放窗口, 独立窗口
		} else if vw.detail != nil && len(vw.detail.Parts) > 1 {
			base += 34
		}
		fit := newBarFit(b, base)
		showDm := vw.danmaku != nil && fit.take(38)
		showDmSet := showDm && fit.take(38)
		showQuality := len(vw.stream.Qualities) > 0 && fit.take(84)
		showSpeed := fit.take(60)
		showInput := showDm && fit.take(196+barIconInset)

		if barPlay(c, pl != nil && !pl.Paused() && !pl.Ended()).Disabled(pl == nil).Clicked() {
			vw.togglePlay()
		}
		vw.swipeButtons(c)
		if vw.detail != nil && len(vw.detail.Parts) > 1 {
			if iconButton(c.Key("next-part"), iconNext, "下一P", nil).Disabled(vw.part+1 >= len(vw.detail.Parts)).Clicked() {
				vw.load(vw.part+1, 0, 0)
			}
		}
		barTime(c, b.shown(pos, dur), dur)
		if showDm {
			barGap(c)
			if barDanmaku(c.Key("dm"), vw.danmaku.on).Clicked() {
				vw.toggleDanmaku()
			}
			if showDmSet {
				barDanmakuSettings(c, vw.app, &vw.bar)
			}
			if showInput {
				vw.typing = vw.danmakuInput(c)
			}
		}
		ui.Spacer(c)
		if showQuality {
			names := make([]string, 0, len(vw.stream.Qualities))
			for _, q := range vw.stream.Qualities {
				names = append(names, q.Name)
			}
			if o := barPick(c, "vquality", "清晰度", vw.quality, names, &b.qualityOpen); o != "" && o != vw.quality {
				for _, q := range vw.stream.Qualities {
					if q.Name == o {
						vw.quality = o
						at := time.Duration(0)
						if pl != nil {
							at = pl.Position()
						}
						id := q.ID
						if id == 0 {
							id = pinnedAuto
						}
						vw.load(vw.part, id, at)
					}
				}
			}
		}
		if showSpeed {
			vw.speedMenu(c)
		}
		barVolume(c, b, &vw.muted, &vw.volume, vw.setSound)
		vw.barTail(c)
	})
}

// barTail ends the control bar: the side panel, 独立窗口 and full screen.
func (vw *videoWindow) barTail(c *ui.Context) {
	if iconButton(c.Key("sidebar"), iconSidebar, "侧栏", &vw.sidebar).Clicked() {
		vw.sidebar = !vw.sidebar
	}
	if sw := vw.embed; sw != nil && sw.own == nil {
		if iconButton(c.Key("pop-out"), iconWindows, "在独立窗口中播放", nil).Clicked() {
			vw.app.win.Update(func() { vw.app.popOut(sw) }) // after this frame, which still builds what plays
		}
	}
	label := "全屏（F）"
	if vw.embed != nil {
		label = "全屏（F，Esc 退出）"
	}
	if iconButton(c.Key("full"), iconFullScreen, label, nil).Clicked() {
		vw.toggleFull()
	}
}

// setSound plays the video muted or not, at volume.
func (vw *videoWindow) setSound(muted bool, volume float64) {
	vw.app.rememberSound(muted, volume)
	if s := vw.album; s != nil && s.music != nil {
		s.music.SetMuted(muted)
		s.music.SetVolume(volume)
	}
	if pl := vw.player; pl != nil {
		pl.SetMuted(muted)
		pl.SetVolume(volume)
	}
}

func (vw *videoWindow) toggleDanmaku() {
	if rm := vw.room; rm != nil {
		rm.chat.on = !rm.chat.on
		vw.bar.sayDanmaku(rm.chat.on)
		return
	}
	if vw.danmaku == nil {
		return
	}
	vw.danmaku.on = !vw.danmaku.on
	vw.bar.sayDanmaku(vw.danmaku.on)
}

func (vw *videoWindow) nudge(d time.Duration) {
	if vw.album != nil { // ← →: the picture before or after
		if d < 0 {
			vw.stepAlbum(-1)
		} else {
			vw.stepAlbum(1)
		}
		return
	}
	vw.hud.poke(time.Now())
	if pl := vw.player; pl != nil && vw.room == nil { // a room plays live: nowhere to seek to
		pl.Seek(max(0, pl.Position()+d))
		if d > 0 {
			vw.bar.say(iconSeekFwd, fmt.Sprintf("+%d 秒", int(d/time.Second)))
		} else {
			vw.bar.say(iconSeekBack, fmt.Sprintf("−%d 秒", int(-d/time.Second)))
		}
	}
}

// context is the window's context, which its reads beside the video use:
// comments, related videos, the collection, danmaku. It ends as the window
// closes; the browser's swipe page's never does.
func (vw *videoWindow) context() context.Context {
	if vw.ctx == nil {
		vw.ctx, vw.done = context.WithCancel(context.Background())
	}
	return vw.ctx
}
