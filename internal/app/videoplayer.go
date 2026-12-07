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

var speeds = []string{"0.5x", "0.75x", "1.0x", "1.25x", "1.5x", "2.0x"}

// videoWindow is one video in a window of its own, with its parts,
// danmaku, comments and related videos beside it.
type videoWindow struct {
	app   *App
	st    *vodState
	key   string
	video vod.Video
	win   *mygo.Window

	detail    *vod.Detail
	part      int
	stream    vod.Stream
	cand      int
	quality   string // the chosen quality's name, for the Select
	player    *streamPlayer
	danmaku   *danmakuLayer
	status    string
	err       error
	cancel    context.CancelFunc
	muted     bool
	volume    float64
	speed     string
	seek      float64 // the slider's position in seconds
	sidebar   bool
	side      int // 0 简介 1 选集 2 评论 3 相关
	reported  time.Time
	comments  commentList
	related   []vod.Video
	relLoaded bool
	seriesFor *vod.Detail // the detail whose collection was asked for (vod.SeriesLoader)
	ix        interactState
	swipe     *swipeQueue // the list the window steps through, for a Swiper; nil: one video
	embed     *swipePane  // the browser's swipe page it plays in, with win the browser's; nil: a window of its own
	hud       hud
	refocus   bool // give the focus back to the picture, which a side tab took, for ↑ ↓
	hudHeld   bool // the pointer is on the controls, or a danmaku is being typed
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
	target  vod.Target // what the comments are on: an episode of a season has its own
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
	vw := &videoWindow{app: a, st: st, key: key, video: v, volume: 1, speed: "1.0x", sidebar: true, status: "正在读取视频…", swipe: swipe}
	a.videos[key] = vw
	vw.win = mygo.NewWindow(framed(mygo.WindowOptions{
		Title:           v.Title,
		Width:           1240,
		Height:          720,
		MinWidth:        640,
		MinHeight:       400,
		BackgroundColor: "#000000",
		Content:         ui.View(vw.view),
	}, 48)) // the picture runs to the top: the title bar is the HUD's
	watchFrame(vw.win)
	vw.win.OnClosed(func() {
		vw.report(true)
		vw.stop()
		if vw.swipe != nil {
			vw.swipe.closeWarm()
		}
		if a.videos[key] == vw {
			delete(a.videos, key)
		}
	})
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

// load plays part at quality (0: the best allowed), from candidate cand
// on, at pos (< 0: where the account left it).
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
	var warm *warmNext // the stream preloaded for it, when it is gone on to (swipe.go)
	if vw.swipe != nil && !sameStream && cand == 0 && quality == 0 {
		warm = vw.swipe.takeWarm(videoID)
	}
	go func() {
		defer func() {
			if warm != nil {
				warm.w.Close() // not taken: as after an error, or another candidate
			}
		}()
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
		part = min(max(part, 0), len(detail.Parts)-1)
		partID := detail.Parts[part].ID
		if !sameStream {
			if stream, err = p.Stream(ctx, videoID, partID, quality); err != nil {
				vw.fail(ctx, err)
				return
			}
		}
		vw.win.Update(func() {
			if ctx.Err() != nil {
				return
			}
			if vw.danmaku == nil || vw.danmaku.partID != partID {
				on := vw.danmaku == nil && vw.embed == nil || vw.danmaku != nil && vw.danmaku.on // Douyin's own page shows none
				vw.danmaku = newDanmakuLayer(p, partID, vw.win.Update)
				vw.danmaku.on = on
			}
			vw.part, vw.stream, vw.quality = part, stream, stream.Quality.Name
		})
		if pos < 0 {
			pos = 0
			if r := stream.Resume; r > 5*time.Second && (stream.Duration == 0 || r < stream.Duration-10*time.Second) {
				pos = r
			}
		}
		for i := cand; i < len(stream.Candidates); i++ {
			c := stream.Candidates[i]
			vw.setStatus(fmt.Sprintf("正在缓冲（%s，线路 %d/%d）…", stream.Quality.Name, i+1, len(stream.Candidates)))
			cctx, ccancel := context.WithTimeout(ctx, candidateTimeout)
			var pl *streamPlayer
			var err error
			if warm != nil && i == cand && c.URL == warm.url {
				w := warm.w
				warm = nil
				if pl, err = openWarm(cctx, w); err != nil {
					log.Printf("%s preloaded: %v", vw.key, err)
					w.Close()
				}
			}
			if pl == nil && cctx.Err() == nil {
				pl, err = openMedia(cctx, c.URL, c.Options, true)
			}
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
				pl.SetMuted(vw.muted)
				pl.SetVolume(vw.volume)
				pl.SetSpeed(speedOf(vw.speed))
				if pos > 0 {
					pl.Seek(pos)
				}
				if sw := vw.embed; sw != nil && sw.shown != vw.app.frame {
					sw.resume = true // the browser went to another page meanwhile: play on its return
				} else {
					pl.Play()
				}
				vw.player, vw.cand, vw.status = pl, i, ""
				vw.reported = time.Now()
			})
			return
		}
		vw.fail(ctx, errors.New("所有线路都无法播放"))
	}()
}

