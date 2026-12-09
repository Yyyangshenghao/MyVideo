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
