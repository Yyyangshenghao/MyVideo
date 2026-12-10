package app

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"myvideo/internal/vod"
)

// defaultQualities are the choices of 设置 › 播放 › 默认清晰度; the first is
// what a fresh install plays at. "智能" leaves it to the platform.
var defaultQualities = []string{"1080P", "最高", "720P", "智能"}

// qualityFor is 默认清晰度 of platform id.
func (a *App) qualityFor(id string) string {
	for _, q := range defaultQualities {
		if q == a.quality[id] {
			return q
		}
	}
	return defaultQualities[0]
}

var qualityP = regexp.MustCompile(`(\d{3,4})[Pp]`)

// qualityHeight is the lines of picture a quality's name says, or 0 when
// it does not say (智能, HDR, 杜比视界).
func qualityHeight(name string) int {
	n := strings.ToUpper(name)
	switch {
	case strings.Contains(n, "8K"):
		return 4320
	case strings.Contains(n, "4K"):
		return 2160
	case strings.Contains(n, "2K"):
		return 1440
	}
	if m := qualityP.FindStringSubmatch(n); m != nil {
		h, _ := strconv.Atoi(m[1])
		return h
	}
	return 0
}

// preferredQuality is the ID of s's quality that pref asks for: the finest
// not above pref (最高: the finest of all) nor above what s plays at when
// that is a definition, the platform's pick being what the account may
// watch. ok is false when s already plays at it or pref is 智能.
func preferredQuality(s vod.Stream, pref string) (id int, ok bool) {
	limit := qualityHeight(pref)
	switch pref {
	case "", "智能":
		return 0, false
	case "最高":
		limit = 1 << 30
	}
	cur := qualityHeight(s.Quality.Name)
	if cur > 0 {
		limit = min(limit, cur)
	}
	best, bestH, low, lowH := vod.Quality{}, 0, vod.Quality{}, 0
	for _, q := range s.Qualities {
		h := qualityHeight(q.Name)
		if h == 0 {
			continue
		}
		if h <= limit && h > bestH {
			best, bestH = q, h
		}
		if lowH == 0 || h < lowH {
			low, lowH = q, h
		}
	}
	if bestH == 0 {
		best, bestH = low, lowH // all finer than asked: the least of them
	}
	if bestH == 0 || bestH == cur { // as fine as it plays: it stays (1080P 高码率 may need 大会员)
		return 0, false
	}
	return best.ID, true
}

// pinnedAuto asks load for the platform's own pick (quality 0) even with a
// 默认清晰度 set: 智能 chosen in the bar.
const pinnedAuto = -1

// openStreamAt is p's stream of the part at quality; at quality 0 it moves
// on to what pref (默认清晰度) asks for, keeping the first if that fails.
func openStreamAt(ctx context.Context, p vod.Provider, videoID, partID string, quality int, pref string) (vod.Stream, error) {
	s, err := p.Stream(ctx, videoID, partID, quality)
	if err != nil || quality != 0 {
		return s, err
	}
	if id, ok := preferredQuality(s, pref); ok {
		if ps, err := p.Stream(ctx, videoID, partID, id); err == nil && len(ps.Candidates) > 0 {
			return ps, nil
		}
	}
	return s, nil
}
