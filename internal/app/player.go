package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"image"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"

	"myvideo/internal/site"
)

// lineTimeout is how long one line may take to show its first picture.
const lineTimeout = 15 * time.Second

// playerWindow is one room in a window of its own. Everything it shows is
// its own: closing it stops its stream and leaves the others playing.
type playerWindow struct {
	app  *App
	key  string // site/room, one window per room
	site site.Site
	room site.Room
	win  *mygo.Window

	// Set on the main thread.
	detail    *site.Detail
	qualities []site.Quality
	quality   string // the chosen quality's name, for the Select
	stream    site.Stream
	line      int
	player    *streamPlayer
	status    string // what loads, or "" once playing
	err       error
	muted     bool
	volume    float64
	paused    bool // let go of from 播放窗口; playing on reads the stream anew
	bar       barState
	seq       int // the order it opened in, for 播放窗口
	hud       hud
	hudHeld   bool // the pointer is on the controls
	side      bool // the side panel, the room's chat as a list, is open

	cancel context.CancelFunc // the load in flight

	// The picture a pause stopped at: the player paused until its
	// snapshot is taken (frozen), then the snapshot (still).
	frozen *streamPlayer
	still  *ui.Bitmap

	// Dropping streams: drops in a row back off (reconnectWait), and a
	// streamer gone off air is waited for.
	drops    int       // the stream's drops since it last played a while
	playedAt time.Time // when the stream last started to play
	retryGen int       // bumped by stop: a retry timer of an older gen does nothing
	offline  bool      // the streamer is off air: the window asks every offlinePoll

	// 后台直播省流 (saver.go).
	saving        bool        // it plays at its least quality, being behind
	chosenQuality string      // the quality it played at before it saved
	saveTimer     *time.Timer // the save waiting saverAfter

	// 直播回看 (timeshift.go): the recording, nil with it off; how far
	// behind the room what plays is, 0 for the room itself; when it was
	// paused, zero unless a pause is to play on from where it paused; the
	// keys pressed in a row, waiting to play.
	shift        recording
	behind       time.Duration
	pausedAt     time.Time
	shiftTarget  time.Duration
	shiftPending bool
	shiftTimer   *time.Timer
	post         func(func()) // runs on the main thread: the window's Update, a test's queue

	surface nativeSurface // where its picture's layer shows
	pip     pipState      // 小窗: what it was before

	chat       *liveDanmaku
	chatCancel context.CancelFunc // the chat's connection, for as long as the window is open
	closed     bool               // the window is closed: nothing may start for it now
	dmDraft    string             // the danmaku being typed
	emoteOpen  bool               // the emoji picker by it is open
	dmInput    emoteInput         // the field it is written in, its emoji as pictures
	sending    bool
	typing     bool
	notice     string
}

func (a *App) openRoom(s site.Site, room site.Room) {
	a.pauseSwipes()
	key := s.ID() + "/" + room.ID
	if pw := a.players[key]; pw != nil && !pw.win.IsDestroyed() {
		pw.win.Focus()
		return
	}
	old := a.windowToReplace()
	pw := &playerWindow{app: a, key: key, site: s, room: room, volume: a.volume(), muted: a.sound.Muted, status: "正在进入直播间…", chat: newLiveDanmaku(&a.danmaku), side: true}
	a.players[key] = pw
	pw.win = mygo.NewWindow(inPlaceOf(old, framed(mygo.WindowOptions{
		Title:           pw.title(),
		Width:           1240, // the picture and the chat beside it
		Height:          720,
		MinWidth:        int(liveLeast.w),
		MinHeight:       int(liveLeast.h),
		BackgroundColor: "#000000",
		Content:         ui.View(pw.view),
	}, hudBarH))) // the picture runs to the top: the title bar is the HUD's
	watchFrame(pw.win)
	pw.seq = a.track(pw)
	pw.win.OnClosed(func() {
		pw.closed = true
		if pw.saveTimer != nil {
			pw.saveTimer.Stop()
		}
		a.untrack(pw)
		pw.stop()
		pw.dropRecording()
		if pw.chatCancel != nil {
			pw.chatCancel()
		}
		if a.players[key] == pw {
			delete(a.players, key)
		}
		a.playerClosed()
	})
	takePlace(old, pw.win)
	pw.load(-1)
}