func speedOf(s string) float64 {
	var f float64
	if _, err := fmt.Sscanf(s, "%gx", &f); err != nil || f <= 0 {
		return 1
	}
	return f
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
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := p.ReportProgress(ctx, id, part, at); err != nil {
			log.Printf("%s progress: %v", id, err)
		}
	}()
}

func (vw *videoWindow) view(c *ui.Context) {
	c.SetTheme(appTheme)
	ui.Row(c).Fill().AlignItems(ui.Stretch).Background(colSidebar).Children(func() {
		vw.stage(c)
		if vw.sidebar {
			vw.side_(c)
		}
	})
	vw.keys(c)
}

// keys are the player's keys, wherever the focus is in its window.
func (vw *videoWindow) keys(c *ui.Context) {
	c.OnWindowShortcut(0, ui.KeySpace, vw.togglePlay)
	c.OnWindowShortcut(0, ui.KeyLeft, func() { vw.nudge(-5 * time.Second) })
	c.OnWindowShortcut(0, ui.KeyRight, func() { vw.nudge(5 * time.Second) })
	if vw.swipe != nil {
		c.OnWindowShortcut(0, ui.KeyUp, func() { vw.step(-1) })
		c.OnWindowShortcut(0, ui.KeyDown, func() { vw.step(1) })
	}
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
			hudTitle(c, title)
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				if vw.detail != nil && vw.detail.Author.Name != "" {
					ui.Text(c, vw.detail.Author.Name).FontSize(12).TextColor(colOnMediaMuted).Shrink(1).SingleLine().Ellipsis("…")
				}
				if vw.detail != nil && len(vw.detail.Parts) > 1 {
					p := vw.detail.Parts[vw.part]
					ui.Text(c, fmt.Sprintf("P%d %s", vw.part+1, p.Title)).FontSize(12).TextColor(colOnMediaMuted).Shrink(1).SingleLine().Ellipsis("…")
				}
				if q := vw.swipe; q != nil && len(q.list.videos) > 0 {
					ui.Text(c, fmt.Sprintf("%d / %d", q.idx+1, len(q.list.videos))).FontSize(12).FontFeatures("tnum").TextColor(colOnMediaMuted).Shrink(0)
				}
			})
		})
		bottom := fade(hudBottom(c), shown)
		vw.hudHeld = bottom.Hovered()
		bottom.Children(func() { vw.controls(c) })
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
				if pill(ui.PrimaryButton(c.Key("vretry"), "重试")).Clicked() {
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
	pl.view(c).OnClick(vw.togglePlay)
	if err := pl.Err(); err != nil {
		// This line failed: go on from the next at the same place.
		log.Printf("%s candidate %d: %v", vw.key, vw.cand+1, err)
		if vw.cand+1 < len(vw.stream.Candidates) {
			vw.loadFrom(vw.part, 0, pl.Position(), vw.cand+1, true)
		} else {
			vw.stop()
			vw.err = fmt.Errorf("播放中断：%v", err)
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
		ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(14).Background(colScrim).Children(func() {
			ui.Text(c, "播放结束").FontSize(17).FontWeight(700).TextColor(colOnMedia)
			if pill(ui.PrimaryButton(c.Key("replay"), "重新播放")).Clicked() {
				pl.Seek(0)
				pl.Play()
			}
		})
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

func (vw *videoWindow) togglePlay() {
	pl := vw.player
	if pl == nil {
		return
	}
	if pl.Paused() {
		pl.Play()
	} else {
		pl.Pause()
		vw.report(true)
	}
}

// controls are the progress and the buttons over the bottom of the picture.
func (vw *videoWindow) controls(c *ui.Context) {
	pl := vw.player
	var pos, dur time.Duration
	if pl != nil {
		pos, dur = pl.Position(), pl.Duration()
	}
	if dur <= 0 {
		dur = vw.stream.Duration
	}
	vw.seek = pos.Seconds()
	sl := ui.Slider(c.Key("seek"), &vw.seek, 0, max(dur.Seconds(), 1)).Label("进度").Disabled(pl == nil)
	if sl.Changed() && pl != nil {
		pl.Seek(time.Duration(vw.seek * float64(time.Second)))
	}
	ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
		if playButton(c.Key("play"), pl != nil && !pl.Paused()).Disabled(pl == nil).MarginRight(6).Clicked() {
			vw.togglePlay()
		}
		vw.swipeButtons(c)
		if vw.detail != nil && len(vw.detail.Parts) > 1 {
			if iconButton(c.Key("next-part"), iconNext, "下一P", nil).Disabled(vw.part+1 >= len(vw.detail.Parts)).Clicked() {
				vw.load(vw.part+1, 0, 0)
			}
		}
		ui.Text(c, clock(time.Duration(vw.seek*float64(time.Second)))+" / "+clock(dur)).
			FontSize(12).FontFeatures("tnum").TextColor(colOnMediaMuted).MarginLeft(8).Shrink(0)
		ui.Spacer(c)
		if vw.danmaku != nil {
			on := vw.danmaku.on
			if glyphButton(c.Key("dm"), "弹", "弹幕", &on).Clicked() {
				vw.danmaku.on = !vw.danmaku.on
			}
			if vw.danmakuInput(c) {
				vw.hudHeld = true // typing: keep the controls
			}
		}
		if n := len(vw.stream.Qualities); n > 0 {
			names := make([]string, 0, n)
			for _, q := range vw.stream.Qualities {
				names = append(names, q.Name)
			}
			if hudSelect(c.Key("vquality"), &vw.quality, names, "清晰度", 104).Changed() {
				for _, q := range vw.stream.Qualities {
					if q.Name == vw.quality {
						at := time.Duration(0)
						if pl != nil {
							at = pl.Position()
						}
						vw.load(vw.part, q.ID, at)
					}
				}
			}
		}
		if hudSelect(c.Key("speed"), &vw.speed, speeds, "倍速", 76).Changed() && pl != nil {
			pl.SetSpeed(speedOf(vw.speed))
		}
		volumeControl(c, &vw.muted, &vw.volume, func(m bool) {
			if pl != nil {
				pl.SetMuted(m)
			}
		}, func(v float64) {
			if pl != nil {
				pl.SetVolume(v)
			}
		})
		if iconButton(c.Key("sidebar"), iconSidebar, "侧栏", &vw.sidebar).Clicked() {
			vw.sidebar = !vw.sidebar
		}
		if vw.embed != nil {
			if iconButton(c.Key("full"), iconFullScreen, "全屏（Esc 退出）", nil).Clicked() {
				vw.embed.toggleFull()
			}
			return
		}
		top := vw.win.IsAlwaysOnTop()
		if iconButton(c.Key("vtop"), iconPin, "置顶", &top).Clicked() {
			vw.win.SetAlwaysOnTop(!top)
		}
		if iconButton(c.Key("full"), iconFullScreen, "全屏", nil).Clicked() {
			vw.win.ToggleFullScreen()
		}
	})
}

func (vw *videoWindow) nudge(d time.Duration) {
	vw.hud.poke(time.Now())
	if pl := vw.player; pl != nil {
		pl.Seek(max(0, pl.Position()+d))
	}
}

// side_ is the panel beside the picture.
func (vw *videoWindow) side_(c *ui.Context) {
	t := c.Theme()
	ui.Column(c.Key("side")).Width(340).Background(t.Background).Children(func() {
		if ownControls && vw.embed == nil && !vw.win.IsFullScreen() {
			// The window's buttons take the title bar; the tabs go under it.
			ui.Row(c).Height(44).Shrink(0).Padding(0, 8).AlignItems(ui.Center).DragWindow().Children(func() {
				ui.Spacer(c)
				windowControls(c, vw.win)
			})
		}
		ui.Row(c).Height(48).Shrink(0).Padding(0, 12).AlignItems(ui.Center).DragWindow().Children(func() {
			if ui.Segmented(c.Key("side-tab"), &vw.side, "简介", "选集", "评论", "相关").FillEqually().Label("侧栏").Grow(1).Changed() && vw.swipe != nil {
				// The tabs would take ↑ ↓ from the swiping.
				vw.refocus = true
				c.After(time.Millisecond)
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

func (vw *videoWindow) infoView(c *ui.Context) {
	t := c.Theme()
	d := vw.detail
	ui.Scroll(c.Key("info")).Grow(1).Padding(14).Gap(10).Children(func() {
		if d == nil {
			ui.Spinner(c)
			return
		}
		ui.Text(c, d.Title).FontWeight(700).FontSize(17).Selectable()
		au := ui.Row(c).Gap(10).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("作者主页")
		au.OnClick(func() { vw.app.showAuthor(vw.st, d.Author) }).Children(func() {
			if d.Author.Avatar != "" {
				netimage.Image(c, d.Author.Avatar, netimage.Options{MaxSide: 96}).Size(36, 36).Radius(18)
			}
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, d.Author.Name).FontWeight(700)
				ui.Text(c, "点击查看作者的视频").FontSize(11).TextColor(t.TextMuted)
			})
		})
		s := d.Stats
		if line := stats("播放", s.Views, "弹幕", s.Danmaku, "评论", s.Comments); line != "" {
			ui.Text(c, line).FontSize(12).TextColor(t.TextMuted)
		}
		if line := stats("点赞", s.Likes, "投币", s.Coins, "收藏", s.Favorites, "分享", s.Shares); line != "" {
			ui.Text(c, line).FontSize(12).TextColor(t.TextMuted)
		}
		vw.actions(c)
		if when := published(d.Video); when != "" {
			ui.Text(c, "发布于 "+when).FontSize(12).TextColor(t.TextMuted)
		}
		if d.Desc != "" && d.Desc != d.Title {
			ui.Text(c, d.Desc).FontSize(13).Selectable()
		}
		if len(d.Tags) > 0 {
			ui.Row(c).Wrap().Gap(6).Children(func() {
				for _, tag := range d.Tags {
					tg := ui.Text(c.Key("tag-"+tag), "#"+tag).FontSize(12).Padding(4, 10).Radius(pillRadius).Background(t.Surface).Cursor(ui.CursorPointer)
					if tg.Hovered() {
						tg.Background(t.SurfaceHover)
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
}

func (vw *videoWindow) partsView(c *ui.Context) {
	t := c.Theme()
	d := vw.detail
	ui.Scroll(c.Key("parts")).Grow(1).Padding(8).Gap(2).Children(func() {
		if d == nil {
			return
		}
		for i, p := range d.Parts {
			row := ui.Row(c.Key("part-"+p.ID)).Padding(8, 10).Gap(8).Radius(6).Cursor(ui.CursorPointer)
			if i == vw.part {
				row.Background(t.Surface)
			} else if row.Hovered() {
				row.Background(t.SurfaceHover)
			}
			row.OnClick(func() {
				if i != vw.part {
					vw.load(i, 0, -1)
				}
			}).Children(func() {
				col, w := t.TextMuted, 400
				if i == vw.part {
					col, w = t.Text, 700
				}
				ui.Text(c, fmt.Sprintf("P%d %s", i+1, p.Title)).FontWeight(w).TextColor(col).Grow(1).Shrink(1).SingleLine().Ellipsis("…")
				ui.Text(c, clock(p.Duration)).FontSize(12).FontFeatures("tnum").TextColor(t.TextMuted)
			})
		}
		vw.loadSeries(d)
		if d.Series != "" && len(d.SeriesItems) == 0 && vw.seriesFor == d {
			ui.Text(c, "合集："+d.Series).FontWeight(700).Padding(16, 10, 6)
			ui.Spinner(c)
		}
		if len(d.SeriesItems) > 0 {
			ui.Text(c, "合集："+d.Series).FontWeight(700).Padding(16, 10, 6)
			for _, v := range d.SeriesItems {
				row := ui.Row(c.Key("series-"+v.ID)).Padding(8, 10).Radius(6).Cursor(ui.CursorPointer)
				cur := v.ID == vw.video.ID
				if cur {
					row.Background(t.Surface)
				} else if row.Hovered() {
					row.Background(t.SurfaceHover)
				}
				row.OnClick(func() {
					if v.ID != vw.video.ID {
						vw.app.openVideo(vw.st, fixedList(d.SeriesItems), v)
					}
				}).Children(func() {
					col, w := t.TextMuted, 400
					if cur {
						col, w = t.Text, 700
					}
					ui.Text(c, v.Title).FontWeight(w).TextColor(col).Grow(1).Shrink(1).SingleLine().Ellipsis("…")
				})
			}
		}
		if len(d.Parts) <= 1 && len(d.SeriesItems) == 0 && d.Series == "" {
			ui.Text(c, "这个视频只有一个分P").TextColor(t.TextMuted).Padding(10)
		}
	})
}

// loadSeries reads d's collection, which a vod.SeriesLoader's Detail
// leaves out, the first time the 选集 tab shows it.
func (vw *videoWindow) loadSeries(d *vod.Detail) {
	sl, ok := vw.st.p.(vod.SeriesLoader)
	if !ok || d.Series == "" || len(d.SeriesItems) > 0 || vw.seriesFor == d {
		return
	}
	vw.seriesFor = d
	id := d.ID
	go func() {
		vs, err := sl.SeriesItems(context.Background(), id)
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
	p := vw.st.p
	go func() {
		cp, err := p.Comments(context.Background(), target, cursor, newest)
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

func (vw *videoWindow) commentsView(c *ui.Context) {
	t := c.Theme()
	cl := &vw.comments
	if tg := vw.target(); tg != cl.target {
		*cl = commentList{newest: cl.newest, gen: cl.gen + 1, target: tg}
	}
	ui.Row(c).Padding(8, 12).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, fmt.Sprintf("评论 %s", count(cl.total))).FontWeight(700).FontFeatures("tnum").Grow(1)
		order := 0
		if cl.newest {
			order = 1
		}
		if ui.Segmented(c.Key("corder"), &order, "最热", "最新").Label("排序").Changed() {
			cl.newest = order == 1
			cl.gen++
			cl.items, cl.next, cl.started, cl.loading, cl.err = nil, "", false, false, nil
		}
	})
	ui.Scroll(c.Key("comments")).Grow(1).Padding(4, 12, 12).Gap(14).Children(func() {
		for _, cm := range cl.items {
			vw.commentView(c, cm)
		}
		switch {
		case cl.err != nil:
			ui.Text(c, cl.err.Error()).TextColor(t.TextMuted).MaxLines(3)
			vw.app.retryButton(c, vw.st, "comments", cl.err, func() {
				vw.win.Update(func() { // the check ends over the browser: redraw this window
					*cl = commentList{newest: cl.newest, gen: cl.gen + 1, target: cl.target}
				})
			}, "重试")
		case cl.loading || !cl.started:
			vw.loadComments()
			ui.Spinner(c)
		case cl.next != "":
			if pill(ui.Button(c.Key("cmore"), "加载更多")).Clicked() {
				vw.loadComments()
			}
		case cl.limited:
			ui.Text(c, "未登录只能看到部分评论").FontSize(12).TextColor(t.TextMuted)
		case len(cl.items) == 0:
			ui.Text(c, "还没有评论").TextColor(t.TextMuted)
		}
	})
	vw.composer(c)
}

func (vw *videoWindow) commentView(c *ui.Context, cm vod.Comment) {
	t := c.Theme()
	ui.Row(c.Key("c-" + cm.ID)).Gap(10).Children(func() {
		if cm.Author.Avatar != "" {
			netimage.Image(c, cm.Author.Avatar, netimage.Options{MaxSide: 96}).Size(32, 32).Radius(16)
		}
		ui.Column(c).Grow(1).Shrink(1).Gap(4).Children(func() {
			name := cm.Author.Name
			if cm.Pinned {
				name = "置顶 · " + name
			}
			nm := ui.Text(c, name).FontSize(12).FontWeight(700).TextColor(t.TextMuted).Cursor(ui.CursorPointer)
			nm.OnClick(func() { vw.app.showAuthor(vw.st, cm.Author) })
			ui.Text(c, cm.Content).FontSize(13).Selectable()
			for _, pic := range cm.Pictures {
				netimage.Image(c, pic, netimage.Options{MaxSide: 480, Fit: ui.Contain}).MaxWidthPercent(100).Height(120).Radius(6)
			}
			meta := fmt.Sprintf("%s · 赞 %s", cm.Created.Format("2006-01-02 15:04"), count(cm.Likes))
			if cm.Location != "" {
				meta += " · " + cm.Location
			}
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, meta).FontSize(11).TextColor(t.TextMuted)
				if _, ok := capability[vod.Commenter](vw); ok && vw.signedIn() {
					rp := ui.Text(c, "回复").FontSize(11).FontWeight(700).TextColor(t.Text).Cursor(ui.CursorPointer)
					rp.OnClick(func() {
						r := cm
						vw.ix.replyTo = &r
					})
				}
			})
			if len(cm.Replies) > 0 {
				ui.Column(c).Gap(6).Padding(8).Radius(6).Background(t.Surface).Children(func() {
					for _, r := range cm.Replies {
						line := r.Author.Name + "："
						if r.ReplyTo != "" {
							line = r.Author.Name + " 回复 " + r.ReplyTo + "："
						}
						ui.Text(c.Key("r-"+r.ID), line+r.Content).FontSize(12).MaxLines(4).Ellipsis("…")
					}
					if cm.ReplyCount > int64(len(cm.Replies)) {
						ui.Text(c, fmt.Sprintf("共 %d 条回复", cm.ReplyCount)).FontSize(11).TextColor(t.TextMuted)
					}
				})
			}
		})
	})
}

func (vw *videoWindow) relatedView(c *ui.Context) {
	t := c.Theme()
	if !vw.relLoaded {
		vw.relLoaded = true
		p, id := vw.st.p, vw.video.ID
		go func() {
			vs, err := p.Related(context.Background(), id)
			if err != nil {
				log.Printf("%s related: %v", id, err)
			}
			vw.win.Update(func() { vw.related = vs })
		}()
	}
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
			row.OnClick(func() { vw.app.openVideo(vw.st, fixedList(vw.related), v) }).Children(func() {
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

// stats joins the counts a platform gives, as 点赞 1.2万 · 收藏 30, from
// pairs of a name and its count; a platform without a count gives 0.
func stats(pairs ...any) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		if n := pairs[i+1].(int64); n > 0 {
			parts = append(parts, pairs[i].(string)+" "+count(n))
		}
	}
	return strings.Join(parts, " · ")
}
