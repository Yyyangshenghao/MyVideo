package app

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"myvideo/internal/vod"
)

// likedPool is how many of an uploader's videos 最热 reads to order by
// likes, where the platform lists none most played first.
const likedPool = 60

// authorView is an uploader's page in the browser: back, their banner
// with the follow button, then 作品 and its count over 最新 · 最热 and
// their videos — Douyin's upright, Bilibili's wide.
func (a *App) authorView(c *ui.Context, st *vodState, ap *authorPage) {
	t := c.Theme()
	l := a.authorShown(st, ap)
	ui.Column(c.Key("author-page-"+ap.id)).Padding(4, 24, 12-cardPadTop).Gap(16).Transition(pageEnter).Children(func() {
		ui.Row(c).Children(func() {
			if backPill(c.Key("author-back"), "返回").Clicked() {
				st.author = nil
			}
		})
		a.authorBanner(c, st, ap)
		ui.Row(c).Gap(8).AlignItems(ui.Baseline).Children(func() {
			name := "作品"
			if st.p.ID() == "bilibili" {
				name = "投稿"
			}
			ui.Text(c, name).FontSize(16).FontWeight(700).SingleLine()
			if n := ap.profile.Videos; n > 0 {
				ui.Text(c, count(n)).FontSize(13).FontFeatures("tnum").TextColor(t.TextMuted).SingleLine()
			}
			ui.Spacer(c)
			sortSwitch(c, "author-sort", &ap.sort, "最新", "最热")
		})
	})
	a.videoGrid(c, st, l)
}

// authorShown is the list of ap's videos the page shows: newest first,
// or 最热 — the platform's own most played, else those read so far (up to
// likedPool, read on meanwhile) most liked first. Douyin's stand upright.
func (a *App) authorShown(st *vodState, ap *authorPage) *videoList {
	_, upright := st.p.(vod.Swiper)
	ap.videos.portrait = upright
	if ap.sort == 0 {
		return ap.videos
	}
	if hot := ap.hotList(st.p); hot != nil {
		hot.portrait = upright
		return hot
	}
	all := ap.videos
	if len(all.items) == 0 {
		return all // its first page loads, skeleton and all
	}
	if all.err == nil && all.more() && len(all.items) < likedPool {
		a.loadVideos(all)
	}
	items := ap.likedFirst()
	if ap.liked == nil || len(ap.liked.items) != len(items) {
		l := fixedList(items)
		l.portrait = upright
		if ap.liked != nil {
			l.grid = ap.liked.grid // stays where it was scrolled as more come
		}
		ap.liked = l
	}
	return ap.liked
}

// authorBanner is the head of an uploader's page, after their space on
// Bilibili: their top photo across (or their avatar blurred, when they
// have none), shaded at its foot under their avatar, name and level,
// what they are verified as and their note; at the right their counts and
// the follow button. Counts not read yet are grey bars.
func (a *App) authorBanner(c *ui.Context, st *vodState, ap *authorPage) {
	t := c.Theme()
	pr := ap.profile
	ui.Box(c).Height(208).Radius(14).Clip().Background(t.Surface).Children(func() {
		switch {
		case pr.Banner != "":
			netPic(c, pr.Banner, netimage.Options{MaxSide: 1600}).Fill().IgnoreInput(true)
		case pr.Avatar != "":
			netPic(c, pr.Avatar, netimage.Options{MaxSide: 192}).Absolute().Top(-100).Left(-100).Right(-100).Bottom(-100).
				Blur(64).Opacity(0.6).IgnoreInput(true)
		}
		ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).IgnoreInput(true).
			LinearGradient(ui.LinearGradient{From: ui.RGBA(0, 0, 0, 0), To: ui.RGBA(0, 0, 0, 0.78), Angle: 180, Start: 0.1, End: 1})
		ui.Row(c).Absolute().Left(24).Right(24).Bottom(22).Gap(18).AlignItems(ui.End).Children(func() {
			onAirAvatar(c, "author-on-air", a.onAirOpener(st.p.ID(), pr), 92, func() {
				ui.Box(c).Size(92, 92).Radius(46).Shrink(0).Clip().Background(t.SurfaceHover).Border(3, ui.RGBA(255, 255, 255, 0.9)).Children(func() {
					avatarImage(c, pr.Avatar, 92)
				})
			})
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(6).PaddingBottom(4).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, pr.Name).FontSize(24).FontWeight(700).TextColor(colOnMedia).Shrink(1).SingleLine().Ellipsis("…")
					if pr.Level > 0 {
						ui.Text(c, fmt.Sprintf("LV%d", pr.Level)).FontSize(10).FontWeight(700).FontFeatures("tnum").TextColor(colOnMedia).
							Padding(1, 5).Radius(4).Border(1, colOnMediaMuted).Shrink(0).SingleLine()
					}
				})
				if pr.Official != "" {
					ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, iconShield).Size(14, 14).TextColor(colOnMedia).Shrink(0)
						ui.Text(c, pr.Official).FontSize(13).TextColor(colOnMedia).Shrink(1).SingleLine().Ellipsis("…")
					})
				}
				note := pr.Sign
				if ap.err != nil {
					note = humanErr(ap.err)
				}
				if note != "" {
					ui.Text(c, note).FontSize(13).LineHeight(1.5).TextColor(colOnMediaMuted).MaxLines(2).Ellipsis("…").Selectable()
				}
			})
			ui.Row(c).Gap(28).Shrink(0).AlignItems(ui.Center).PaddingBottom(4).Children(func() {
				authorBannerCounts(c, ap)
				a.authorFollowPill(c, st, ap)
			})
		})
	})
}