// setTitle names the window after the room, once it has one (a test's has none).
func (pw *playerWindow) setTitle() {
	if pw.win != nil {
		pw.win.SetTitle(pw.title())
	}
}

func (pw *playerWindow) title() string {
	name := pw.room.User
	if pw.detail != nil && pw.detail.User != "" {
		name = pw.detail.User
	}
	return fmt.Sprintf("%s · %s", name, pw.site.Name())
}

// stop cancels the load in flight, a retry waiting, and closes the stream.
func (pw *playerWindow) stop() {
	pw.retryGen++
	if pw.cancel != nil {
		pw.cancel()
		pw.cancel = nil
	}
	if pw.player != nil {
		pw.player.Close()
		pw.player = nil
	}
	if pw.frozen != nil {
		pw.frozen.Close()
		pw.frozen = nil
	}
	pw.still = nil
}

// load (re)starts playback: the room's detail and qualities the first time,
// then the chosen quality's lines from line on. quality < 0 keeps the
// current one.
func (pw *playerWindow) load(line int) {
	pw.stop()
	ctx, cancel := context.WithCancel(context.Background())
	pw.cancel = cancel
	pw.err, pw.paused, pw.offline = nil, false, false
	pw.behind, pw.pausedAt = 0, time.Time{}
	shift := pw.recorder()
	detail, qualities, quality := pw.detail, pw.qualities, pw.quality
	pref := pw.app.liveQualityFor(pw.site.ID())
	stream := pw.stream
	if line < 0 {
		stream = site.Stream{} // a new quality: ask for its lines
		line = 0
	}
	go func() {
		if detail == nil {
			pw.setStatus("正在读取直播间…")
		}
		var q site.Quality
		var err error
		if detail, qualities, quality, q, err = readRoom(ctx, pw.site, pw.room.ID, detail, qualities, quality, pref); err != nil {
			if d := detail; d != nil {
				pw.update(func() {
					if ctx.Err() == nil {
						pw.detail = d
						pw.setTitle()
						pw.startChat(d)
					}
				})
			}
			pw.fail(ctx, err)
			return
		}
		if len(stream.URLs) == 0 {
			if stream, err = pw.site.Stream(ctx, detail, q); err != nil {
				pw.fail(ctx, err)
				return
			}
		}
		pw.update(func() {
			if ctx.Err() != nil { // closed, or loaded anew
				return
			}
			pw.detail, pw.qualities, pw.quality, pw.stream = detail, qualities, quality, stream
			pw.setTitle()
			pw.startChat(detail)
		})
		for i := line; i < len(stream.URLs); i++ {
			pw.setStatus(fmt.Sprintf("正在连接线路 %d/%d…", i+1, len(stream.URLs)))
			lctx, lcancel := context.WithTimeout(ctx, lineTimeout)
			p, err := openLive(lctx, stream.URLs[i], stream.Headers, shift)
			lcancel()
			if ctx.Err() != nil {
				if p != nil {
					p.Close()
				}
				return
			}
			if err != nil {
				log.Printf("%s line %d: %v", pw.key, i+1, err)
				continue
			}
			pw.update(func() {
				if ctx.Err() != nil {
					p.Close()
					return
				}
				p.SetMuted(pw.muted)
				p.SetVolume(pw.volume)
				p.Play()
				pw.player, pw.line, pw.status = p, i, ""
				pw.playedAt = time.Now()
				pw.noteWatched()
			})
			return
		}
		pw.fail(ctx, errors.New("所有线路都连不上"))
	}()
}

// errNoQualities is a room read with no quality to play.
var errNoQualities = errors.New("直播间没有可播放的清晰度")

