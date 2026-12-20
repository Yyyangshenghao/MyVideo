package bilivod

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"myvideo/internal/vod"
)

var (
	_ vod.Relator       = (*Provider)(nil)
	_ vod.Liker         = (*Provider)(nil)
	_ vod.Coiner        = (*Provider)(nil)
	_ vod.Folderer      = (*Provider)(nil)
	_ vod.Follower      = (*Provider)(nil)
	_ vod.Commenter     = (*Provider)(nil)
	_ vod.CommentLiker  = (*Provider)(nil)
	_ vod.DanmakuSender = (*Provider)(nil)
)

func (p *Provider) loggedIn() error {
	if !p.c.LoggedIn() {
		return vod.ErrLoginRequired
	}
	return nil
}

func (p *Provider) Relation(ctx context.Context, t vod.Target) (vod.Relation, error) {
	if err := p.loggedIn(); err != nil {
		return vod.Relation{}, err
	}
	r, err := p.resolve(ctx, t)
	if err != nil {
		return vod.Relation{}, err
	}
	rel, err := p.c.VideoRelation(ctx, r.bvid)
	if err != nil {
		return vod.Relation{}, err
	}
	out := vod.Relation{Liked: rel.Liked, Coins: rel.Coins, Favorited: rel.Favorited}
	if r.mid > 0 {
		out.Following, _ = p.c.AuthorRelation(ctx, r.mid) // a failure only leaves 关注 unknown
	}
	return out, nil
}

func (p *Provider) Like(ctx context.Context, t vod.Target, like bool) error {
	if err := p.loggedIn(); err != nil {
		return err
	}
	r, err := p.resolve(ctx, t)
	if err != nil {
		return err
	}
	return p.c.LikeVideo(ctx, r.bvid, like)
}

func (p *Provider) Coin(ctx context.Context, t vod.Target, n int, alsoLike bool) error {
	if err := p.loggedIn(); err != nil {
		return err
	}
	if n < 1 || n > 2 {
		return fmt.Errorf("bilivod: %d coins; Bilibili takes 1 or 2", n)
	}
	r, err := p.resolve(ctx, t)
	if err != nil {
		return err
	}
	return p.c.CoinVideo(ctx, r.bvid, n, alsoLike)
}

func (p *Provider) Triple(ctx context.Context, t vod.Target) (vod.Relation, error) {
	if err := p.loggedIn(); err != nil {
		return vod.Relation{}, err
	}
	r, err := p.resolve(ctx, t)
	if err != nil {
		return vod.Relation{}, err
	}
	rel, err := p.c.TripleVideo(ctx, r.bvid)
	return vod.Relation{Liked: rel.Liked, Coins: rel.Coins, Favorited: rel.Favorited}, err
}

func (p *Provider) Folders(ctx context.Context, t vod.Target) ([]vod.Folder, error) {
	if err := p.loggedIn(); err != nil {
		return nil, err
	}
	r, err := p.resolve(ctx, t)
	if err != nil {
		return nil, err
	}
	fs, err := p.c.FavFolders(ctx, r.aid)
	out := make([]vod.Folder, 0, len(fs))
	for _, f := range fs {
		out = append(out, vod.Folder{ID: strconv.FormatInt(f.ID, 10), Title: f.Title, Count: f.Count, Contains: f.Contains})
	}
	return out, err
}

func (p *Provider) SetFolders(ctx context.Context, t vod.Target, add, remove []string) error {
	if err := p.loggedIn(); err != nil {
		return err
	}
	r, err := p.resolve(ctx, t)
	if err != nil {
		return err
	}
	ids := func(ss []string) ([]int64, error) {
		out := make([]int64, 0, len(ss))
		for _, s := range ss {
			id, err := strconv.ParseInt(s, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("bilivod: bad folder %q", s)
			}
			out = append(out, id)
		}
		return out, nil
	}
	a, err := ids(add)
	if err != nil {
		return err
	}
	d, err := ids(remove)
	if err != nil {
		return err
	}
	return p.c.FavoriteVideo(ctx, r.aid, a, d)
}

func (p *Provider) Follow(ctx context.Context, authorID string, follow bool) error {
	if err := p.loggedIn(); err != nil {
		return err
	}
	mid, err := strconv.ParseInt(authorID, 10, 64)
	if err != nil {
		return fmt.Errorf("bilivod: bad uploader %q", authorID)
	}
	return p.c.FollowAuthor(ctx, mid, follow)
}

func (p *Provider) PostComment(ctx context.Context, t vod.Target, rootID, parentID, text string) (vod.Comment, error) {
	if err := p.loggedIn(); err != nil {
		return vod.Comment{}, err
	}
	r, err := p.resolve(ctx, t)
	if err != nil {
		return vod.Comment{}, err
	}
	root, _ := strconv.ParseInt(rootID, 10, 64)
	parent, _ := strconv.ParseInt(parentID, 10, 64)
	if parent == 0 {
		parent = root
	}
	c, err := p.c.PostComment(ctx, r.aid, root, parent, text)
	return comment(c), err
}

// LikeComment likes a comment or a reply: Bilibili tells them by rpid alone.
func (p *Provider) LikeComment(ctx context.Context, t vod.Target, id string, _, like bool) error {
	if err := p.loggedIn(); err != nil {
		return err
	}
	rpid, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return fmt.Errorf("bilivod: bad comment %q", id)
	}
	r, err := p.resolve(ctx, t)
	if err != nil {
		return err
	}
	return p.c.LikeComment(ctx, r.aid, rpid, like)
}

// danmakuWhite is the color and mode of a plain scrolling danmaku.
const (
	danmakuWhite  = 0xFFFFFF
	danmakuScroll = 1
)

func (p *Provider) SendDanmaku(ctx context.Context, t vod.Target, at time.Duration, text string) (vod.Danmaku, error) {
	if err := p.loggedIn(); err != nil {
		return vod.Danmaku{}, err
	}
	r, err := p.resolve(ctx, t)
	if err != nil {
		return vod.Danmaku{}, err
	}
	if _, err := p.c.SendDanmaku(ctx, r.aid, r.cid, at, text, danmakuWhite, danmakuScroll); err != nil {
		return vod.Danmaku{}, err
	}
	return vod.Danmaku{At: at, Text: text, Color: danmakuWhite, Mode: danmakuScroll}, nil
}
