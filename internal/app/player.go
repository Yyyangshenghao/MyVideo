package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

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
	hud       hud
	hudHeld   bool // the pointer is on the controls

	cancel context.CancelFunc // the load in flight

	chat       *liveDanmaku
	chatCancel context.CancelFunc // the chat's connection, for as long as the window is open
	dmDraft    string             // the danmaku being typed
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
	pw := &playerWindow{app: a, key: key, site: s, room: room, volume: 1, status: "正在进入直播间…", chat: newLiveDanmaku()}
	a.players[key] = pw
	pw.win = mygo.NewWindow(framed(mygo.WindowOptions{
		Title:           pw.title(),
		Width:           960,
		Height:          600,
		MinWidth:        480,
		MinHeight:       300,
		BackgroundColor: "#000000",
		Content:         ui.View(pw.view),
	}, 48)) // the picture runs to the top: the title bar is the HUD's
	watchFrame(pw.win)
	pw.win.OnClosed(func() {
		pw.stop()
		if pw.chatCancel != nil {
			pw.chatCancel()
		}
		if a.players[key] == pw {
			delete(a.players, key)
		}
	})
	pw.load(-1)
}

func (pw *playerWindow) title() string {
	name := pw.room.User
	if pw.detail != nil && pw.detail.User != "" {
		name = pw.detail.User
	}
	return fmt.Sprintf("%s · %s", name, pw.site.Name())
}

// stop cancels the load in flight and closes the stream.
func (pw *playerWindow) stop() {
	if pw.cancel != nil {
		pw.cancel()
		pw.cancel = nil
	}
	if pw.player != nil {
		pw.player.Close()
		pw.player = nil
	}
}

// load (re)starts playback: the room's detail and qualities the first time,
// then the chosen quality's lines from line on. quality < 0 keeps the
// current one.
func (pw *playerWindow) load(line int) {
	pw.stop()
	ctx, cancel := context.WithCancel(context.Background())
	pw.cancel = cancel
	pw.err = nil
	detail, qualities, quality := pw.detail, pw.qualities, pw.quality
	stream := pw.stream
	if line < 0 {
		stream = site.Stream{} // a new quality: ask for its lines
		line = 0
	}
	go func() {
		var err error
		if detail == nil {
			pw.setStatus("正在读取直播间…")
			if detail, err = pw.site.Detail(ctx, pw.room.ID); err != nil {
				pw.fail(ctx, err)
				return
			}
			if qualities, err = pw.site.Qualities(ctx, detail); err != nil {
				pw.win.Update(func() { pw.detail = detail; pw.win.SetTitle(pw.title()); pw.startChat(detail) })
				pw.fail(ctx, err)
				return
			}
			quality = qualities[0].Name
		}
		q := qualities[0]
		for _, c := range qualities {
			if c.Name == quality {
				q = c
			}
		}
		if len(stream.URLs) == 0 {
			if stream, err = pw.site.Stream(ctx, detail, q); err != nil {
				pw.fail(ctx, err)
				return
			}
		}
		pw.win.Update(func() {
			pw.detail, pw.qualities, pw.quality, pw.stream = detail, qualities, quality, stream
			pw.win.SetTitle(pw.title())
			pw.startChat(detail)
		})
		for i := line; i < len(stream.URLs); i++ {
			pw.setStatus(fmt.Sprintf("正在连接线路 %d/%d…", i+1, len(stream.URLs)))
			lctx, lcancel := context.WithTimeout(ctx, lineTimeout)
			p, err := openStream(lctx, stream.URLs[i], stream.Headers)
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
			pw.win.Update(func() {
				if ctx.Err() != nil {
					p.Close()
					return
				}
				p.SetMuted(pw.muted)
				p.SetVolume(pw.volume)
				p.Play()
				pw.player, pw.line, pw.status = p, i, ""
			})
			return
		}
		pw.fail(ctx, errors.New("所有线路都连不上"))
	}()
}

func (pw *playerWindow) setStatus(s string) {
	pw.win.Update(func() { pw.status = s })
}

func (pw *playerWindow) fail(ctx context.Context, err error) {
	if ctx.Err() != nil {
		return
	}
	if errors.Is(err, site.ErrOffline) {
		err = errors.New("主播未开播")
	}
	pw.win.Update(func() { pw.err, pw.status = err, "" })
}