// readRoom reads what a load lacks of room id: its detail, then its
// qualities, and picks the quality to play, quality if there is one so
// named, else by pref. A load after a failed one has the detail but no
// qualities, and reads them. On an error it still gives the detail read,
// for the window's title and chat.
func readRoom(ctx context.Context, s site.Site, id string, detail *site.Detail, qualities []site.Quality, quality, pref string) (*site.Detail, []site.Quality, string, site.Quality, error) {
	var err error
	if detail == nil {
		if detail, err = s.Detail(ctx, id); err != nil {
			return nil, nil, quality, site.Quality{}, err
		}
	}
	if len(qualities) == 0 {
		if qualities, err = s.Qualities(ctx, detail); err != nil {
			return detail, nil, quality, site.Quality{}, err
		}
		if len(qualities) == 0 {
			return detail, nil, quality, site.Quality{}, errNoQualities
		}
	}
	if !hasQuality(qualities, quality) { // the first read, or what was chosen is gone
		quality = pickLiveQuality(qualities, pref)
	}
	q := qualities[0]
	for _, c := range qualities {
		if c.Name == quality {
			q = c
		}
	}
	return detail, qualities, quality, q, nil
}

// noteWatched puts the room in 观看记录.
func (pw *playerWindow) noteWatched() {
	d, r := pw.detail, pw.room
	e := watchEntry{Live: true, Platform: pw.site.ID(), ID: r.ID, Title: r.Title, Cover: r.Cover, User: r.User, Avatar: r.Avatar}
	if d != nil {
		e.Title, e.User = cmp.Or(d.Title, e.Title), cmp.Or(d.User, e.User)
		e.Cover, e.Avatar = cmp.Or(d.Cover, e.Cover), cmp.Or(d.Avatar, e.Avatar)
	}
	pw.app.watchLog.note(e)
}

func (pw *playerWindow) setStatus(s string) {
	pw.update(func() { pw.status = s })
}

// fail shows err; a streamer off air is waited for instead.
func (pw *playerWindow) fail(ctx context.Context, err error) {
	if ctx.Err() != nil {
		return
	}
	if errors.Is(err, site.ErrOffline) {
		pw.update(func() {
			if ctx.Err() == nil {
				pw.offline, pw.err, pw.status, pw.drops = true, nil, "", 0
			}
		})
		go pw.waitLive(ctx)
		return
	}
	pw.update(func() {
		if ctx.Err() == nil { // not a load since stopped, over the one now
			pw.err, pw.status = err, ""
		}
	})
}

// offlinePoll is how often a window whose streamer is off air asks whether
// they are on again.
var offlinePoll = 30 * time.Second

// waitLive asks every offlinePoll whether the room is live again, and
// plays it once it is; it ends with ctx, as when the window closes or
// loads anew.
func (pw *playerWindow) waitLive(ctx context.Context) {
	t := time.NewTicker(offlinePoll)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		live, err := pw.site.LiveStatus(ctx, pw.room.ID)
		if err != nil || !live {
			continue
		}
		pw.update(func() {
			if ctx.Err() == nil && pw.offline {
				pw.detail = nil // a new show: its title, its streams
				pw.load(-1)
			}
		})
		return
	}
}

// reconnectWait is how long to wait before the drops-th try in a row: the
// next lines at once, then longer each time, up to half a minute.
func reconnectWait(drops int) time.Duration {
	if drops <= 2 {
		return 0
	}
	return min(time.Second<<(drops-2), 30*time.Second)
}

