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
	liveDanmakuMax = 120              // comments on screen at once; a busier chat drops the oldest
	liveEchoWithin = 20 * time.Second // how long the room may take to echo one sent from here
)

// liveDanmaku flies a room's chat over the picture as it comes in.
type liveDanmaku struct {
	on     bool
	style  *danmakuPrefs // the App's, read each frame so 设置 shows at once
	flying []flyingDanmaku
	said   map[string]time.Time // when each text was last flown, for 合并重复弹幕
	echo   map[string]time.Time // texts sent from here, flown at once, whose echo is left out
	nextID int
	hov    dmHover
}

type flyingDanmaku struct {
	site.Danmaku
	at   time.Time
	lane int           // laneUnset until it is drawn, then its lane or laneDropped
	wait time.Duration // how long after at it set off, its lane busy
	id   int           // for dmHover, as stillKey{-1, id}
	mine bool          // sent from here: framed, never left out
}

func newLiveDanmaku(style *danmakuPrefs) *liveDanmaku {
	return &liveDanmaku{on: !style.Hide, style: style}
}

// add flies dm from now, in a lane found as it is first drawn; a
// blocked one, of a kind hidden, the echo of one sent from here, or with
// 合并重复弹幕 one said just now, is left out.
func (d *liveDanmaku) add(dm site.Danmaku, now time.Time) {
	if at, ok := d.echo[dm.Text]; ok {
		delete(d.echo, dm.Text)
		if now.Sub(at) <= liveEchoWithin {
			return
		}
	}
	if d.style.blocked(dm.Text, dm.User) || d.style.hidden(1, dm.Color) {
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
	d.push(flyingDanmaku{Danmaku: dm, at: now})
}

// addMine flies text, just sent from here, at once and framed, as B 站
// does, rather than waiting for the room to echo it.
func (d *liveDanmaku) addMine(text string, now time.Time) {
	if d.echo == nil || len(d.echo) > 50 {
		d.echo = map[string]time.Time{}
	}
	d.echo[text] = now
	d.push(flyingDanmaku{Danmaku: site.Danmaku{Text: text, Color: 0xFFFFFF}, at: now, mine: true})
}

func (d *liveDanmaku) push(f flyingDanmaku) {
	d.nextID++
	f.id, f.lane = d.nextID, laneUnset
	d.flying = append(d.flying, f)
	if n := len(d.flying) - liveDanmakuMax; n > 0 {
		d.flying = append(d.flying[:0], d.flying[n:]...)
	}
}

// view draws the comments in flight over the whole of its parent; the one
// under the pointer stops, with its bar (dmHover).
func (d *liveDanmaku) view(c *ui.Context, host dmHost) {
	now := time.Now()
	st := d.style
	scroll, size, laneH := st.scroll(), st.size(), st.lane()
	held := func(id int) bool { return d.hov.on && d.hov.held == stillKey{-1, id} }
	left := d.flying[:0]
	for _, dm := range d.flying {
		gone := now.Sub(dm.at) >= scroll+danmakuWait(scroll)
		if dm.lane >= 0 {
			gone = now.Sub(dm.at)-dm.wait >= scroll
		}
		if !gone || held(dm.id) {
			left = append(left, dm)
		}
	}
	clear(d.flying[len(left):])
	d.flying = left
	if !d.on || len(d.flying) == 0 {
		d.hov.release()
		return
	}
	c.AnimationFrame()
	alpha := st.opacity()
	layer := ui.Box(c.Key("live-danmaku")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Clip().
		Cursor(ui.CursorPointer)
	d.hov.selectable(layer, !st.NoSelect)
	if released, key, at := d.hov.track(layer); released {
		// Let go of, it sets off again from where it stopped.
		for i := range d.flying {
			if dm := &d.flying[i]; dm.id == key.i && dm.lane >= 0 {
				f := resume(at.X, textWidth(dm.Text, size), d.hov.size.W)
				dm.wait = now.Sub(dm.at) - time.Duration(float64(f)*float64(scroll))
			}
		}
	}
	flying := d.flying
	layer.Draw(func(p *ui.Painter, r ui.Rect) {
		d.hov.hits = d.hov.hits[:0]
		lanes := st.lanes(r.H)
		d.place(flying, lanes, r.W, size, scroll)
		for _, dm := range flying {
			if !dm.mine && st.blocked(dm.Text, dm.User) {
				continue // blocked since it came
			}
			w := textWidth(dm.Text, size)
			f := float32(now.Sub(dm.at)-dm.wait) / float32(scroll)
			var x float32
			switch {
			case dm.lane < 0:
				continue // dropped
			case held(dm.id):
				x = r.X + d.hov.r.X // stopped where the pointer caught it
			case f < 0 || f >= 1:
				continue // waiting for its lane, or gone
			default:
				x = r.X + r.W - f*(r.W+w)
			}
			y := r.Y + 4 + float32(dm.lane%lanes)*laneH
			tw, th := drawDanmaku(p, x, y, dm.Text, st.Font, size, dm.Color, alpha, dm.mine, held(dm.id))
			d.hov.draw(r, ui.Rect{X: x, Y: y, W: tw, H: th}, stillKey{-1, dm.id}, dm.Text, dm.User)
		}
	})
	d.hov.barView(c, host) // over the layer, which paints over what it holds
}

// place gives those of flying without a lane one (placeScrolling).
func (d *liveDanmaku) place(flying []flyingDanmaku, lanes int, width, size float32, scroll time.Duration) {
	if len(flying) == 0 {
		return
	}
	slots := make([]scrollSlot, len(flying))
	for i, dm := range flying {
		at := dm.at.Sub(flying[0].at)
		slots[i] = scrollSlot{at: at, w: textWidth(dm.Text, size), lane: dm.lane, start: at + dm.wait, mine: dm.mine}
	}
	placeScrolling(slots, lanes, width, scroll, d.style.limit(lanes))
	for i, sl := range slots {
		flying[i].lane, flying[i].wait = sl.lane, sl.start-sl.at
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
			pw.chat.addMine(text, time.Now())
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
