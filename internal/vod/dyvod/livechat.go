package dyvod

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"myvideo/internal/dy"
	live "myvideo/internal/site"
	"myvideo/internal/vod"
	"myvideo/internal/webpage"
)

// livePoller is the client's read of a live room's chat.
type livePoller interface {
	LivePoll(room dy.Live) func(context.Context) ([]dy.LiveMessage, time.Duration, error)
}

var _ live.LiveChatReader = (*Provider)(nil)

// LiveChatReader reads 抖音直播's chat for the live site, which cannot
// sign the reads alone.
func (p *Provider) LiveChatReader() live.DanmakuReader { return chatReader{p} }

type chatReader struct{ p *Provider }

// ReadDanmaku polls the room's chat at the pace Douyin asks, handing on
// what people say (not gifts nor entrances) until ctx ends or a read fails.
func (r chatReader) ReadDanmaku(ctx context.Context, d *live.Detail, on func(live.Danmaku)) error {
	lp, ok := r.p.c.(livePoller)
	if !ok {
		return errors.New("dyvod: no live chat")
	}
	if d.ChatID == "" {
		return errors.New("dyvod: the room has no chat id")
	}
	poll := lp.LivePoll(dy.Live{RoomID: d.ChatID, WebRID: d.ID})
	for {
		msgs, wait, err := poll(ctx)
		if err != nil {
			return err
		}
		for _, m := range msgs {
			if m.Text != "" && m.GiftCount == 0 {
				on(live.Danmaku{User: m.User, Text: m.Text, Color: 0xFFFFFF, Badges: chatBadges(m.Badges), Emotes: emotesWith(m.Text, r.p.emojisNow)})
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}

// chatBadges are the honor level and the fan club of a message's sender,
// as Douyin's chat shows them.
func chatBadges(bs []dy.LiveBadge) []live.Badge {
	var out []live.Badge
	for _, b := range bs {
		switch {
		case b.Level == 0:
		case b.Kind == 1:
			out = append(out, live.Badge{Kind: live.BadgeLevel, Level: int(b.Level)})
		case b.Kind == 7:
			out = append(out, live.Badge{Kind: live.BadgeFans, Name: b.Name, Level: int(b.Level)})
		}
	}
	return out
}

// livePage is a hidden page of 抖音直播 (a webpage.Page of LivePageOptions)
// through which danmaku are sent: its own scripts sign the request.
type livePage interface {
	Load(ctx context.Context, url string, shown bool) error
	Eval(ctx context.Context, js string) ([]byte, error)
}

// LivePageOptions is 抖音直播's room page, for the app to make under a
// window and give to UseLivePage. Its video is not loaded: the app plays
// the room itself.
func LivePageOptions() webpage.Options {
	o := PageOptions()
	return webpage.Options{
		Home:            liveHome,
		FullReadyJS:     liveReadyJS,
		UserAgentSuffix: o.UserAgentSuffix, // the device the login is bound to
		Idle:            20 * time.Second,  // a few danmaku in a row reuse it
		BlockMedia:      true,
	}
}

const liveHome = "https://live.douyin.com/"

// liveReadyJS tells, in a room's page, whether its signing scripts are up.
const liveReadyJS = `
if (location.hostname !== "live.douyin.com" || document.readyState !== "complete") return "wait";
return typeof window.bdms === "object" ? "ready" : "wait";
`

// UseLivePage gives the Provider the page danmaku go to rooms through.
func (p *Provider) UseLivePage(pg livePage) {
	p.mu.Lock()
	p.livePage = pg
	p.mu.Unlock()
}

var _ live.LiveChatSender = (*Provider)(nil)

// LiveChatSender sends danmaku to 抖音直播's rooms as the account signed
// in, through the room's own page.
func (p *Provider) LiveChatSender() live.DanmakuSender { return chatSender{p} }

type chatSender struct{ p *Provider }

func (s chatSender) SendDanmaku(ctx context.Context, d *live.Detail, text string) error {
	if _, signed := s.p.Account(); !signed {
		return vod.ErrLoginRequired
	}
	s.p.mu.Lock()
	pg := s.p.livePage
	s.p.mu.Unlock()
	if pg == nil {
		return errors.New("抖音直播的页面还没准备好")
	}
	if d.ID == "" || d.ChatID == "" {
		return errors.New("直播间信息还没准备好")
	}
	if err := pg.Load(ctx, liveHome+d.ID, false); err != nil {
		return fmt.Errorf("直播间页面没打开：%w", err)
	}
	eval := func(ctx context.Context, js string) (any, error) {
		b, err := pg.Eval(ctx, js)
		var out string // the script returns its answer as a JSON string
		if err == nil {
			err = json.Unmarshal(b, &out)
		}
		return out, err
	}
	_, err := dy.SendLiveComment(ctx, eval, dy.Live{RoomID: d.ChatID, WebRID: d.ID}, text)
	return err
}