// dropped plays on after the stream stopped: the next line, then fresh
// lines from the first, waiting longer the more it drops in a row; after
// a few drops the room is read anew, which finds a streamer gone off air.
func (pw *playerWindow) dropped() {
	if time.Since(pw.playedAt) > time.Minute {
		pw.drops = 0 // it played a while: this is a new drop, not the same one
	}
	pw.drops++
	next := pw.line + 1
	if next >= len(pw.stream.URLs) {
		next = -1 // ask for fresh, newly signed lines
	}
	if pw.drops > 3 {
		pw.detail, next = nil, -1
	}
	wait := reconnectWait(pw.drops)
	if wait == 0 {
		pw.load(next)
		return
	}
	pw.stop()
	pw.status = fmt.Sprintf("连接中断，%d 秒后重连（第 %d 次）…", int(wait/time.Second), pw.drops)
	gen := pw.retryGen
	time.AfterFunc(wait, func() {
		pw.update(func() { // a window closed since: update drops it
			if pw.retryGen == gen && pw.player == nil && !pw.paused {
				pw.load(next)
			}
		})
	})
}

func (pw *playerWindow) view(c *ui.Context) {
	devFrame("直播窗口")
	pw.app.fitContent(c, liveLeast)
	centerLights(c, pw.win, hudBarH)
	c.SetTheme(playerTheme)
	pw.app.watch(pw)
	pw.surface.begin(pw.win)
	defer pw.surface.end()
	pw.surface.background(c, colSidebar)
	// The root is clear for the picture's layer; the widgets in it, their
	// menus and tooltips, take the platform's theme.
	ui.Themed(c, mediaTheme(pw.site.ID())).Fill().Background(ui.Transparent).Children(func() {
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
			pw.stage(c)
			if pw.side {
				pw.sideView(c)
			}
		})
	})
	pw.keys(c)
}

// stage is the picture with the title and the controls over it.
func (pw *playerWindow) stage(c *ui.Context) {
	stage := ui.Box(c.Key("stage")).Bind(&stageFocus).Grow(1).Shrink(1).MinWidth(0).Center().Clip().TabStop(false)
	shown := pw.hud.show(c, stage, pw.player == nil || pw.hudHeld)
	trafficLights(pw.win, shown)
	if !shown {
		stage.Cursor(ui.CursorNone)
	}
	stage.Children(func() {
		pw.picture(c)
		if pw.player != nil {
			pw.chat.view(c, dmHost{pw.app, pw.say, &pw.surface})
		}
		// With the side panel open, the window's buttons are at its top.
		var win *mygo.Window
		if !pw.side {
			win = pw.win
		}
		buttons := hudTop(c, shown, win, true, func() {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				avatar := pw.room.Avatar
				if pw.detail != nil && pw.detail.Avatar != "" {
					avatar = pw.detail.Avatar
				}
				if avatar != "" {
					ui.Box(c).Size(40, 40).Radius(20).Shrink(0).Clip().Background(ui.RGBA(255, 255, 255, 0.12)).Children(func() {
						avatarImage(c, avatar, 40)
					})
				}
				ui.Column(c).Grow(1).Shrink(1).Gap(3).Children(func() { pw.heading(c) })
			})
		}, func() { windowActions(c, pw.app, pw.win, pw) })
		bottom, visible := fadeShows(hudBottom(c), shown)
		pw.hudHeld = bottom.Hovered() || pw.typing || pw.bar.held()
		if visible { // faded out, its clock would redraw the window for nothing
			bottom.Children(func() { pw.controls(c) })
		}
		pw.chat.hov.avoid(buttons, hudControls(bottom, shown))
		pw.bar.flashView(c)
		pw.noticeView(c)
	})
}

// heading is the room's title and who streams it, over the top of the
// picture.
func (pw *playerWindow) heading(c *ui.Context) {
	title := pw.room.Title
	if pw.detail != nil && pw.detail.Title != "" {
		title = pw.detail.Title
	}
	hudTitle(c, title)
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		user := pw.room.User
		if pw.detail != nil && pw.detail.User != "" {
			user = pw.detail.User
		}
		hudPlatform(c, pw.site.ID(), pw.site.Name())
		hudDot(c)
		ui.Text(c, user).FontSize(12).TextColor(colOnMediaMuted).Shrink(1).SingleLine().Ellipsis("…")
		if pw.detail != nil {
			hudDot(c)
			liveDot(c, "热度 "+count(pw.detail.Online))
		}
	})
}

