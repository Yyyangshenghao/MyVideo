package bilivod

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"myvideo/internal/bili"
	"myvideo/internal/vod"
)

// The account's own lists: what it watched, saved and liked.

// history reads a page of 历史记录. Its cursor is Bilibili's, as
// max.view_at.business.
func (p *Provider) history(ctx context.Context, cursor string) (vod.Page, error) {
	hp, err := p.c.History(ctx, historyCursor(cursor))
	if err != nil {
		return vod.Page{}, err
	}
	out := make([]vod.Video, 0, len(hp.Items))
	for _, it := range hp.Items {
		var v vod.Video
		if it.SeasonID > 0 {
			v = vod.Video{ID: seasonVideoID(it.SeasonID), Title: it.Video.Title, Cover: it.Video.Cover, Duration: it.Video.Duration,
				Author: vod.Author{Name: it.Video.Owner.Name}}
		} else {
			p.remember(it.Video)
			v = p.video(it.Video)
		}
		v.Reason = watchedText(it.Progress, it.Video.Duration)
		v.Watched, v.Progress = it.ViewAt, it.Progress
		if !it.ViewAt.IsZero() {
			v.Published, v.PubText = time.Time{}, viewedText(it.ViewAt)
		}
		out = append(out, v)
	}
	pg := vod.Page{Videos: out}
	if hp.HasMore {
		pg.Next = fmt.Sprintf("%d.%d.%s", hp.Next.Max, hp.Next.ViewAt, hp.Next.Business)
	}
	return pg, nil
}

func historyCursor(s string) bili.HistoryCursor {
	parts := strings.SplitN(s, ".", 3)
	if len(parts) != 3 {
		return bili.HistoryCursor{}
	}
	max, _ := strconv.ParseInt(parts[0], 10, 64)
	at, _ := strconv.ParseInt(parts[1], 10, 64)
	return bili.HistoryCursor{Max: max, ViewAt: at, Business: parts[2]}
}

// watchedText says how far the account watched, as 看到 3:21 or 已看完.
func watchedText(progress, total time.Duration) string {
	switch {
	case progress < 0 || (total > 0 && progress >= total-time.Second):
		return "已看完"
	case progress <= 0:
		return ""
	}
	s := int(progress / time.Second)
	if s >= 3600 {
		return fmt.Sprintf("看到 %d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("看到 %d:%02d", s/60, s%60)
}

// viewedText is when the account watched, as the web's history says it.
func viewedText(at time.Time) string {
	now := time.Now()
	day := func(t time.Time) string { return t.Format("2006-01-02") }
	switch {
	case day(at) == day(now):
		return "今天 " + at.Format("15:04")
	case day(at) == day(now.AddDate(0, 0, -1)):
		return "昨天 " + at.Format("15:04")
	case at.Year() == now.Year():
		return at.Format("01-02 15:04")
	}
	return at.Format("2006-01-02")
}

// favorites reads a page of the account's favorite folders, one folder
// after another. Its cursor is the folder's place and the page in it, as
// 0.1.
func (p *Provider) favorites(ctx context.Context, cursor string) (vod.Page, error) {
	fs, err := p.c.FavFolders(ctx, 0)
	if err != nil {
		return vod.Page{}, err
	}
	i, n := 0, 1
	if a, b, ok := strings.Cut(cursor, "."); ok {
		i, _ = strconv.Atoi(a)
		n = page(b)
	}
	// A folder whose videos all went away gives an empty page: read on to
	// the next, so that the list does not end there.
	for ; i < len(fs); i, n = i+1, 1 {
		if fs[i].Count == 0 {
			continue
		}
		vs, more, err := p.c.FavResources(ctx, fs[i].ID, n)
		if err != nil {
			return vod.Page{}, err
		}
		pg := vod.Page{Videos: p.videos(vs)}
		if len(fs) > 1 {
			for j := range pg.Videos {
				pg.Videos[j].Reason = fs[i].Title
			}
		}
		switch {
		case more:
			pg.Next = strconv.Itoa(i) + "." + strconv.Itoa(n+1)
		case i+1 < len(fs):
			pg.Next = strconv.Itoa(i+1) + ".1"
		}
		if len(pg.Videos) > 0 || more || pg.Next == "" {
			return pg, nil
		}
	}
	return vod.Page{}, nil
}

// liked reads the videos the account liked lately, which Bilibili gives
// in one page.
func (p *Provider) liked(ctx context.Context) (vod.Page, error) {
	vs, err := p.c.LikedVideos(ctx)
	return vod.Page{Videos: p.videos(vs)}, err
}

var (
	_ vod.FolderBrowser = (*Provider)(nil)
	_ vod.Remover       = (*Provider)(nil)
)

// FeedFolders lists the account's favorite folders, for 收藏's shelf.
func (p *Provider) FeedFolders(ctx context.Context, feedID string) ([]vod.Folder, error) {
	if feedID != feedFavorites {
		return nil, fmt.Errorf("bilivod: no folders in %q", feedID)
	}
	if !p.c.LoggedIn() {
		return nil, vod.ErrLoginRequired
	}
	fs, err := p.c.FavShelf(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]vod.Folder, 0, len(fs))
	for _, f := range fs {
		out = append(out, vod.Folder{ID: strconv.FormatInt(f.ID, 10), Title: f.Title, Count: f.Count, Cover: f.Cover, Private: f.Private})
	}
	return out, nil
}

// FolderVideos reads a page of the favorite folder folderID; its cursor
// counts pages from 1.
func (p *Provider) FolderVideos(ctx context.Context, feedID, folderID, cursor string) (vod.Page, error) {
	if feedID != feedFavorites {
		return vod.Page{}, fmt.Errorf("bilivod: no folders in %q", feedID)
	}
	id, err := strconv.ParseInt(folderID, 10, 64)
	if err != nil {
		return vod.Page{}, fmt.Errorf("bilivod: bad folder %q", folderID)
	}
	n := page(cursor)
	vs, more, err := p.c.FavResources(ctx, id, n)
	return vod.Page{Videos: p.videos(vs), Next: next(n, more)}, err
}

// Remove takes a video off 稍后再看.
func (p *Provider) Remove(ctx context.Context, feedID, videoID string) error {
	if feedID != feedWatchLater {
		return fmt.Errorf("bilivod: cannot remove from %q", feedID)
	}
	aid, err := p.aid(ctx, videoID)
	if err != nil {
		return err
	}
	return p.c.RemoveWatchLater(ctx, aid)
}