// authorBannerCounts are the uploader's fans, follows and likes (their
// videos are counted over them),
// each count bold over its name; bars while not read, none on an error.
func authorBannerCounts(c *ui.Context, ap *authorPage) {
	if ap.err != nil {
		return
	}
	pr := ap.profile
	for i, s := range []stat{{"粉丝", pr.Fans}, {"关注", pr.Following}, {"获赞", pr.Likes}} {
		ui.Column(c.Key(fmt.Sprint("author-count-", i))).AlignItems(ui.Center).Gap(3).Children(func() {
			if !ap.read {
				ui.Box(c).Size(40, 18).Radius(4).Background(ui.RGBA(255, 255, 255, 0.14))
				ui.Box(c).Size(24, 11).Radius(4).Background(ui.RGBA(255, 255, 255, 0.1))
				return
			}
			ui.Text(c, count(s.n)).FontSize(18).FontWeight(700).FontFeatures("tnum").TextColor(colOnMedia).SingleLine()
			ui.Text(c, s.label).FontSize(12).TextColor(colOnMediaMuted).SingleLine()
		})
	}
}

// authorFollowPill follows the uploader or stops, as the 简介's follow
// button: near white + till followed, then a charcoal check. Signed out it
// opens the sign-in.
func (a *App) authorFollowPill(c *ui.Context, st *vodState, ap *authorPage) {
	in, ok := st.p.(vod.Follower)
	if !ok || ap.id == "" {
		return
	}
	signed := false
	if st.auth != nil {
		_, signed = st.auth.Account()
	}
	following := signed && ap.profile.Followed
	icon, label := iconFollow, "关注作者"
	if following {
		icon, label = iconFollowing, "已关注（点击取消）"
	}
	if !iconPill(c.Key("author-follow"), icon, label, !following).Clicked() {
		return
	}
	if !signed {
		if st.auth != nil {
			a.openLogin(st) // its sheet says what for
			return
		}
		a.toast("登录" + st.p.Name() + "后可以关注作者")
		return
	}
	if !ap.read || ap.following {
		return // not known yet whether they are followed, or on its way
	}
	want, id := !following, ap.id
	ap.following = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := in.Follow(ctx, id, want)
		a.update(func() {
			ap.following = false
			if err != nil {
				a.toast("关注失败：" + humanErr(err))
				return
			}
			if ap.profile.Followed != want {
				ap.profile.Followed = want
				if want {
					ap.profile.Fans++
				} else if ap.profile.Fans > 0 {
					ap.profile.Fans--
				}
			}
			if want {
				a.toast("已关注")
			} else {
				a.toast("已取消关注")
			}
		})
	}()
}
