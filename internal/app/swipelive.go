package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/site"
	"myvideo/internal/vod"
)

// A room on air a swipe feed brings (vod.Video.LiveRoom, as Douyin's 推荐
// with 直播 not skipped by 推荐过滤) plays in its place, as on Douyin's own
// page: its stream in the window's one player (vw.player, so that it holds
// no second decoder), its chat flying over it, the streamer and the title
// at the bottom left, and 进入直播间 on the rail, which opens it in a live
// window, where danmaku are sent and the line is chosen.

// swipeRoom is the room the swipe page plays.
type swipeRoom struct {
	id         string // the list's vod.Video.ID it is
	site       site.Site
	detail     *site.Detail
	qualities  []site.Quality
	quality    string // the chosen quality's name
	stream     site.Stream
	line       int
	chat       *liveDanmaku
	chatCancel context.CancelFunc
	offline    bool      // the streamer went off air
	drops      int       // the stream's drops since it last played a while
	playedAt   time.Time // when the stream last started to play
	pausedAt   time.Time // when it was paused: paused a while, it plays on at the live edge
}

// liveStale is how long a room may stay paused before playing on reads it
// anew, at its live edge, rather than from where it stopped.
const liveStale = 20 * time.Second

// newRoom is the room of the video showing; nil when the platform has no
// live site to read it from.
func (vw *videoWindow) newRoom() *swipeRoom {
	p := vw.app.platformFor(vw.st.p.ID())
	if p == nil || p.live == nil {
		return nil
	}
	return &swipeRoom{id: vw.video.ID, site: p.live, chat: newLiveDanmaku(&vw.app.danmaku)}
}

// closeRoom lets go of the room's chat, as the window goes on to another
// video or lets go of what it plays.
func (vw *videoWindow) closeRoom() {
	if rm := vw.room; rm != nil {
		if rm.chatCancel != nil {
			rm.chatCancel()
		}
		vw.room = nil
	}
}

// loadRoom plays the room showing from line on, the lines read anew unless
// sameStream; loadFrom has stopped what played and made ctx.
func (vw *videoWindow) loadRoom(ctx context.Context, line int, sameStream bool) {
	rm := vw.room
	if rm == nil || rm.id != vw.video.ID {
		vw.closeRoom()
		if rm = vw.newRoom(); rm == nil {
			vw.status, vw.err = "", errors.New("没有打开"+vw.st.p.Name()+"直播")
			return
		}
		vw.room = rm
	}
	rm.offline = false
	vw.status = "正在进入直播间…"
	s, roomID := rm.site, vw.video.LiveRoom
	detail, qualities, quality, stream := rm.detail, rm.qualities, rm.quality, rm.stream
	pref := vw.app.liveQualityFor(s.ID())
	if !sameStream || len(stream.URLs) == 0 {
		stream, line = site.Stream{}, 0
	}
	go func() {
		if len(stream.URLs) == 0 {
			var err error
			detail, qualities, quality, stream, err = roomStream(ctx, s, roomID, detail, qualities, quality, pref)
			if err != nil {
				vw.roomFailed(ctx, rm, err)
				return
			}
			vw.win.Update(func() {
				if ctx.Err() == nil && vw.room == rm {
					rm.detail, rm.qualities, rm.quality, rm.stream = detail, qualities, quality, stream
					vw.startRoomChat(rm)
				}
			})
		}
		for i := line; i < len(stream.URLs); i++ {
			vw.setStatus(fmt.Sprintf("正在连接直播（线路 %d/%d）…", i+1, len(stream.URLs)))
			lctx, lcancel := context.WithTimeout(ctx, lineTimeout)
			pl, err := openStream(lctx, stream.URLs[i], stream.Headers, true)
			lcancel()
			if ctx.Err() != nil {
				if pl != nil {
					pl.Close()
				}
				return
			}
			if err != nil {
				log.Printf("%s room line %d: %v", vw.key, i+1, err)
				continue
			}
			vw.win.Update(func() {
				if ctx.Err() != nil || vw.room != rm {
					pl.Close()
					return
				}
				vw.playRoom(rm, pl, i)
			})
			return
		}
		vw.roomFailed(ctx, rm, errors.New("所有线路都连不上"))
	}()
}