func (pw *playerWindow) view(c *ui.Context) {
	c.SetTheme(appTheme)
	stage := ui.Box(c.Key("stage")).Fill().Center().Clip().Background(colSidebar)
	shown := pw.hud.show(c, stage, pw.player == nil || pw.hudHeld)
	if !shown {
		stage.Cursor(ui.CursorNone)
	}
	stage.Children(func() {
		pw.picture(c)
		if pw.player != nil {
			pw.chat.view(c)
		}
		hudTop(c, shown, pw.win, true, func() {
			title := pw.room.Title
			if pw.detail != nil && pw.detail.Title != "" {
				title = pw.detail.Title
			}
			hudTitle(c, title)
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				user := pw.room.User
				if pw.detail != nil && pw.detail.User != "" {
					user = pw.detail.User
				}
				ui.Text(c, user).FontSize(12).TextColor(colOnMediaMuted).Shrink(1).SingleLine().Ellipsis("…")
				ui.Text(c, pw.site.Name()).FontSize(12).TextColor(colOnMediaMuted).Shrink(0)
				if pw.detail != nil {
					liveDot(c, "热度 "+count(pw.detail.Online))
				}
			})
		})
		bottom := fade(hudBottom(c), shown)
		pw.hudHeld = bottom.Hovered() || pw.typing
		bottom.Children(func() { pw.controls(c) })
		pw.noticeView(c)
	})
}

// picture is the stream, or what keeps it.
func (pw *playerWindow) picture(c *ui.Context) {
	if p := pw.player; p != nil {
		p.view(c)
		if err := p.Err(); err != nil {
			// The line stopped: try the next one, then from the first.
			log.Printf("%s line %d: %v", pw.key, pw.line+1, err)
			next := pw.line + 1
			if next >= len(pw.stream.URLs) {
				next = -1 // ask for fresh, newly signed lines
			}
			pw.load(next)
		}
		return
	}
	stageWait(c, pw.room.Cover, func() {
		switch {
		case pw.err != nil:
			stageError(c, pw.err)
			if pill(ui.PrimaryButton(c.Key("retry"), "重试")).Clicked() {
				pw.detail = nil
				pw.load(-1)
			}
		default:
			ui.Spinner(c)
			ui.Text(c, pw.status).TextColor(colOnMediaMuted)
		}
	})
}

// controls are the buttons over the bottom of the picture.
func (pw *playerWindow) controls(c *ui.Context) {
	ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
		if pw.player != nil {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(5, 10).Radius(pillRadius).Background(ui.RGBA(255, 255, 255, 0.12)).MarginRight(8).Children(func() {
				ui.Box(c).Size(7, 7).Radius(4).Background(colLive)
				ui.Text(c, "直播中").FontSize(12).FontWeight(700).TextColor(colOnMedia)
			})
		}
		if len(pw.qualities) > 1 {
			names := make([]string, len(pw.qualities))
			for i, q := range pw.qualities {
				names[i] = q.Name
			}
			if hudSelect(c.Key("quality"), &pw.quality, names, "清晰度", 104).Changed() {
				pw.load(-1)
			}
		}
		if n := len(pw.stream.URLs); n > 1 {
			b := ui.ButtonBase(c.Key("line")).Height(34).Padding(0, 12, 0, 8).Gap(6).Radius(pillRadius).Cursor(ui.CursorPointer).
				Label("换一条线路").Tooltip("换一条线路")
			if b.Hovered() {
				b.Background(ui.RGBA(255, 255, 255, 0.24))
			}
			if b.TextColor(colOnMedia).Children(func() {
				ui.Icon(c, iconLine).Size(18, 18)
				ui.Text(c, fmt.Sprintf("线路 %d/%d", pw.line+1, n)).FontSize(12).FontFeatures("tnum").TextColor(colOnMedia)
			}).Clicked() {
				pw.load((pw.line + 1) % n)
			}
		}
		ui.Spacer(c)
		if _, ok := pw.site.(site.DanmakuReader); ok {
			on := pw.chat.on
			if glyphButton(c.Key("dm"), "弹", "弹幕", &on).Clicked() {
				pw.chat.on = !pw.chat.on
			}
		}
		pw.typing = pw.danmakuInput(c)
		volumeControl(c, &pw.muted, &pw.volume, func(m bool) {
			if pw.player != nil {
				pw.player.SetMuted(m)
			}
		}, func(v float64) {
			if pw.player != nil {
				pw.player.SetVolume(v)
			}
		})
		if iconButton(c.Key("reload"), iconReload, "重新读取直播流", nil).Clicked() {
			pw.load(-1)
		}
		top := pw.win.IsAlwaysOnTop()
		if iconButton(c.Key("top"), iconPin, "置顶", &top).Clicked() {
			pw.win.SetAlwaysOnTop(!top)
		}
		if iconButton(c.Key("full"), iconFullScreen, "全屏", nil).Clicked() {
			pw.win.ToggleFullScreen()
		}
	})
}

// count is a number of viewers as 1.2万.
func count(n int64) string {
	if n >= 10000 {
		return fmt.Sprintf("%.1f万", float64(n)/10000)
	}
	return fmt.Sprint(n)
}
