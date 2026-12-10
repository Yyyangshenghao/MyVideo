package bilivod

import (
	"context"
	"strconv"
	"strings"

	"myvideo/internal/bili"
	"myvideo/internal/vod"
)

// Seasons (番剧, 国创, 电影…) are videos whose parts are episodes: see ids.go.

// pgcFeeds are the season indexes the browser lists, by Bilibili's
// season_type.
var pgcFeeds = []struct {
	typ  int
	name string
}{
	{1, "番剧"},
	{4, "国创"},
	{2, "电影"},
	{5, "电视剧"},
	{3, "纪录片"},
}

const pgcFeedPrefix = "pgc:"

func (p *Provider) pgcFeed(ctx context.Context, feedID, cursor string) (vod.Page, error) {
	typ, err := strconv.Atoi(strings.TrimPrefix(feedID, pgcFeedPrefix))
	if err != nil {
		return vod.Page{}, err
	}
	n := page(cursor)
	ss, more, err := p.c.PGCIndex(ctx, typ, n)
	return vod.Page{Videos: seasons(ss), Next: next(n, more)}, err
}

func seasons(ss []bili.PGCSeason) []vod.Video {
	out := make([]vod.Video, 0, len(ss))
	for _, s := range ss {
		if s.SeasonID <= 0 {
			continue
		}
		out = append(out, vod.Video{ID: seasonVideoID(s.SeasonID), Title: s.Title, Cover: s.Cover, Reason: s.IndexShow, Score: s.Score, PubText: s.Badge})
	}
	return out
}

func (p *Provider) seasonDetail(ctx context.Context, videoID string, id int64) (*vod.Detail, error) {
	s, err := p.c.PGCSeasonDetail(ctx, id, 0)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	if len(p.episodes) >= keepSeasons {
		clear(p.episodes) // a miss reads the season again (episode)
	}
	p.episodes[videoID] = s.Episodes
	p.mu.Unlock()
	d := &vod.Detail{
		Video: vod.Video{ID: videoID, Title: s.Title, Cover: s.Cover, PubText: s.Badge},
		Desc:  s.Evaluate,
	}
	if s.Areas != "" || s.Score != "" {
		d.Tags = nonEmpty(s.SeasonType, s.Areas, scoreTag(s.Score))
	}
	for _, ep := range s.Episodes {
		title := strings.TrimSpace(ep.Title + " " + ep.LongTitle)
		if _, err := strconv.Atoi(ep.Title); err == nil && ep.LongTitle != "" {
			title = ep.LongTitle // the list numbers parts itself
		}
		if ep.Badge != "" {
			title += "（" + ep.Badge + "）"
		}
		d.Parts = append(d.Parts, vod.Part{ID: episodePartID(ep), Title: title, Duration: ep.Duration})
	}
	return d, nil
}

func scoreTag(s string) string {
	if s == "" {
		return ""
	}
	return s + "分"
}

func nonEmpty(vals ...string) []string {
	var out []string
	for _, v := range vals {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}