// roomStream reads what a room plays: its detail and qualities when not
// yet read (pref picking the quality the first time), and the lines of the
// chosen quality, whose name it returns.
func roomStream(ctx context.Context, s site.Site, roomID string, detail *site.Detail, qualities []site.Quality, quality, pref string) (*site.Detail, []site.Quality, string, site.Stream, error) {
	var err error
	if detail == nil {
		if detail, err = s.Detail(ctx, roomID); err != nil {
			return nil, nil, "", site.Stream{}, err
		}
		if qualities, err = s.Qualities(ctx, detail); err != nil {
			return nil, nil, "", site.Stream{}, err
		}
		if !hasQuality(qualities, quality) {
			quality = pickLiveQuality(qualities, pref)
		}
	}
	if len(qualities) == 0 {
		return nil, nil, "", site.Stream{}, errors.New("直播间没有可播放的清晰度")
	}
	q := qualities[0]
	for _, c := range qualities {
		if c.Name == quality {
			q = c
		}
	}
	st, err := s.Stream(ctx, detail, q)
	if err == nil && len(st.URLs) == 0 {
		err = errors.New("直播间没有可播放的线路")
	}
	if err != nil {
		return nil, nil, "", site.Stream{}, err
	}
	return detail, qualities, q.Name, st, nil
}

// playRoom plays pl, the room's line i.
func (vw *videoWindow) playRoom(rm *swipeRoom, pl *streamPlayer, i int) {
	pl.SetMuted(vw.muted)
	pl.SetVolume(vw.volume)
	if sw := vw.embed; sw != nil && sw.own == nil && sw.shown != vw.app.frame {
		sw.resume = true // the browser went to another page meanwhile: play on its return
	} else {
		pl.Play()
	}
	vw.player, vw.status, vw.err = pl, "", nil
	rm.line, rm.playedAt, rm.pausedAt = i, time.Now(), time.Time{}
}

// roomFailed shows err, or that the streamer is off air.
func (vw *videoWindow) roomFailed(ctx context.Context, rm *swipeRoom, err error) {
	if ctx.Err() != nil {
		return
	}
	vw.win.Update(func() {
		if ctx.Err() != nil || vw.room != rm {
			return
		}
		vw.status = ""
		if errors.Is(err, site.ErrOffline) {
			vw.roomOffline(rm)
			return
		}
		vw.err = err
	})
}

// roomOffline is a room found off air. Gone to off air, as a room the feed
// brought a while ago, it is passed by the way the list was going, as on
// Douyin's own page; gone off air as it played, it says so, its card
// staying, as at the list's end.
func (vw *videoWindow) roomOffline(rm *swipeRoom) {
	rm.offline = true
	if q := vw.swipe; q != nil && rm.playedAt.IsZero() {
		vw.step(cmp.Or(q.dir, 1))
	}
}

// roomDropped plays on after the stream stopped, as the live window does
// (playerWindow.dropped): the next line, then fresh lines, waiting longer
// the more it drops in a row; after a few the room is read anew, which
// finds a streamer gone off air.
func (vw *videoWindow) roomDropped(rm *swipeRoom) {
	if time.Since(rm.playedAt) > time.Minute {
		rm.drops = 0
	}
	rm.drops++
	next, same := rm.line+1, true
	if next >= len(rm.stream.URLs) {
		next, same = 0, false
	}
	if rm.drops > 3 {
		rm.detail, next, same = nil, 0, false
	}
	wait := reconnectWait(rm.drops)
	if wait == 0 {
		vw.loadFrom(0, 0, -1, next, same)
		return
	}
	vw.stop()
	vw.status = fmt.Sprintf("连接中断，%d 秒后重连…", int(wait/time.Second))
	time.AfterFunc(wait, func() {
		if vw.win.IsDestroyed() {
			return
		}
		vw.win.Update(func() {
			if vw.room == rm && vw.player == nil && vw.cancel == nil && vw.err == nil {
				vw.loadFrom(0, 0, -1, next, same)
			}
		})
	})
}

