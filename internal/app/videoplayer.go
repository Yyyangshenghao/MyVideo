package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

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

	detail     *vod.Detail
	part       int
	stream     vod.Stream
	cand       int
	quality    string // the chosen quality's name, for the Select
	player     *streamPlayer
	danmaku    *danmakuLayer
	status     string
	err        error
	muted      bool
	volume     float64
	speed      float64 // how fast it plays, but while → is held
	sidebar    bool
	side       int         // 0 简介 1 选集 2 评论 3 相关
	author     *authorPage // the uploader's page the side panel shows over its tabs; nil: the tabs
	authorPos  ui.ScrollState
	reported   time.Time
	comments   commentList
	related    []vod.Video
	relLoaded  bool
	seriesFor  *vod.Detail // the detail whose collection was asked for (vod.SeriesLoader)
	ix         interactState
	swipe      *swipeQueue // the list the window steps through, for a Swiper; nil: one video
	embed      *swipePane  // the browser's swipe page it plays in, with win the browser's; nil: a window of its own
	capOpen    string      // the swiped video whose caption is unfolded
	seq        int         // the order it opened in, for 播放窗口
	hud        hud
	refocus    bool    // give the focus back to the picture, which a side tab took, for ↑ ↓
	hudHeld    bool    // the pointer is on the controls, or a danmaku is being typed
	typing     bool    // a danmaku is being typed: the letters are its
	fwdHeld    bool    // → is down: let go soon it seeks, held it plays at boostSpeed
	boost      bool    // → is held: plays at boostSpeed until it is let go of
	boostSpeed float64 // how fast it plays while → is held
	wheel      speedWheel
	bar        barState
	surface    nativeSurface // where its picture's layer shows, in a window of its own
	pip        pipState      // 小窗: what it was before

	ctx    context.Context    // the window's: its reads beside the video end with it
	cancel context.CancelFunc // the video's load in flight
	done   context.CancelFunc // ends ctx, as the window closes

	nextAt       time.Time // when the next video plays, the video having ended (autoplay.go)
	nextCanceled bool      // 取消连播 was clicked: it stays ended
}

