package app

import (
	"context"
	"fmt"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// iconHeartFilled is iconHeart filled in, a comment the account liked.
var iconHeartFilled = filledIcon(`<path d="M12 19.5l-1.2-1.1C6.4 14.4 3.5 11.8 3.5 8.6 3.5 6 5.5 4 8 4c1.5 0 2.9.7 4 1.8C13.1 4.7 14.5 4 16 4c2.5 0 4.5 2 4.5 4.6 0 3.2-2.9 5.8-7.3 9.8z"/>`)

// commentLike is a comment's like as the account changed it here.
type commentLike struct {
	liked bool
	likes int64
}

// commentLiked is whether cm is liked and its likes, as changed here if
// they were, else as read.
func (vw *videoWindow) commentLiked(cm vod.Comment) (bool, int64) {
	if l, ok := vw.comments.likes[cm.ID]; ok {
		return l.liked, l.likes
	}
	return cm.Liked, cm.Likes
}

// likeInk is the heart of a liked comment, as the platform colors its own:
// Douyin's red, Bilibili's pink; the ink elsewhere.
func (vw *videoWindow) likeInk(c *ui.Context) ui.Color {
	switch vw.st.p.ID() {
	case "douyin":
		return colDYRed
	case "bilibili":
		return colBiliPink
	}
	return c.Theme().Text
}

// commentLikeButton is cm's heart and its likes: a press likes it, or
// takes the like back, where the platform lets the account (reply: cm is
// a reply in a thread); elsewhere it only counts.
func (vw *videoWindow) commentLikeButton(c *ui.Context, cm vod.Comment, reply bool) {
	liked, likes := vw.commentLiked(cm)
	n := ""
	if likes > 0 {
		n = count(likes)
	}
	in, can := capability[vod.CommentLiker](vw)
	if !can {
		commentAction(c, "likes", iconHeart, n, fmt.Sprintf("%d 个赞", likes)).IgnoreInput(true)
		return
	}
	icon, label := iconHeart, "点赞"
	if liked {
		icon, label = iconHeartFilled, "取消点赞"
	}
	var ink *ui.Color
	if liked {
		col := vw.likeInk(c)
		ink = &col
	}
	if !commentActionInk(c, "likes", icon, n, label, ink).Clicked() {
		return
	}
	if !vw.signedIn() {
		vw.say("登录" + vw.st.p.Name() + "后可以给评论点赞")
		return
	}
	vw.toggleCommentLike(in, cm, reply)
}

// toggleCommentLike likes cm, or takes the like back: at once, as the
// platforms' own hearts do, and back if the platform refuses.
func (vw *videoWindow) toggleCommentLike(in vod.CommentLiker, cm vod.Comment, reply bool) {
	cl := &vw.comments
	was, n := vw.commentLiked(cm)
	want, next := !was, n+1
	if !want {
		next = max(n-1, 0)
	}
	if cl.likes == nil {
		cl.likes = map[string]commentLike{}
	}
	cl.likes[cm.ID] = commentLike{want, next}
	gen, target := cl.gen, cl.target
	vw.act(func(ctx context.Context) error {
		return in.LikeComment(ctx, target, cm.ID, reply, want)
	}, func(err error) {
		if err == nil || gen != cl.gen {
			return
		}
		if l := cl.likes[cm.ID]; l.liked == want { // not pressed again since
			cl.likes[cm.ID] = commentLike{was, n}
		}
		vw.sayErr("点赞", err)
	})
}