// startRoomChat reads the room's chat into rm.chat until the room is let
// go of, connecting again when it drops, as the live window does.
func (vw *videoWindow) startRoomChat(rm *swipeRoom) {
	r := vw.app.chatReader(rm.site)
	if r == nil || rm.chatCancel != nil || rm.detail == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	rm.chatCancel = cancel
	readChat(ctx, r, rm.detail, vw.key, func(dm site.Danmaku) {
		vw.win.Update(func() {
			if ctx.Err() == nil {
				rm.chat.add(dm, time.Now())
			}
		})
	})
}

// playOn plays on what is paused; a room paused a while is read anew, at
// its live edge.
func (vw *videoWindow) playOn() {
	pl := vw.player
	if pl == nil {
		return
	}
	if rm := vw.room; rm != nil && !rm.pausedAt.IsZero() && time.Since(rm.pausedAt) > liveStale {
		vw.loadFrom(0, 0, -1, rm.line, true)
		return
	}
	if vw.room != nil {
		vw.room.pausedAt = time.Time{}
	}
	pl.Play()
}

// pausePlayer pauses what plays, noting when, for playOn.
func (vw *videoWindow) pausePlayer() {
	if pl := vw.player; pl != nil && !pl.Paused() {
		pl.Pause()
		if vw.room != nil {
			vw.room.pausedAt = time.Now()
		}
	}
}

// roomPicture is the room's stream with its chat over it, or its card
// while it opens, is off air or would not open.
func (vw *videoWindow) roomPicture(c *ui.Context) {
	pl, rm := vw.player, vw.room
	if pl == nil || rm == nil {
		vw.liveCard(c)
		return
	}
	if vw.surf().picture(c, pl, !vw.hud.shown).OnClick(vw.togglePlay).DoubleClicked() {
		vw.toggleFull()
	}
	if err := pl.Err(); err != nil {
		log.Printf("%s room line %d: %v", vw.key, rm.line+1, err)
		vw.roomDropped(rm)
		return
	}
	vw.preloadNext()
	rm.chat.view(c, dmHost{vw.app, vw.say})
}

// liveCard is the room's card on the stage while its stream opens: its
// cover, the streamer, how many watch, and what keeps it.
func (vw *videoWindow) liveCard(c *ui.Context) {
	v := vw.video
	rm := vw.room
	stageWait(c, v.Cover, func() {
		ui.Box(c).Size(76, 76).Radius(38).Shrink(0).Clip().Background(ui.RGBA(255, 255, 255, 0.12)).Border(2, colLive).Children(func() {
			avatarImage(c, v.Author.Avatar, 76)
		})
		ui.Text(c, v.Author.Name).FontSize(17).FontWeight(700).TextColor(colOnMedia).SingleLine().Ellipsis("…").MaxWidth(420)
		switch {
		case rm != nil && rm.offline:
			offlineBadge(c)
		default:
			liveBadge(c, roomReason(v, rm))
		}
		if v.Title != "" {
			ui.Text(c, v.Title).FontSize(13).TextColor(colOnMediaMuted).MaxLines(2).Ellipsis("…").TextAlign(ui.Center).MaxWidth(420)
		}
		ui.Box(c).Height(4)
		switch {
		case rm != nil && rm.offline:
			ui.Text(c, "直播已结束").FontSize(15).FontWeight(700).TextColor(colOnMedia)
			if iconPill(c.Key("live-next"), iconNext, "下一条（↓）", true).Clicked() {
				vw.step(1)
			}
		case vw.err != nil:
			stageError(c, vw.err)
			ui.Row(c).Gap(10).Children(func() {
				if iconPill(c.Key("live-retry"), iconReload, "重试", true).Clicked() {
					if rm != nil {
						rm.detail, rm.drops = nil, 0
					}
					vw.load(0, 0, -1)
				}
				if iconPill(c.Key("live-enter"), iconEnter, "进入直播间", false).Clicked() {
					vw.enterLive()
				}
			})
		default:
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c)
				ui.Text(c, cmp.Or(vw.status, "正在进入直播间…")).TextColor(colOnMediaMuted)
			})
		}
	})
}

