package bilivod

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"myvideo/internal/bili"
	"myvideo/internal/vod"
)

// IDs as the UI sees them:
//
//	BV1xx411c7mD   a video; its parts are cids, as "25954616"
//	ss12345        a season (番剧, 电影…); its parts are episodes, as "ep67890:25954616"
//
// Only this package reads them.

const (
	seasonPrefix  = "ss"
	episodePrefix = "ep"
)

func seasonVideoID(seasonID int64) string { return seasonPrefix + strconv.FormatInt(seasonID, 10) }

// seasonID is the season a video ID names, if it names one.
func seasonID(videoID string) (int64, bool) {
	if !strings.HasPrefix(videoID, seasonPrefix) {
		return 0, false
	}
	id, err := strconv.ParseInt(videoID[len(seasonPrefix):], 10, 64)
	return id, err == nil && id > 0
}

func episodePartID(ep bili.PGCEpisode) string {
	return fmt.Sprintf("%s%d:%d", episodePrefix, ep.EPID, ep.CID)
}

// part reads a part ID: a cid, or an episode and its cid.
func part(partID string) (epID, cid int64, err error) {
	s := partID
	if strings.HasPrefix(s, episodePrefix) {
		e, c, ok := strings.Cut(s[len(episodePrefix):], ":")
		if !ok {
			return 0, 0, fmt.Errorf("bilivod: bad episode %q", partID)
		}
		if epID, err = strconv.ParseInt(e, 10, 64); err != nil {
			return 0, 0, fmt.Errorf("bilivod: bad episode %q", partID)
		}
		s = c
	}
	cid, err = strconv.ParseInt(s, 10, 64)
	if err != nil || cid <= 0 {
		return 0, 0, fmt.Errorf("bilivod: bad part %q", partID)
	}
	return epID, cid, nil
}

// resolved is a Target as Bilibili's API names it: the archive (an
// episode's, for a season) and the part's cid.
type resolved struct {
	bvid string
	aid  int64
	cid  int64
	mid  int64 // the uploader, when known
}

// resolve finds what t names, reading the video or season the first time.
func (p *Provider) resolve(ctx context.Context, t vod.Target) (resolved, error) {
	var r resolved
	var epID int64
	if t.PartID != "" {
		var err error
		if epID, r.cid, err = part(t.PartID); err != nil {
			return r, err
		}
	}
	if _, ok := seasonID(t.VideoID); ok {
		ep, err := p.episode(ctx, t.VideoID, epID)
		if err != nil {
			return r, err
		}
		r.bvid, r.aid = ep.BVID, ep.AID
		if r.cid == 0 {
			r.cid = ep.CID
		}
		return r, nil
	}
	r.bvid = t.VideoID
	aid, err := p.aid(ctx, t.VideoID)
	r.aid = aid
	p.mu.Lock()
	r.mid = p.mids[t.VideoID]
	p.mu.Unlock()
	return r, err
}

// episode is an episode of a season (its first, for epID 0), read with the
// season the first time.
func (p *Provider) episode(ctx context.Context, videoID string, epID int64) (bili.PGCEpisode, error) {
	p.mu.Lock()
	eps := p.episodes[videoID]
	p.mu.Unlock()
	if eps == nil {
		if _, err := p.Detail(ctx, videoID); err != nil {
			return bili.PGCEpisode{}, err
		}
		p.mu.Lock()
		eps = p.episodes[videoID]
		p.mu.Unlock()
	}
	for _, ep := range eps {
		if epID == 0 || ep.EPID == epID {
			return ep, nil
		}
	}
	return bili.PGCEpisode{}, fmt.Errorf("bilivod: %s has no episode %d", videoID, epID)
}

var (
	_ vod.LinkResolver = (*Provider)(nil)

	bvRe     = regexp.MustCompile(`BV1[0-9A-Za-z]{9}`)
	seasonRe = regexp.MustCompile(`(?:^|bangumi/play/|/)ss([0-9]+)`)
)

// Resolve reads a BV id or a video link, or a season's ss id or link.
func (*Provider) Resolve(input string) (string, bool) {
	s := strings.TrimSpace(input)
	if id := bvRe.FindString(s); id != "" {
		return id, true
	}
	if m := seasonRe.FindStringSubmatch(s); m != nil {
		if id, err := strconv.ParseInt(m[1], 10, 64); err == nil && id > 0 {
			return seasonVideoID(id), true
		}
	}
	return "", false
}
