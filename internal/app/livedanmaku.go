package app

import (
	"context"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	netimage "myvideo/internal/pics"
	"myvideo/internal/site"
	"myvideo/internal/vod"
)

const (
	liveDanmakuMax = 120              // comments in flight at once; a busier chat leaves out what comes last (push)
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
	fly    dmFly // shows them over a player's layer

	texts dmTexts                   // the text of those flying, shaped
	pics  map[string]ui.ImageSource // the pictures of the emoji of those flying, by url, as loaded by view
	block []string                  // the block words blocked was worked out for
	slots []scrollSlot

	list chatList // what the room said, for the side panel (livechat.go)
}

type flyingDanmaku struct {
	site.Danmaku
	at      time.Time
	lane    int           // laneUnset until it is drawn, then its lane or laneDropped
	wait    time.Duration // how long after at it set off, its lane busy
	id      int           // for dmHover, as stillKey{-1, id}
	mine    bool          // sent from here: framed, never left out
	blocked bool          // by a block word added since it came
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
	if d.style.blocked(dm.Text, dm.User) {
		return
	}
	d.list.note(dm, false, now)
	if d.style.hidden(1, dm.Color) {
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
// does, rather than waiting for the room to echo it; emotes are the
// pictures of the emoji it may name, from the picker's panel.
func (d *liveDanmaku) addMine(text string, emotes map[string]string, now time.Time) {
	if d.echo == nil || len(d.echo) > 50 {
		d.echo = map[string]time.Time{}
	}
	d.echo[text] = now
	dm := site.Danmaku{Text: text, Color: 0xFFFFFF, Emotes: emotes}
	d.list.note(dm, true, now)
	d.push(flyingDanmaku{Danmaku: dm, at: now, mine: true})
}

// push adds f to those in flight. Past liveDanmakuMax it makes room by
// letting go of the oldest not yet given a lane (come since the last
// frame), or else leaves f out: one given a lane, crossing the picture or
// about to, is never cut off, so a flood drops what comes last. One's own
// always flies, in place of the oldest other but the one held.
func (d *liveDanmaku) push(f flyingDanmaku) {
	if len(d.flying) >= liveDanmakuMax {
		i := slices.IndexFunc(d.flying, func(dm flyingDanmaku) bool { return dm.lane < 0 && !dm.mine })
		if i < 0 && f.mine {
			held := func(dm flyingDanmaku) bool { return d.hov.on && d.hov.held == stillKey{-1, dm.id} }
			i = slices.IndexFunc(d.flying, func(dm flyingDanmaku) bool { return !dm.mine && !held(dm) })
			if i < 0 { // all one's own, but the one held: the oldest of one's own
				i = max(0, slices.IndexFunc(d.flying, func(dm flyingDanmaku) bool { return !held(dm) }))
			}
		}
		if i < 0 {
			return
		}
		d.flying = slices.Delete(d.flying, i, i+1)
	}
	d.nextID++
	f.id, f.lane = d.nextID, laneUnset
	d.flying = append(d.flying, f)
}

// view draws the comments in flight over the whole of its parent; the one
// under the pointer stops, with its bar (dmHover). Only the layer is
// painted again as they fly (askDanmakuFrame): the window's view is not
// built again for them.
func (d *liveDanmaku) view(c *ui.Context, host dmHost) {
	d.prune(time.Now())
	if !d.on {
		d.hov.release()
		d.fly.stop()
		return
	}
	// Over a player's layer they fly by themselves, looked at between
	// frames; else each frame paints them.
	d.fly.over(host.surf, c.Zoom(), func() {
		if d.fly.box.W > 0 && d.paint(nil, d.fly.box, time.Now()) {
			d.fly.wake(flyEvery)
		}
	})
	if len(d.flying) == 0 && !d.fly.flying() {
		d.hov.release()
		return
	}
	st := d.style
	layer := ui.Box(c.Key("live-danmaku")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Clip()
	if released, key, at := d.hov.track(d.hov.catcher(c, layer, !st.NoSelect)); released {
		// Let go of, it sets off again from where it stopped.
		scroll := st.scroll()
		for i := range d.flying {
			if dm := &d.flying[i]; dm.id == key.i && dm.lane >= 0 {
				f := resume(at.X, d.shaped(*dm).w, d.hov.size.W)
				dm.wait = time.Since(dm.at) - time.Duration(float64(f)*float64(scroll))
			}
		}
	}
	d.loadPics(c)
	layer.Draw(func(p *ui.Painter, r ui.Rect) {
		if d.fly.flying() {
			d.fly.box = r
			d.fly.tick()
		} else if d.paint(p, r, p.Now()) {
			askDanmakuFrame(p)
		}
	})
	d.hov.barView(c, host) // over the layer, which paints over what it holds
}

// prune lets go of those gone by now, and those dropped for want of a
// lane, but the one held.
func (d *liveDanmaku) prune(now time.Time) {
	scroll := d.style.scroll()
	left := d.flying[:0]
	for _, dm := range d.flying {
		gone := dm.lane == laneDropped || now.Sub(dm.at) >= scroll+danmakuWait(scroll)
		if dm.lane >= 0 {
			gone = now.Sub(dm.at)-dm.wait >= scroll
		}
		if !gone || d.hov.on && d.hov.held == (stillKey{-1, dm.id}) {
			left = append(left, dm)
		}
	}
	clear(d.flying[len(left):])
	d.flying = left
}

// paint draws those flying at now in r, reporting whether any is left,
// for another frame.
func (d *liveDanmaku) paint(p *ui.Painter, r ui.Rect, now time.Time) bool {
	d.prune(now)
	st := d.style
	scroll, size, alpha := st.scroll(), st.size(), st.opacity()
	d.texts.begin(st, size, alpha)
	if !slices.Equal(d.block, st.Block) { // block words added or taken away since they came
		d.block = slices.Clone(st.Block)
		for i := range d.flying {
			dm := &d.flying[i]
			dm.blocked = !dm.mine && st.blocked(dm.Text, dm.User)
		}
	}
	held := func(id int) bool { return d.hov.on && d.hov.held == stillKey{-1, id} }
	d.hov.hits = d.hov.hits[:0]
	lanes := st.lanes(r.H)
	d.place(d.flying, lanes, r.W, scroll)
	for _, dm := range d.flying {
		if dm.blocked {
			continue
		}
		t := d.shaped(dm)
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
			x = r.X + r.W - f*(r.W+t.w)
		}
		y := st.laneY(r, dm.lane, lanes)
		var speed float32
		if d.fly.flying() {
			if !held(dm.id) {
				speed = (r.W + t.w) / float32(scroll.Seconds())
			}
			d.fly.items = append(d.fly.items, dmDrawn{key: stillKey{-1, dm.id}, t: t, x: x - r.X, y: y - r.Y, speed: speed, alpha: alpha, mine: dm.mine, held: held(dm.id), pics: d.pics})
		} else {
			drawDanmaku(p, x, y, t, alpha, dm.mine, held(dm.id), !held(dm.id))
			drawEmotes(p, x, y, t, d.pics)
		}
		d.hov.draw(r, ui.Rect{X: x, Y: y, W: t.w, H: t.h}, speed, stillKey{-1, dm.id}, dm.Text, dm.User)
	}
	if d.fly.flying() {
		d.fly.show(now)
	}
	return len(d.flying) > 0
}

// shaped is dm's text shaped, its emoji left as boxes for their pictures.
func (d *liveDanmaku) shaped(dm flyingDanmaku) *dmText {
	return d.texts.getEmotes(dm.Text, dm.Color, dm.Emotes, dm.Sticker)
}

// loadPics asks for the pictures of the emoji of those flying, for paint,
// which has no Context to; the view is built again as each comes.
func (d *liveDanmaku) loadPics(c *ui.Context) {
	var pics map[string]ui.ImageSource
	load := func(u string) {
		if _, ok := pics[u]; ok {
			return
		}
		if pics == nil {
			pics = map[string]ui.ImageSource{}
		}
		pics[u], _ = netPicLoad(c, u, netimage.Options{MaxSide: emoteSide})
	}
	for _, dm := range d.flying {
		if dm.Sticker != "" {
			load(dm.Sticker)
		}
		for _, u := range dm.Emotes {
			load(u)
		}
	}
	d.pics = pics
}

// place gives those of flying without a lane one (placeScrolling).
func (d *liveDanmaku) place(flying []flyingDanmaku, lanes int, width float32, scroll time.Duration) {
	if len(flying) == 0 {
		return
	}
	slots := slices.Grow(d.slots[:0], len(flying))[:len(flying)]
	d.slots = slots
	for i, dm := range flying {
		at := dm.at.Sub(flying[0].at)
		slots[i] = scrollSlot{at: at, w: d.shaped(dm).w, lane: dm.lane, start: at + dm.wait, mine: dm.mine}
	}
	placeScrolling(slots, lanes, width, scroll, d.style.limit(lanes))
	for i, sl := range slots {
		flying[i].lane, flying[i].wait = sl.lane, sl.start-sl.at
	}
}

// chatReader is what reads the room's chat: the site, or the platform's
// account where the site cannot alone (抖音); nil for none.
func (pw *playerWindow) chatReader() site.DanmakuReader { return pw.app.chatReader(pw.site) }

// chatReader is what reads the chat of s's rooms: s, or the platform's
// account where s cannot alone (抖音); nil for none.
func (a *App) chatReader(s site.Site) site.DanmakuReader {
	if r, ok := s.(site.DanmakuReader); ok {
		return r
	}
	if st := a.vodFor(s.ID()); st != nil {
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

// come takes in dm, which the room just said. While danmaku fly over the
// player's layer and no list of them shows, there is nothing to draw the
// window for; its emoji's pictures are asked for by a frame (loadPics).
func (d *liveDanmaku) come(dm site.Danmaku, listed bool) (drawn bool) {
	now := time.Now()
	d.add(dm, now)
	if listed || !d.fly.flying() || len(dm.Emotes) > 0 || dm.Sticker != "" {
		return false
	}
	d.fly.wake(0)
	return true
}

// startChat reads the room's chat into pw.chat until the window closes,
// connecting again when it drops. It runs once, for a site that has a chat.
func (pw *playerWindow) startChat(d *site.Detail) {
	r := pw.chatReader()
	if r == nil || pw.chatCancel != nil || pw.closed { // closed: OnClosed would never cancel it
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	pw.chatCancel = cancel
	readChat(ctx, r, d, pw.key, func(dm site.Danmaku) {
		onMain(func() {
			if !pw.closed && !pw.chat.come(dm, pw.side) {
				pw.win.Invalidate()
			}
		})
	})
}

// readChat reads the chat of room d with r, handing each danmaku to add,
// until ctx ends, connecting again, later each time, when it drops.
func readChat(ctx context.Context, r site.DanmakuReader, d *site.Detail, key string, add func(site.Danmaku)) {
	go func() {
		devAdd(devChats, 1)
		defer devAdd(devChats, -1)
		wait := 3 * time.Second
		for ctx.Err() == nil {
			began := time.Now()
			err := r.ReadDanmaku(ctx, d, add)
			if ctx.Err() != nil {
				return
			}
			log.Printf("%s chat: %v", key, err)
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
		pw.emoteOpen = false
		return false
	}
	if _, in := auth.Account(); !in {
		pw.emoteOpen = false
		if iconButton(c.Key("dm-login"), iconLogin, "登录"+pw.site.Name()+"后发弹幕", nil).Clicked() {
			// The login is a sheet of the browser window.
			pw.app.loginTo(pw.app.platformFor(pw.site.ID()))
			pw.app.win.Focus()
		}
		return false
	}
	l, emoji := sender.(site.EmoteLister)
	var panel *emotePanel
	if emoji {
		panel = emotePanelFor("live/" + pw.site.ID())
	}
	field, submitted := barEmoteField(c, &pw.dmInput, &pw.dmDraft, panel.pictures())
	typing = field.Focused() || pw.dmDraft != ""
	if emoji {
		btn := iconButton(c.Key("dm-emote"), iconEmote, "表情", nil)
		if btn.Clicked() {
			pw.emoteOpen = !pw.emoteOpen
			if pw.emoteOpen {
				panel.want(liveEmoteFetch(l, pw.detail), pw.update)
			}
		}
		emotePicker(c, "dm-emote-panel", btn, &pw.emoteOpen, panel, func(e emoteItem) { pw.dmInput.insert(e, &pw.dmDraft) })
		typing = typing || pw.emoteOpen
	}
	if !submitted || pw.sending {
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
			pw.chat.addMine(text, panel.emotesIn(text), time.Now())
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
