package app

// 播完后 (设置 › 播放): as a video ends — its last part — the window plays
// the next of its collection (合集), or, if so chosen, the first related
// video, after a countdown that can be canceled or skipped.

import (
	"fmt"
	"log"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"myvideo/internal/vod"
)

const (
	autoplayStop    = "停止"
	autoplaySeries  = "连播合集"
	autoplayRelated = "合集和推荐"
)

// autoplayChoices are 播完后's choices; the first is a fresh install's.
var autoplayChoices = []string{autoplaySeries, autoplayRelated, autoplayStop}

// autoplayWait is the countdown before the next video plays.
const autoplayWait = 5 * time.Second

func (a *App) autoplayMode() string {
	for _, m := range autoplayChoices {
		if m == a.autoplay {
			return m
		}
	}
	return autoplayChoices[0]
}

// loadRelated reads the related videos, once.
func (vw *videoWindow) loadRelated() {
	if vw.relLoaded {
		return
	}
	vw.relLoaded = true
	p, id, ctx := vw.st.p, vw.video.ID, vw.context()
	go func() {
		vs, err := p.Related(ctx, id)
		if err != nil {
			log.Printf("%s related: %v", id, err)
		}
		vw.win.Update(func() {
			if vw.video.ID == id {
				vw.related, vw.relErr, vw.relDone = vs, err, true
			}
		})
	}()
}

// nextVideo is what plays when the video ends, and the list it is of: the
// next of its collection, or with 合集和推荐 the first related video not
// this one; nil when nothing does.
func (vw *videoWindow) nextVideo() (*vod.Video, []vod.Video) {
	mode := vw.app.autoplayMode()
	if mode == autoplayStop || vw.swipe != nil || vw.embed != nil || vw.detail == nil {
		return nil, nil
	}
	if items := vw.detail.SeriesItems; len(items) > 0 {
		for i, v := range items {
			if v.ID == vw.video.ID && i+1 < len(items) {
				return &items[i+1], items
			}
		}
	}
	if mode == autoplayRelated {
		vw.loadRelated()
		for i, v := range vw.related {
			if v.ID != vw.video.ID {
				return &vw.related[i], vw.related
			}
		}
	}
	return nil, nil
}

// playNext plays v in this window, as the next of list.
func (vw *videoWindow) playNext(v vod.Video, list []vod.Video) {
	a := vw.app
	a.inPlace = vw
	defer func() { a.inPlace = nil }()
	a.openVideo(vw.st, fixedList(list), v)
}

// endedView is what shows over the picture of a video played through: the
// countdown to the next one, or 播放结束 with 重新播放.
func (vw *videoWindow) endedView(c *ui.Context, pl *streamPlayer) {
	if vw.detail != nil && vw.detail.Series != "" {
		vw.loadSeries(vw.detail)
	}
	next, list := vw.nextVideo()
	now := c.Now()
	if next != nil && !vw.nextCanceled && vw.nextAt.IsZero() {
		vw.nextAt = now.Add(autoplayWait)
	}
	replay := func() {
		vw.nextAt, vw.nextCanceled = time.Time{}, false
		pl.Seek(0)
		pl.Play()
	}
	ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(14).Background(colScrim).Children(func() {
		if next == nil || vw.nextCanceled {
			ui.Text(c, "播放结束").FontSize(17).FontWeight(700).TextColor(colOnMedia)
			if iconPill(c.Key("replay"), iconReload, "重新播放", true).Clicked() {
				replay()
			}
			return
		}
		left := vw.nextAt.Sub(now)
		if left <= 0 {
			v := *next
			vw.nextAt, vw.nextCanceled = time.Time{}, true // once: the window it opens takes this one's place
			vw.win.Update(func() { vw.playNext(v, list) }) // after this frame: it closes this window
			return
		}
		c.After(min(left, 250*time.Millisecond))
		ui.Text(c, fmt.Sprintf("%d 秒后播放下一个", int((left+time.Second-1)/time.Second))).FontSize(13).TextColor(colOnMediaMuted)
		ui.Row(c).Gap(12).AlignItems(ui.Center).MaxWidth(440).Children(func() {
			ui.Box(c).Size(128, 72).Radius(8).Clip().Shrink(0).Background(ui.RGBA(255, 255, 255, 0.12)).Children(func() {
				if next.Cover != "" {
					netPic(c, next.Cover, netimage.Options{MaxSide: 320, Fit: ui.Cover}).Fill()
				}
			})
			ui.Column(c).Shrink(1).Gap(4).Children(func() {
				ui.Text(c, next.Title).FontSize(15).FontWeight(700).TextColor(colOnMedia).MaxLines(2).Ellipsis("…")
				if next.Author.Name != "" {
					ui.Text(c, next.Author.Name).FontSize(12).TextColor(colOnMediaMuted).SingleLine().Ellipsis("…")
				}
			})
		})
		ui.Row(c).Gap(10).Children(func() {
			if iconPill(c.Key("next-now"), iconPlay, "立即播放", true).Clicked() {
				vw.nextAt = now // plays on the next frame
				c.After(0)
			}
			if iconPill(c.Key("next-cancel"), iconClose, "取消连播", false).Clicked() {
				vw.nextCanceled, vw.nextAt = true, time.Time{}
			}
			if iconPill(c.Key("replay"), iconReload, "重新播放", false).Clicked() {
				replay()
			}
		})
	})
}
