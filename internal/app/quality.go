package app

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"myvideo/internal/site"
	"myvideo/internal/vod"
)

// defaultQualities are the choices of 设置 › 平台 › 视频 › 默认清晰度; the first is
// what a fresh install plays at. "智能" leaves it to the platform.
var defaultQualities = []string{"1080P", "最高", "720P", "智能"}

// qualityFor is 默认清晰度 of platform id. Unset, Douyin's is 智能, its
// own pick, as MyDouyin plays: its 1080P is twice the bytes and more, and
// a swiper buffered on it; other platforms' is the first of defaultQualities.
func (a *App) qualityFor(id string) string {
	for _, q := range defaultQualities {
		if q == a.quality[id] {
			return q
		}
	}
	if id == "douyin" {
		return "智能"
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

// liveQualities are the choices of 设置 › 平台 › 直播 › 默认清晰度: the
// platforms name a live stream's qualities their own way (蓝光10M, 原画,
// 超清…), so the choice is of a tier, the first the finest there is.
var liveQualities = []string{"最高", "蓝光", "超清", "流畅"}

// liveQualityFor is 直播默认清晰度 of platform id.
func (a *App) liveQualityFor(id string) string {
	for _, q := range liveQualities {
		if q == a.liveQuality[id] {
			return q
		}
	}
	return liveQualities[0]
}

// liveTier is how fine a live quality's name says it is, 5 for 原画 down
// to 1 for 流畅; 0 when it does not say.
func liveTier(name string) int {
	switch {
	case strings.Contains(name, "原画"):
		return 5
	case strings.Contains(name, "蓝光"):
		return 4
	case strings.Contains(name, "超清"):
		return 3
	case strings.Contains(name, "高清"):
		return 2
	case strings.Contains(name, "流畅"), strings.Contains(name, "标清"):
		return 1
	}
	switch h := qualityHeight(name); {
	case h >= 1080:
		return 4
	case h >= 720:
		return 3
	case h >= 480:
		return 2
	case h > 0:
		return 1
	}
	return 0
}

// pickLiveQuality is the name of the quality of qs, finest first, that pref
// asks for: 最高 the first, 流畅 the last, else the finest not above its
// tier (the least there is when all are finer).
func pickLiveQuality(qs []site.Quality, pref string) string {
	if len(qs) == 0 {
		return ""
	}
	switch pref {
	case "", "最高":
		return qs[0].Name
	case "流畅":
		return qs[len(qs)-1].Name
	}
	limit := liveTier(pref)
	for _, q := range qs {
		if t := liveTier(q.Name); t > 0 && t <= limit {
			return q.Name
		}
	}
	return qs[len(qs)-1].Name
}

// hasQuality reports whether qs has a quality named name.
func hasQuality(qs []site.Quality, name string) bool {
	for _, q := range qs {
		if q.Name == name {
			return true
		}
	}
	return false
}