// roomReason is how many watch the room, as its detail or the feed says.
func roomReason(v vod.Video, rm *swipeRoom) string {
	if rm != nil && rm.detail != nil && rm.detail.Online > 0 {
		return count(rm.detail.Online) + "人在看"
	}
	return cmp.Or(v.Reason, "直播中")
}

// roomCaption is the room's caption, as a video's (swipeCaption): the
// streamer and how many watch over its title, and the live badge at the
// top left, as its cover shows them (swipeCover). It reports whether the
// pointer is on it.
func (vw *videoWindow) roomCaption(c *ui.Context, shown bool) bool {
	v, rm := vw.video, vw.room
	title := v.Title
	if rm != nil && rm.detail != nil {
		title = cmp.Or(rm.detail.Title, title)
		v.Author.Name = cmp.Or(rm.detail.User, v.Author.Name)
	}
	liveBadge(c, roomReason(v, rm)).Absolute().Top(16).Left(captionLeft).ZIndex(dmCatchZ + 1)
	open := vw.capOpen == v.ID
	hovered := false
	author := v.Author
	var onAuthor func()
	if author.ID != "" {
		onAuthor = func() { vw.openAuthor(author) }
	}
	col := captionBody(c, author.Name, "直播中", title, open, &hovered, nil, func() {
		if open {
			vw.capOpen = ""
		} else {
			vw.capOpen = v.ID
		}
	}, onAuthor)
	col.Background(ui.Transparent)
	fadeRise(col, shown).ZIndex(dmCatchZ + 1)
	if h := col.LayoutBounds().H; h > 0 {
		fade(captionShade(c).Height(h), shown).ZIndex(captionShadeZ)
	}
	return shown && hovered
}

// roomRail is the rail of a room: the streamer ringed in live red, and
// 进入直播间. It reports whether the pointer is on it.
func (vw *videoWindow) roomRail(c *ui.Context, shown bool, h float32) bool {
	icon, gap := float32(34), float32(14)
	if h > 0 && h < 680 {
		icon, gap = 28, 8
	}
	author := vw.video.Author
	col := ui.Column(c.Key("room-rail")).Absolute().Right(14).Bottom(captionLow).Gap(gap).AlignItems(ui.Center).ZIndex(dmCatchZ + 2)
	fadeRise(col, shown).Children(func() {
		size := icon + 16
		a := ui.ButtonBase(c.Key("room-avatar")).Size(size, size).Radius(size/2).Clip().Shrink(0).Margin(0, 0, 2, 0).
			Background(ui.RGBA(255, 255, 255, 0.18)).Border(2, colLive).Center().FocusRing(false).Cursor(ui.CursorPointer).
			Label(author.Name).Tooltip(author.Name)
		a.Children(func() {
			if !avatarImage(c, author.Avatar, size) {
				ui.Text(c, firstRune(author.Name)).FontSize(size * 0.4).FontWeight(700).TextColor(colOnMedia)
			}
		})
		if a.Clicked() && author.ID != "" {
			vw.openAuthor(author)
		}
		if railButton(c, "rail-room", iconEnter, "进入直播间", "直播间", colOnMedia, icon).Clicked() {
			vw.enterLive()
		}
	})
	return shown && col.Hovered()
}