type commentList struct {
	items   []vod.Comment
	next    string
	started bool
	loading bool
	err     error
	newest  bool
	total   int64
	limited bool
	gen     int
	target  vod.Target              // what the comments are on: an episode of a season has its own
	threads map[string]*replyThread // the replies opened, by the comment they answer
	pos     ui.ScrollState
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
	a.videos[key] = vw
	vw.win = mygo.NewWindow(inPlaceOf(old, framed(mygo.WindowOptions{
		Title:           v.Title,
		Width:           1240,
		Height:          720,
		MinWidth:        640,
		MinHeight:       400,
		BackgroundColor: "#000000",
		Content:         ui.View(vw.view),
	}, 48))) // the picture runs to the top: the title bar is the HUD's
	watchFrame(vw.win)
	vw.seq = a.track(vw)
	vw.win.OnClosed(func() {
		if vw.done != nil {
			vw.done()
		}
		a.untrack(vw)
		vw.report(true)
		vw.stop()
		if vw.swipe != nil {
			vw.swipe.closeWarm()
		}
		if a.videos[key] == vw {
			delete(a.videos, key)
		}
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
	ctx, cancel := context.WithCancel(context.Background())
	vw.cancel = cancel
	vw.err = nil
	if !sameStream {
		vw.status = "正在读取视频…"
	}
	p, videoID, detail, stream := vw.st.p, vw.video.ID, vw.detail, vw.stream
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
			vw.win.Update(func() {
				if ctx.Err() != nil {
					return // the window went on to another video
				}
				vw.detail, vw.video = detail, detail.Video
				vw.setTitle(detail.Title)
			})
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
		vw.win.Update(func() {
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
			pl, err := openMedia(cctx, c.URL, c.Options, true, vw.embed == nil)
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
			vw.win.Update(func() {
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
		vw.danmaku = newDanmakuLayer(vw.context(), vw.st.p, partID, &vw.app.danmaku, vw.win.Update)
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
	if sw := vw.embed; sw != nil && sw.shown != vw.app.frame {
		sw.resume = true // the browser went to another page meanwhile: play on its return
	} else {
		pl.Play()
	}
	vw.player, vw.cand, vw.status = pl, cand, ""
	vw.nextAt, vw.nextCanceled = time.Time{}, false
	vw.reported = time.Now()
}

// frameWin is the window whose frame vw draws, nil when it plays in the
// browser's swipe page.
func (vw *videoWindow) frameWin() *mygo.Window {
	if vw.embed != nil {
		return nil
	}
	return vw.win
}

func (vw *videoWindow) setTitle(s string) {
	if vw.embed == nil {
		vw.win.SetTitle(s)
	}
}

func (vw *videoWindow) setStatus(s string) { vw.win.Update(func() { vw.status = s }) }

func (vw *videoWindow) fail(ctx context.Context, err error) {
	if ctx.Err() != nil {
		return
	}
	if errors.Is(err, vod.ErrLoginRequired) {
		err = errors.New("需要登录才能观看")
	}
	vw.win.Update(func() { vw.err, vw.status = err, "" })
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
	c.SetTheme(playerTheme)
	if vw.embed == nil {
		vw.app.watch(vw)
	}
	vw.surface.begin(vw.win)
	defer vw.surface.end()
	vw.surface.background(c, colSidebar)
	// The root is clear for the picture's layer; the widgets in it, their
	// menus and tooltips, take appTheme as ever.
	ui.Themed(c, appTheme).Fill().Background(ui.Transparent).Children(func() {
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
			vw.stage(c)
			if vw.sidebar {
				vw.side_(c)
			}
		})
	})
	vw.keys(c)
}

// keys are the player's keys, wherever the focus is in its window.
func (vw *videoWindow) keys(c *ui.Context) {
	b := &vw.bar
	c.OnWindowShortcut(0, ui.KeyLeft, func() { vw.nudge(-5 * time.Second) })
	// → let go of at once seeks; held, the video plays fast until it is.
	c.OnWindowShortcut(0, ui.KeyRight, func() {
		if !c.ShortcutRepeated() {
			vw.fwdHeld = true
			return
		}
		if vw.fwdHeld && !vw.boost && vw.player != nil && !vw.player.Paused() && !vw.player.Ended() {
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
	if vw.win.IsFullScreen() && vw.embed == nil {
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
	c.OnWindowShortcut(0, ui.KeyBracketLeft, func() { vw.stepSpeed(-1) })
	c.OnWindowShortcut(0, ui.KeyBracketRight, func() { vw.stepSpeed(1) })
	c.OnWindowShortcut(0, ui.KeyEqual, func() { vw.setSpeed(1, true) })
}

// stage is the picture filling what the side panel leaves, with the title
// and the controls over it while the pointer moves.
func (vw *videoWindow) stage(c *ui.Context) {
	pl := vw.player
	stage := ui.Box(c.Key("stage")).Grow(1).Shrink(1).Center().Clip().TabStop(false)
	if vw.refocus {
		vw.refocus = false
		stage.Focus()
	}
	hold := pl == nil || pl.Paused() || pl.Ended() || vw.hudHeld
	shown := vw.hud.show(c, stage, hold)
	if vw.embed == nil {
		trafficLights(vw.win, shown)
	}
	if !shown {
		stage.Cursor(ui.CursorNone)
	}
	stage.Children(func() {
		vw.picture(c)
		// With the side panel open, the window's buttons are at its top.
		var win *mygo.Window
		if !vw.sidebar {
			win = vw.frameWin()
		}
		hudTop(c, shown, win, vw.embed == nil, func() {
			title := vw.video.Title
			if vw.detail != nil && vw.detail.Title != "" {
				title = vw.detail.Title
			}
			if vw.swipe == nil { // a swiped video says it in its caption
				hudTitle(c, title)
			}
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				if vw.swipe == nil && vw.detail != nil && vw.detail.Author.Name != "" {
					ui.Text(c, vw.detail.Author.Name).FontSize(12).TextColor(colOnMediaMuted).Shrink(1).SingleLine().Ellipsis("…")
				}
				if vw.detail != nil && len(vw.detail.Parts) > 1 {
					p := vw.detail.Parts[vw.part]
					ui.Text(c, fmt.Sprintf("P%d %s", vw.part+1, p.Title)).FontSize(12).TextColor(colOnMediaMuted).Shrink(1).SingleLine().Ellipsis("…")
				}
				if q := vw.swipe; q != nil && len(q.list.items) > 0 {
					ui.Text(c, fmt.Sprintf("%d / %d", q.idx+1, len(q.list.items))).FontSize(12).FontFeatures("tnum").TextColor(colOnMediaMuted).Shrink(0)
				}
			})
		}, func() {
			if vw.embed == nil {
				windowActions(c, vw.app, vw.win, vw)
			}
		})
		if vw.swipe != nil && vw.player != nil {
			vw.swipeCaption(c, shown)
			vw.thinProgress(c, shown)
			vw.actionRail(c)
		}
		bottom := fade(hudBottom(c), shown)
		vw.hudHeld = bottom.Hovered() || vw.typing || vw.bar.held()
		bottom.Children(func() { vw.controls(c) })
		vw.bar.flashView(c)
		vw.speedView(c)
		vw.noticeView(c)
	})
}

// picture is the video with the danmaku over it, or what keeps it.
func (vw *videoWindow) picture(c *ui.Context) {
	pl := vw.player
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
	if vw.surface.picture(c, pl).OnClick(vw.togglePlay).DoubleClicked() {
		vw.toggleFull()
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
		vw.danmaku.view(c, pl.Position(), !pl.Paused())
	}
	if pl.Seeking() {
		ui.Spinner(c).Absolute()
	}
	if !pl.Paused() {
		vw.report(false)
	}
}

// toggleFull goes in and out of full screen: the browser's swipe page, or
// the window of its own.
func (vw *videoWindow) toggleFull() {
	if vw.embed != nil {
		vw.embed.toggleFull()
	} else {
		vw.win.ToggleFullScreen()
	}
}

func (vw *videoWindow) togglePlay() {
	pl := vw.player
	if pl == nil {
		return
	}
	switch {
	case pl.Ended():
		pl.Seek(0)
		pl.Play()
		vw.bar.say(iconPlay, "")
	case pl.Paused():
		pl.Play()
		vw.bar.say(iconPlay, "")
	default:
		pl.Pause()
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
		} else if vw.detail != nil && len(vw.detail.Parts) > 1 {
			base += 34
		}
		fit := newBarFit(b, base)
		showDm := vw.danmaku != nil && fit.take(38)
		showQuality := len(vw.stream.Qualities) > 0 && fit.take(84)
		showSpeed := fit.take(60)
		showInput := showDm && fit.take(196)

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
		if iconButton(c.Key("sidebar"), iconSidebar, "侧栏", &vw.sidebar).Clicked() {
			vw.sidebar = !vw.sidebar
		}
		label := "全屏（F）"
		if vw.embed != nil {
			label = "全屏（F，Esc 退出）"
		}
		if iconButton(c.Key("full"), iconFullScreen, label, nil).Clicked() {
			vw.toggleFull()
		}
	})
}

// setSound plays the video muted or not, at volume.
func (vw *videoWindow) setSound(muted bool, volume float64) {
	vw.app.rememberSound(muted, volume)
	if pl := vw.player; pl != nil {
		pl.SetMuted(muted)
		pl.SetVolume(volume)
	}
}

func (vw *videoWindow) toggleDanmaku() {
	if vw.danmaku == nil {
		return
	}
	vw.danmaku.on = !vw.danmaku.on
	vw.bar.sayDanmaku(vw.danmaku.on)
}

func (vw *videoWindow) nudge(d time.Duration) {
	vw.hud.poke(time.Now())
	if pl := vw.player; pl != nil {
		pl.Seek(max(0, pl.Position()+d))
		if d > 0 {
			vw.bar.say(iconSeekFwd, fmt.Sprintf("+%d 秒", int(d/time.Second)))
		} else {
			vw.bar.say(iconSeekBack, fmt.Sprintf("−%d 秒", int(-d/time.Second)))
		}
	}
}

// side_ is the panel beside the picture.
func (vw *videoWindow) side_(c *ui.Context) {
	ui.Column(c.Key("side")).Width(340).Background(appTheme.Background).Children(func() {
		if ownControls && vw.embed == nil && !vw.win.IsFullScreen() {
			// The window's buttons take the title bar; the tabs go under it.
			ui.Row(c).Height(44).Shrink(0).Padding(0, 8).AlignItems(ui.Center).DragWindow().Children(func() {
				ui.Spacer(c)
				windowControls(c, vw.win)
			})
		}
		if vw.author != nil {
			vw.authorSide(c, vw.author)
			return
		}
		// 选集 shows only with more than one part or a collection.
		names := []string{"简介", "选集", "评论", "相关"}
		shown := []int{0, 1, 2, 3}
		if !vw.hasParts() {
			names, shown = []string{"简介", "评论", "相关"}, []int{0, 2, 3}
			if vw.side == 1 {
				vw.side = 0
			}
		}
		ui.Row(c).Height(48).Shrink(0).Padding(0, 12).AlignItems(ui.Stretch).DragWindow().Children(func() {
			at := 0
			for i, side := range shown {
				if side == vw.side {
					at = i
				}
			}
			if tabs(c, "side-tab", "侧栏", &at, names...) {
				vw.side = shown[at]
				if vw.swipe != nil {
					// The tabs would take ↑ ↓ from the swiping.
					vw.refocus = true
					c.After(time.Millisecond)
				}
			}
		})
		ui.Divider(c)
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

// hasParts is whether the video has more than one part, or a collection,
// for the 选集 tab.
func (vw *videoWindow) hasParts() bool {
	d := vw.detail
	return d != nil && (len(d.Parts) > 1 || d.Series != "" || len(d.SeriesItems) > 0)
}

func (vw *videoWindow) infoView(c *ui.Context) {
	t := c.Theme()
	d := vw.detail
	ui.Scroll(c.Key("info")).Grow(1).Padding(14).Gap(10).Children(func() {
		if d == nil {
			ui.Spinner(c)
			return
		}
		title := ui.Text(c, d.Title).FontWeight(700).FontSize(16).LineHeight(1.4).Selectable()
		desc := d.Desc != "" && d.Desc != d.Title
		if desc && strings.Contains(d.Desc, strings.TrimSpace(d.Title)) {
			title.MaxLines(3) // 抖音的标题就是简介开头，全文在下面的简介卡里
		}
		vw.authorRow(c, d)
		vw.statGrid(c, d.Stats)
		vw.actions(c)
		when := published(d.Video)
		if !desc && len(d.Tags) == 0 {
			if when != "" {
				ui.Text(c, "发布于 "+when).FontSize(12).TextColor(t.TextMuted)
			}
			return
		}
		ui.Column(c).Padding(12).Gap(8).Radius(10).Background(t.Surface).Children(func() {
			if when != "" {
				ui.Text(c, "发布于 "+when).FontSize(12).FontWeight(700).TextColor(t.TextMuted)
			}
			if desc {
				ui.Text(c, d.Desc).FontSize(13).LineHeight(1.6).Selectable()
			}
			if len(d.Tags) > 0 {
				ui.Row(c).Wrap().Gap(6).Children(func() {
					for _, tag := range d.Tags {
						tg := ui.Text(c.Key("tag-"+tag), "#"+tag).FontSize(12).Padding(4, 10).Radius(pillRadius).Background(t.SurfaceHover).Cursor(ui.CursorPointer).Transition(hoverFade)
						if tg.Hovered() {
							tg.Background(t.SurfacePressed)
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
				})
			}
		})
	})
}

var iconChevronRight = svgIcon(`<path d="M10 7l5 5-5 5"/>`)

// authorRow is the author's avatar and name; a click opens their videos.
func (vw *videoWindow) authorRow(c *ui.Context, d *vod.Detail) {
	t := c.Theme()
	au := ui.Row(c.Key("author")).Padding(8).Gap(10).Radius(10).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("作者主页").Transition(hoverFade)
	bg := t.SurfaceHover.Alpha(0)
	if au.Hovered() {
		bg = t.SurfaceHover
	}
	au.Background(bg).OnClick(func() { vw.openAuthor(d.Author) }).Children(func() {
		if d.Author.Avatar != "" {
			netimage.Image(c, d.Author.Avatar, netimage.Options{MaxSide: 96}).Size(40, 40).Radius(20).Shrink(0)
		}
		ui.Column(c).Grow(1).Shrink(1).Gap(2).Children(func() {
			ui.Text(c, d.Author.Name).FontSize(14).FontWeight(700).SingleLine().Ellipsis("…")
			ui.Text(c, "查看作者主页").FontSize(12).TextColor(t.TextMuted).SingleLine()
		})
		ui.Icon(c, iconChevronRight).Size(18, 18).Shrink(0).TextColor(t.TextMuted)
	})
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
			vw.app.playOnClick(seriesRow(c, v, cur), func() {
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
				ui.Text(c, n).FontSize(13).FontFeatures("tnum").TextColor(colFaint)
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
			ui.Text(c, clock(length)).FontSize(12).FontFeatures("tnum").TextColor(colFaint).Shrink(0)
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
			ui.Row(c).Gap(4).AlignItems(ui.Center).TextColor(colFaint).Children(func() {
				switch {
				case cur:
					ui.Text(c, "正在播放").FontSize(11).FontWeight(700).TextColor(t.TextMuted)
				case v.Views > 0:
					ui.Icon(c, iconViews).Size(13, 13)
					ui.Text(c, count(v.Views)).FontSize(11).FontFeatures("tnum").TextColor(colFaint)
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

func (vw *videoWindow) loadComments() {
	cl := &vw.comments
	if cl.loading || cl.started && cl.next == "" {
		return
	}
	cl.loading, cl.err = true, nil
	gen, cursor, newest, target := cl.gen, cl.next, cl.newest, cl.target
	p, ctx := vw.st.p, vw.context()
	go func() {
		cp, err := p.Comments(ctx, target, cursor, newest)
		vw.win.Update(func() {
			if gen != cl.gen {
				return
			}
			cl.loading, cl.started = false, true
			if err != nil {
				cl.err, cl.next = err, ""
				return
			}
			cl.items = append(cl.items, cp.Comments...)
			cl.next, cl.total, cl.limited = cp.Next, cp.Total, cp.Limited
		})
	}()
}

func (vw *videoWindow) relatedView(c *ui.Context) {
	t := c.Theme()
	vw.loadRelated()
	ui.Scroll(c.Key("related")).Grow(1).Padding(8).Gap(4).Children(func() {
		if vw.related == nil {
			ui.Spinner(c)
			return
		}
		for _, v := range vw.related {
			row := ui.Row(c.Key("rel-" + v.ID)).Gap(8).Padding(6).Radius(8).Cursor(ui.CursorPointer)
			if row.Hovered() {
				row.Background(t.SurfaceHover)
			}
			vw.app.playOnClick(row, func() { vw.app.openVideo(vw.st, fixedList(vw.related), v) }).Children(func() {
				ui.Box(c).Size(128, 72).Shrink(0).Radius(6).Background(t.Surface).Children(func() {
					netimage.Image(c, v.Cover, netimage.Options{MaxSide: 320}).Fill().Radius(6)
					if v.Duration > 0 {
						badge(c, clock(v.Duration)).Absolute().Right(4).Bottom(4)
					}
				})
				ui.Column(c).Grow(1).Shrink(1).Gap(4).Children(func() {
					ui.Text(c, v.Title).FontSize(13).FontWeight(700).MaxLines(2).Ellipsis("…")
					ui.Text(c, v.Author.Name).FontSize(11).TextColor(t.TextMuted).SingleLine()
					ui.Text(c, "▶ "+count(v.Views)).FontSize(11).TextColor(t.TextMuted)
				})
			})
		}
	})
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
