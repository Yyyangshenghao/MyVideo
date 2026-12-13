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

const liveDanmakuMax = 120 // comments on screen at once; a busier chat drops the oldest

// liveDanmaku flies a room's chat over the picture as it comes in.
type liveDanmaku struct {
	on     bool
	style  *danmakuPrefs // the App's, read each frame so 设置 shows at once
	flying []flyingDanmaku
	said   map[string]time.Time // when each text was last flown, for 合并重复弹幕
}

type flyingDanmaku struct {
	site.Danmaku
	at   time.Time
	lane int // laneUnset until it is drawn, then its lane or laneDropped
}

func newLiveDanmaku(style *danmakuPrefs) *liveDanmaku {
	return &liveDanmaku{on: !style.Hide, style: style}
}

// add flies dm from now, in a lane found as it is first drawn; a
// blocked one, or with 合并重复弹幕 one said just now, is left out.
func (d *liveDanmaku) add(dm site.Danmaku, now time.Time) {
	if d.style.blocked(dm.Text, dm.User) {
		return
	}
	if d.style.Merge {
		if at, ok := d.said[dm.Text]; ok && now.Sub(at) <= dmMergeWithin {
			return
		}
		if d.said == nil || len(d.said) > 2000 {
			d.said = map[string]time.Time{}
		}
		d.said[dm.Text] = now
	}
	d.flying = append(d.flying, flyingDanmaku{Danmaku: dm, at: now, lane: laneUnset})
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
		d.place(flying, lanes, r.W, size, scroll)
		for _, dm := range flying {
			if dm.lane < 0 {
				continue // every lane was busy as it came
			}
			w := textWidth(dm.Text, size)
			f := float32(now.Sub(dm.at)) / float32(scroll)
			x := r.X + r.W - f*(r.W+w)
			y := r.Y + 4 + float32(dm.lane%lanes)*laneH
			drawDanmaku(p, x, y, dm.Text, size, dm.Color, alpha)
		}
	})
}

// place gives those of flying without a lane one (placeScrolling).
func (d *liveDanmaku) place(flying []flyingDanmaku, lanes int, width, size float32, scroll time.Duration) {
	if len(flying) == 0 {
		return
	}
	slots := make([]scrollSlot, len(flying))
	for i, dm := range flying {
		slots[i] = scrollSlot{at: dm.at.Sub(flying[0].at), w: textWidth(dm.Text, size), lane: dm.lane}
	}
	placeScrolling(slots, lanes, width, scroll)
	for i := range flying {
		flying[i].lane = slots[i].lane
	}
}

// chatReader is what reads the room's chat: the site, or the platform's
// account where the site cannot alone (抖音); nil for none.
func (pw *playerWindow) chatReader() site.DanmakuReader {
	if r, ok := pw.site.(site.DanmakuReader); ok {
		return r
	}
	if st := pw.app.vodFor(pw.site.ID()); st != nil {
		if r, ok := st.p.(site.LiveChatReader); ok {
			return r.LiveChatReader()
		}
	}
	return nil
}

// chatSender is what sends danmaku to the room, and the account it sends
// as: the site's own (虎牙), or the platform's videos' (B 站); nil for none.
func (pw *playerWindow) chatSender() (site.DanmakuSender, vod.Auth) {
	if s, ok := pw.site.(site.DanmakuSender); ok {
		if auth, ok := pw.site.(vod.Auth); ok {
			return s, auth
		}
	}
	if st := pw.app.vodFor(pw.site.ID()); st != nil && st.auth != nil {
		if s, ok := st.p.(site.LiveChatSender); ok {
			return s.LiveChatSender(), st.auth
		}
	}
	return nil, nil
}

// startChat reads the room's chat into pw.chat until the window closes,
// connecting again when it drops. It runs once, for a site that has a chat.
func (pw *playerWindow) startChat(d *site.Detail) {
	r := pw.chatReader()
	if r == nil || pw.chatCancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	pw.chatCancel = cancel
	go func() {
		devAdd(devChats, 1)
		defer devAdd(devChats, -1)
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
	sender, auth := pw.chatSender()
	if sender == nil || pw.detail == nil {
		return false
	}
	if _, in := auth.Account(); !in {
		if iconButton(c.Key("dm-login"), iconLogin, "登录"+pw.site.Name()+"后发弹幕", nil).Clicked() {
			// The login is a sheet of the browser window.
			pw.app.loginTo(pw.app.platformFor(pw.site.ID()))
			pw.app.win.Focus()
		}
		return false
	}
	field := barDanmakuField(c, &pw.dmDraft)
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
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := sender.SendDanmaku(ctx, d, text)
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