// roomControls are the bar of a room: play, stepping through the list,
// 直播中, the danmaku; then the quality, the volume and barTail.
func (vw *videoWindow) roomControls(c *ui.Context) {
	b, pl, rm := &vw.bar, vw.player, vw.room
	vw.typing = false
	barRow(c, b, func() {
		fit := newBarFit(b, 38+34*2+8+64+96+34*5+4*8)
		showDm := rm != nil && vw.app.chatReader(rm.site) != nil && fit.take(38)
		showDmSet := showDm && fit.take(38)
		showQuality := rm != nil && len(rm.qualities) > 1 && fit.take(84)
		if pl != nil && barPlay(c, !pl.Paused()).Clicked() { // its card has nothing to play yet
			vw.togglePlay()
		}
		vw.swipeButtons(c)
		barGap(c)
		ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
			switch {
			case pl != nil && !pl.Paused():
				ui.Box(c).Size(7, 7).Radius(4).Background(colLive)
				ui.Text(c, "直播中").FontSize(12).FontWeight(700).TextColor(colOnMedia).SingleLine()
			case pl != nil:
				ui.Text(c, "已暂停").FontSize(12).FontWeight(700).TextColor(colOnMediaMuted).SingleLine()
			}
		})
		if showDm {
			barGap(c)
			if barDanmaku(c.Key("dm"), rm.chat.on).Clicked() {
				vw.toggleDanmaku()
			}
			if showDmSet {
				barDanmakuSettings(c, vw.app, b)
			}
		}
		ui.Spacer(c)
		if showQuality {
			names := make([]string, len(rm.qualities))
			for i, q := range rm.qualities {
				names[i] = q.Name
			}
			if o := barPick(c, "rquality", "清晰度", rm.quality, names, &b.qualityOpen); o != "" && o != rm.quality {
				rm.quality = o
				vw.load(0, 0, -1)
			}
		}
		barVolume(c, b, &vw.muted, &vw.volume, vw.setSound)
		vw.barTail(c)
	})
}

// roomSide is the side panel of a room in the swipe page: its chat as a
// list, and the way to the live window to send one.
func (vw *videoWindow) roomSide(c *ui.Context) {
	reading := true
	var d *liveDanmaku
	if rm := vw.room; rm != nil {
		d, reading = rm.chat, vw.app.chatReader(rm.site) != nil
	}
	chatSide(c, d, vw.st.p.ID(), reading, func() { vw.sidebar = false }, func() {
		t := c.Theme()
		ui.Row(c).Padding(10, 14, 12, 18).Gap(10).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Text(c, "发弹幕请进入直播间").FontSize(12.5).TextColor(t.TextMuted).Grow(1)
			if iconPill(c.Key("side-live-enter"), iconEnter, "进入直播间", true).Clicked() {
				vw.enterLive()
			}
		})
	})
}

// enterLive opens the room showing in a live window.
func (vw *videoWindow) enterLive() {
	v := vw.video
	p := vw.app.platformFor(vw.st.p.ID())
	if p == nil || p.live == nil {
		vw.say("没有打开" + vw.st.p.Name() + "直播")
		return
	}
	vw.app.openRoom(p.live, site.Room{ID: v.LiveRoom, Title: v.Title, Cover: v.Cover, User: v.Author.Name, Avatar: v.Author.Avatar})
}

// syncFeedFilter tells the platforms whose swipe feeds bring ads, rooms
// on air and 图文 posts what to skip, as 设置 says.
func (a *App) syncFeedFilter() {
	for _, st := range a.vods {
		if ff, ok := st.p.(vod.FeedFilterer); ok {
			ff.SetFeedFilter(a.feedFilter)
		}
	}
}

// hasFeedFilter reports whether a platform's swipe feed can be filtered.
func (a *App) hasFeedFilter() bool {
	for _, st := range a.vods {
		if _, ok := st.p.(vod.FeedFilterer); ok {
			return true
		}
	}
	return false
}
