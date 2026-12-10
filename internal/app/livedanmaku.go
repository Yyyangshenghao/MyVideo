package app

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/site"
	"myvideo/internal/vod"
)

const (
	liveDanmakuLanes = 16  // lanes a comment is given, folded onto what fits
	liveDanmakuMax   = 120 // comments on screen at once; a busier chat drops the oldest
)

// liveDanmaku flies a room's chat over the picture as it comes in.
type liveDanmaku struct {
	on       bool
	style    *danmakuPrefs // the App's, read each frame so 设置 shows at once
	flying   []flyingDanmaku
	laneFree [liveDanmakuLanes]time.Time // when each lane last took a comment
}

type flyingDanmaku struct {
	site.Danmaku
	at   time.Time
	lane int
}

func newLiveDanmaku(style *danmakuPrefs) *liveDanmaku {
	return &liveDanmaku{on: !style.Hide, style: style}
}

// add flies dm from now, in the lane that has been quiet longest.
func (d *liveDanmaku) add(dm site.Danmaku, now time.Time) {
	lane := 0
	for i, t := range d.laneFree {
		if t.Before(d.laneFree[lane]) {
			lane = i
		}
		if now.Sub(t) > d.style.scroll()/6 { // its last comment is well clear of the edge
			lane = i
			break
		}
	}
	d.laneFree[lane] = now
	d.flying = append(d.flying, flyingDanmaku{Danmaku: dm, at: now, lane: lane})
	if n := len(d.flying) - liveDanmakuMax; n > 0 {
		d.flying = append(d.flying[:0], d.flying[n:]...)
	}
}

// view draws the comments in flight over the whole of its parent.
func (d *liveDanmaku) view(c *ui.Context) {
	now := time.Now()
	st := d.style
	scroll, size, laneH := st.scroll(), st.size(), st.lane()
	i := 0
	for i < len(d.flying) && now.Sub(d.flying[i].at) >= scroll {
		i++
	}
	d.flying = d.flying[i:]
	if !d.on || len(d.flying) == 0 {
		return
	}
	c.AnimationFrame()
	alpha := st.opacity()
	flying := d.flying
	ui.Box(c.Key("live-danmaku")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().Clip().Draw(func(p *ui.Painter, r ui.Rect) {
		lanes := st.lanes(r.H)
		for _, dm := range flying {
			w := textWidth(dm.Text, size)
			f := float32(now.Sub(dm.at)) / float32(scroll)
			x := r.X + r.W - f*(r.W+w)
			y := r.Y + 4 + float32(dm.lane%lanes)*laneH
			p.Text(x+1, y+1, dm.Text, size, ui.RGBA(0, 0, 0, alpha/2))
			p.Text(x, y, dm.Text, size, ui.RGBA(uint8(dm.Color>>16), uint8(dm.Color>>8), uint8(dm.Color), alpha))
		}
	})
}

// startChat reads the room's chat into pw.chat until the window closes,
// connecting again when it drops. It runs once, for a site that has a chat.
func (pw *playerWindow) startChat(d *site.Detail) {
	r, ok := pw.site.(site.DanmakuReader)
	if !ok || pw.chatCancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	pw.chatCancel = cancel
	go func() {
		wait := 3 * time.Second
		for ctx.Err() == nil {
			began := time.Now()
			err := r.ReadDanmaku(ctx, d, func(dm site.Danmaku) {
				pw.win.Update(func() { pw.chat.add(dm, time.Now()) })
			})
			if ctx.Err() != nil {
				return
			}
			log.Printf("%s chat: %v", pw.key, err)
			if time.Since(began) > time.Minute {
				wait = 3 * time.Second // it held a while: try again soon
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			wait = min(wait*2, time.Minute)
		}
	}()
}

// danmakuInput sends a danmaku to the room, for a site that can: a field
// signed in, else the way to sign in. It reports whether one is being typed.
func (pw *playerWindow) danmakuInput(c *ui.Context) (typing bool) {
	sender, ok := pw.site.(site.DanmakuSender)
	auth, isAuth := pw.site.(vod.Auth)
	if !ok || !isAuth || pw.detail == nil {
		return false
	}
	if _, in := auth.Account(); !in {
		if iconButton(c.Key("dm-login"), iconLogin, "登录"+pw.site.Name()+"后发弹幕", nil).Clicked() {
			// The login is a sheet of the browser window.
			pw.app.startLogin(pw.site.Name(), auth, nil)
			pw.app.win.Focus()
		}
		return false
	}
	field := ui.TextInput(c.Key("dm-draft"), &pw.dmDraft).Placeholder("发个弹幕，回车发送").Width(180).
		Radius(pillRadius).PaddingX(14).Background(ui.RGBA(255, 255, 255, 0.12)).BorderColor(ui.Transparent)
	typing = field.Focused() || pw.dmDraft != ""
	if !field.Submitted() || pw.sending {
		return typing
	}
	text := strings.TrimSpace(pw.dmDraft)
	if text == "" {
		return typing
	}
	pw.sending = true
	d := pw.detail
	go func() {
		err := sender.SendDanmaku(context.Background(), d, text)
		pw.win.Update(func() {
			pw.sending = false
			if err != nil {
				pw.say("弹幕没发出去：" + humanErr(err))
				return
			}
			pw.dmDraft = ""
		})
	}()
	return typing
}

// say shows s over the picture for a few seconds.
func (pw *playerWindow) say(s string) {
	pw.notice = s
	time.AfterFunc(4*time.Second, func() {
		pw.win.Update(func() {
			if pw.notice == s {
				pw.notice = ""
			}
		})
	})
}

// noticeView is the last thing said, over the top of the picture.
func (pw *playerWindow) noticeView(c *ui.Context) {
	if pw.notice == "" {
		return
	}
	ui.Text(c.Key("notice"), pw.notice).TextColor(colOnMedia).Padding(8, 14).Radius(8).
		Background(colScrim).Absolute().Top(72).ZIndex(20)
}
