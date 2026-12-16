package app

import (
	"github.com/egoist/mygo/ui"

	"myvideo/internal/site"
	"myvideo/internal/vod"
)

// A room on air a swipe feed brings (vod.Video.LiveRoom, as Douyin's 推荐
// with 直播 not skipped by 推荐过滤) shows as a card in its place: its cover, the
// streamer, how many watch, and a button that opens it in a live window.
// It does not play in the swipe page: a second player there would hold
// another decoder, which on Windows the other may need.

// liveCard is the room's card on the stage.
func (vw *videoWindow) liveCard(c *ui.Context) {
	v := vw.video
	stageWait(c, v.Cover, func() {
		avatarImage(c, v.Author.Avatar, 72)
		ui.Text(c, v.Author.Name).FontSize(17).FontWeight(700).TextColor(colOnMedia).SingleLine().Ellipsis("…").MaxWidth(420)
		reason := v.Reason
		if reason == "" {
			reason = "直播中"
		}
		liveBadge(c, reason)
		if v.Title != "" {
			ui.Text(c, v.Title).FontSize(13).TextColor(colOnMediaMuted).MaxLines(2).Ellipsis("…").TextAlign(ui.Center).MaxWidth(420)
		}
		if iconPill(c.Key("live-enter"), iconEnter, "进入直播间", true).Clicked() {
			vw.enterLive()
		}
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