// picture is the stream, or what keeps it.
func (pw *playerWindow) picture(c *ui.Context) {
	if p := pw.player; p != nil {
		if pw.surface.picture(c, p, !pw.hud.shown).DoubleClicked() {
			pw.win.ToggleFullScreen()
		}
		if err := p.Err(); err != nil {
			if pw.behind > 0 { // the replay stopped: the recording did, or went
				log.Printf("%s replay: %v", pw.key, err)
				pw.goLive()
				return
			}
			// The line stopped: try the next one, then from the first.
			log.Printf("%s line %d: %v", pw.key, pw.line+1, err)
			pw.dropped()
		}
		return
	}
	if pw.paused && (pw.frozen != nil || pw.still != nil) {
		pw.stillView(c)
		return
	}
	stageWait(c, pw.room.Cover, func() {
		switch {
		case pw.paused:
			if resumeDisc(c.Key("resume")).Clicked() {
				pw.setPlaying(true)
			}
		case pw.offline:
			ui.Text(c, "主播未开播").TextColor(colOnMedia).FontSize(15).FontWeight(700)
			ui.Text(c, "开播后会自动播放").TextColor(colOnMediaMuted)
		case pw.err != nil:
			stageError(c, pw.err)
			if iconPill(c.Key("retry"), iconReload, "重试", true).Clicked() {
				pw.detail, pw.drops = nil, 0
				pw.load(-1)
			}
		default:
			ui.Spinner(c)
			ui.Text(c, pw.status).TextColor(colOnMediaMuted)
		}
	})
}

// controls are the bar over the bottom of the picture: what plays on the
// left, how on the right; the line, the danmaku and the definition give
// way, in that order backwards, as the window narrows.
func (pw *playerWindow) controls(c *ui.Context) {
	b := &pw.bar
	canDm := pw.chatReader() != nil
	pw.typing = false
	if pos, dur, ok := pw.shiftBar(); ok { // 直播回看: full at the room
		seekBarTip(c, b, pos, dur, true, func(at time.Duration) string {
			if dur-at < shiftNear {
				return "直播"
			}
			return "-" + clock(dur-at)
		}, func(at time.Duration) { pw.shiftTo(dur - at) })
	}
	barRow(c, b, func() {
		// Always: play, the state, the volume, reload, full screen; and
		// back to the room while a replay shows.
		base := float32(38 + 8 + 96 + 34*4 + 4*7)
		shifted := pw.shifted()
		if shifted {
			base += 34 + 7
		}
		fit := newBarFit(b, base)
		showDm := canDm && fit.take(38)
		showDmSet := showDm && fit.take(38)
		showQuality := len(pw.qualities) > 1 && fit.take(84)
		showLine := len(pw.stream.URLs) > 1 && fit.take(88)
		inputW := float32(196 + barIconInset)
		if s, _ := pw.chatSender(); s != nil {
			if _, ok := s.(site.EmoteLister); ok {
				inputW += 34 + 4 // the emoji picker's button, and the row's gap before it
			}
		}
		showInput := showDm && fit.take(inputW)
		if !showInput {
			pw.emoteOpen = false // its button gone, the picker does not come back by itself
		}

		if barPlay(c, pw.playing()).Disabled(!pw.pausable()).Clicked() {
			pw.togglePlay()
		}
		barGap(c)
		ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
			switch {
			case pw.player != nil && pw.behind > 0:
				ui.Text(c, "回看 -"+clock(pw.behind)).FontSize(12).FontWeight(700).TextColor(colOnMedia).SingleLine()
			case pw.player != nil:
				ui.Box(c).Size(7, 7).Radius(4).Background(colLive)
				ui.Text(c, "直播中").FontSize(12).FontWeight(700).TextColor(colOnMedia).SingleLine()
			case pw.paused && shifted:
				ui.Text(c, "已暂停 -"+clock(pw.behindNow())).FontSize(12).FontWeight(700).TextColor(colOnMediaMuted).SingleLine()
			case pw.paused:
				ui.Text(c, "已暂停").FontSize(12).FontWeight(700).TextColor(colOnMediaMuted).SingleLine()
			}
		})
		if shifted {
			if iconButton(c.Key("golive"), iconNext, "回到直播", nil).Clicked() {
				pw.dropPending()
				pw.goLive()
			}
		}
		if showLine {
			n := len(pw.stream.URLs)
			names := make([]string, n)
			for i := range names {
				names[i] = fmt.Sprintf("线路 %d", i+1)
			}
			if o := barPick(c, "line", "切换线路", fmt.Sprintf("线路 %d/%d", pw.line+1, n), names, &b.lineOpen); o != "" {
				for i, name := range names {
					if name == o && i != pw.line {
						pw.load(i)
					}
				}
			}
		}
		if showDm {
			barGap(c)
			if barDanmaku(c.Key("dm"), pw.chat.on).Clicked() {
				pw.toggleDanmaku()
			}
			if showDmSet {
				barDanmakuSettings(c, pw.app, &pw.bar)
			}
			if showInput {
				pw.typing = pw.danmakuInput(c)
			}
		}
		ui.Spacer(c)
		if showQuality {
			names := make([]string, len(pw.qualities))
			for i, q := range pw.qualities {
				names[i] = q.Name
			}
			if o := barPick(c, "quality", "清晰度", pw.quality, names, &b.qualityOpen); o != "" && o != pw.quality {
				pw.quality, pw.saving = o, false // chosen: it stays at it
				pw.load(-1)
			}
		}
		barVolume(c, b, &pw.muted, &pw.volume, pw.setSound)
		if iconButton(c.Key("reload"), iconReload, "重新读取直播流", nil).Clicked() {
			pw.load(-1)
		}
		if iconButton(c.Key("sidebar"), iconSidebar, "侧栏：直播弹幕", &pw.side).Clicked() {
			pw.side = !pw.side
		}
		if iconButton(c.Key("full"), iconFullScreen, "全屏（F）", nil).Clicked() {
			pw.win.ToggleFullScreen()
		}
	})
}

