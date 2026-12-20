package dyvod

import (
	"context"
	"errors"
	"time"

	"myvideo/internal/dy"
	"myvideo/internal/vod"
)

// Douyin's actions on a video: like, 收藏 (one list, no folders to choose),
// follow, comments and danmaku. No coins.
var (
	_ vod.Relator       = (*Provider)(nil)
	_ vod.Liker         = (*Provider)(nil)
	_ vod.Saver         = (*Provider)(nil)
	_ vod.Follower      = (*Provider)(nil)
	_ vod.Commenter     = (*Provider)(nil)
	_ vod.DanmakuSender = (*Provider)(nil)
)

// Relation is what the list the video came in said: Douyin marks a
// signed-in account's likes, saves and follows in it.
func (p *Provider) Relation(ctx context.Context, t vod.Target) (vod.Relation, error) {
	if _, err := p.signedIn(); err != nil {
		return vod.Relation{}, err
	}
	v, err := p.get(t.VideoID)
	if err != nil {
		return vod.Relation{}, err
	}
	return vod.Relation{Liked: v.Liked, Favorited: v.Saved, Following: v.AuthorFollow != 0}, nil
}

// update changes the video kept, so that its Relation tells what was done.
func (p *Provider) update(id string, fn func(*dy.Video)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if v, ok := p.videos[id]; ok {
		fn(&v)
		p.videos[id] = v
	}
}

func (p *Provider) Like(ctx context.Context, t vod.Target, like bool) error {
	if _, err := p.signedIn(); err != nil {
		return err
	}
	if err := p.c.SetLiked(t.VideoID, like); err != nil {
		return p.wrap(err)
	}
	p.update(t.VideoID, func(v *dy.Video) { v.Liked = like })
	return nil
}

var _ vod.CommentLiker = (*Provider)(nil)

// LikeComment likes a comment of the video, or a reply (Douyin's level 3).
func (p *Provider) LikeComment(ctx context.Context, t vod.Target, id string, reply, like bool) error {
	if _, err := p.signedIn(); err != nil {
		return err
	}
	return p.wrap(p.c.SetCommentLiked(t.VideoID, id, reply, like))
}

func (p *Provider) Save(ctx context.Context, t vod.Target, save bool) error {
	if _, err := p.signedIn(); err != nil {
		return err
	}
	v, err := p.get(t.VideoID)
	if err != nil {
		return err
	}
	if err := p.c.SetSaved(v.ID, v.AwemeType, save); err != nil {
		return p.wrap(err)
	}
	p.update(t.VideoID, func(v *dy.Video) { v.Saved = save })
	return nil
}

// Follow follows the author with the sec_uid authorID; Douyin wants their
// numeric ID, which a video of theirs or their profile gives.
func (p *Provider) Follow(ctx context.Context, authorID string, follow bool) error {
	if _, err := p.signedIn(); err != nil {
		return err
	}
	uid := ""
	p.mu.Lock()
	for _, v := range p.videos {
		if v.AuthorID == authorID && v.AuthorUID != "" {
			uid = v.AuthorUID
			break
		}
	}
	p.mu.Unlock()
	if uid == "" {
		u, err := p.c.Profile(authorID)
		if err != nil {
			return p.wrap(err)
		}
		uid = u.UID
	}
	status, err := p.c.SetFollowed(uid, authorID, follow)
	if err != nil {
		return p.wrap(err)
	}
	p.mu.Lock()
	for id, v := range p.videos {
		if v.AuthorID == authorID {
			v.AuthorFollow = status
			p.videos[id] = v
		}
	}
	p.mu.Unlock()
	return nil
}

func (p *Provider) PostComment(ctx context.Context, t vod.Target, rootID, parentID, text string) (vod.Comment, error) {
	if _, err := p.signedIn(); err != nil {
		return vod.Comment{}, err
	}
	req := dy.PublishCommentReq{VideoID: t.VideoID, Text: text, ReplyID: rootID}
	if parentID != "" && parentID != rootID {
		req.ReplyToReplyID = parentID
	}
	c, err := p.c.PublishComment(req)
	if err != nil {
		return vod.Comment{}, p.wrap(err)
	}
	return p.comments([]dy.Comment{c})[0], nil
}

func (p *Provider) SendDanmaku(ctx context.Context, t vod.Target, at time.Duration, text string) (vod.Danmaku, error) {
	u, err := p.signedIn()
	if err != nil {
		return vod.Danmaku{}, err
	}
	if u.UID == "" && p.loadSelf() { // the login went on without the profile: read it now
		u, _ = p.signedIn()
	}
	if u.UID == "" {
		return vod.Danmaku{}, errors.New("没读到自己的抖音 UID，稍后再试")
	}
	if err := p.c.SendDanmaku(t.VideoID, u.UID, at, text); err != nil {
		return vod.Danmaku{}, p.wrap(err)
	}
	return vod.Danmaku{At: at, Text: text, Color: 0xFFFFFF, Mode: 1}, nil
}
