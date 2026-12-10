package dyvod

import (
	"regexp"
	"strings"

	"myvideo/internal/vod"
)

var _ vod.LinkResolver = (*Provider)(nil)

var (
	// videoLink is a video's page or share page, or a page with the video
	// open over it (modal_id).
	videoLink = regexp.MustCompile(`(?:douyin\.com/video/|iesdouyin\.com/share/video/|[?&]modal_id=|[?&]vid=)(\d{15,20})`)
	// videoID is a video's own id, as its links end with.
	videoID = regexp.MustCompile(`^\d{17,20}$`)
)

// Resolve reads a video's link or id. A share short link (v.douyin.com)
// is the app's to follow first.
func (*Provider) Resolve(input string) (string, bool) {
	s := strings.TrimSpace(input)
	if m := videoLink.FindStringSubmatch(s); m != nil {
		return m[1], true
	}
	if videoID.MatchString(s) {
		return s, true
	}
	return "", false
}