// stillView is the picture a pause stopped at, the way on over it.
func (pw *playerWindow) stillView(c *ui.Context) {
	var pic ui.Element
	if pw.frozen != nil {
		pic = pw.surface.picture(c, pw.frozen, true)
	} else {
		pic = ui.Image(c.Key("still"), pw.still).Fit(ui.Contain).Fill()
	}
	if pic.DoubleClicked() {
		pw.win.ToggleFullScreen()
	}
	ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().PassThrough().Children(func() {
		if resumeDisc(c.Key("resume")).Clicked() {
			pw.setPlaying(true)
		}
	})
}

// pauseHere pauses the room at the picture it shows: the player stops, a
// snapshot of it taken off the main thread stands for it, and the stream
// is let go of, as 直播回看 records on.
func (pw *playerWindow) pauseHere() {
	p := pw.player
	pw.player = nil // the stop below lets go of the rest, not of it
	pw.stop()
	if p == nil {
		return
	}
	p.Pause()
	pw.frozen = p
	go func() {
		img, err := p.live.Snapshot()
		if err == nil && img != nil {
			img = stillSize(img)
		}
		pw.update(func() {
			if pw.frozen != p { // played on, or closed, meanwhile
				return
			}
			pw.frozen = nil
			p.Close()
			if err == nil && img != nil {
				pw.still = ui.NewBitmap(img)
			}
		})
	}()
}

// stillMax is the widest a paused picture is kept: a 4K one would hold
// 33 MB a paused window, 8 MB at this.
const stillMax = 1920

// stillSize is img no wider than stillMax.
func stillSize(img *image.RGBA) *image.RGBA {
	b := img.Bounds()
	if b.Dx() <= stillMax {
		return img
	}
	h := b.Dy() * stillMax / b.Dx()
	out := image.NewRGBA(image.Rect(0, 0, stillMax, max(h, 1)))
	xdraw.ApproxBiLinear.Scale(out, out.Bounds(), img, b, xdraw.Src, nil)
	return out
}

// setSound plays the stream muted or not, at volume.
func (pw *playerWindow) setSound(muted bool, volume float64) {
	pw.app.rememberSound(muted, volume)
	if pw.player != nil {
		pw.player.SetMuted(muted)
		pw.player.SetVolume(volume)
	}
}

// togglePlay pauses the room, letting go of its stream, or plays it on at
// the live edge.
func (pw *playerWindow) togglePlay() {
	if !pw.pausable() {
		return
	}
	if pw.playing() {
		pw.setPlaying(false)
		if pw.shifted() { // 直播回看: it plays on from here
			pw.bar.say(iconPause, "已暂停，继续时接着看")
		} else {
			pw.bar.say(iconPause, "已暂停")
		}
	} else {
		pw.setPlaying(true)
		pw.bar.say(iconPlay, "")
	}
}

func (pw *playerWindow) toggleDanmaku() {
	pw.chat.on = !pw.chat.on
	pw.bar.sayDanmaku(pw.chat.on)
}

// keys are the room's keys, wherever the focus is in its window; the
// letters wait while a danmaku is typed.
func (pw *playerWindow) keys(c *ui.Context) {
	b := &pw.bar
	pw.app.devKeys(c)
	c.OnWindowShortcut(0, ui.KeyUp, func() { pw.hud.poke(time.Now()); nudgeVolume(b, &pw.muted, &pw.volume, 0.1, pw.setSound) })
	c.OnWindowShortcut(0, ui.KeyDown, func() { pw.hud.poke(time.Now()); nudgeVolume(b, &pw.muted, &pw.volume, -0.1, pw.setSound) })
	if pw.win != nil && pw.win.IsFullScreen() {
		c.OnWindowShortcut(0, ui.KeyEscape, func() { pw.win.SetFullScreen(false) })
	}
	if pw.typing {
		return
	}
	c.OnWindowShortcut(0, ui.KeySpace, pw.togglePlay)
	c.OnWindowShortcut(0, ui.KeyM, func() { toggleMute(b, &pw.muted, &pw.volume, pw.setSound) })
	c.OnWindowShortcut(0, ui.KeyF, pw.win.ToggleFullScreen)
	c.OnWindowShortcut(0, ui.KeyLeft, func() { pw.hud.poke(time.Now()); pw.shiftBy(shiftStep) })
	c.OnWindowShortcut(0, ui.KeyRight, func() { pw.hud.poke(time.Now()); pw.shiftBy(-shiftStep) })
	pipKeys(c, pw)
	if pw.chatReader() != nil {
		c.OnWindowShortcut(0, ui.KeyD, pw.toggleDanmaku)
	}
}

// count is a number of viewers as 1.2万, 3亿: one decimal at most, none
// when it is 0.
func count(n int64) string {
	switch {
	case n >= 1e8-5e3: // what would round to 10000万
		return oneDecimal(float64(n)/1e8) + "亿"
	case n >= 1e4:
		return oneDecimal(float64(n)/1e4) + "万"
	}
	return strconv.FormatInt(n, 10)
}

func oneDecimal(f float64) string {
	return strings.TrimSuffix(strconv.FormatFloat(f, 'f', 1, 64), ".0")
}

// networkBack plays on the players a lost network left with an error, now
// that it is back.
func (a *App) networkBack() {
	for _, pw := range a.players {
		if pw.err != nil && !pw.paused && !pw.win.IsDestroyed() {
			pw.detail, pw.drops = nil, 0
			pw.load(-1)
		}
	}
	for _, vw := range a.videos {
		if vw.err != nil && !vw.win.IsDestroyed() {
			vw.load(vw.part, 0, -1)
		}
	}
}
