package app

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

// coverSide is the longest side, in pixels, a grid's cover is kept at: the
// cards show it and the grid's preloading downloads it.
const coverSide = 480

// sized is url as its CDN serves it scaled to fit within side×side pixels,
// where the CDN can. Bilibili's pictures, and Huya's room screenshots, come
// full size otherwise, up to 5712×4284, and netimage decodes each one
// whole, as RGBA, before it scales it down to side: six of those at once
// took the heap past 700 MB. Neither CDN crops or scales up, so what
// netimage keeps is the same. Douyin's are signed, and already small.
func sized(url string, side int) string {
	if side <= 0 || strings.ContainsAny(url, "?@") {
		return url
	}
	n := strconv.Itoa(side)
	switch {
	case strings.Contains(url, "hdslb.com/bfs/"):
		return url + "@" + n + "w_" + n + "h"
	case strings.Contains(url, ".msstatic.com/"):
		return url + "?x-oss-process=image/resize,m_lfit,w_" + n + ",h_" + n
	}
	return url
}

// netPic is netimage.Image of url as sized to o's MaxSide.
func netPic(c *ui.Context, url string, o netimage.Options) ui.Element {
	return netimage.Image(c, sized(url, o.MaxSide), o)
}

// netPicLoad is netimage.Load of url as sized to o's MaxSide.
func netPicLoad(c *ui.Context, url string, o netimage.Options) (ui.ImageSource, error) {
	return netimage.Load(c, sized(url, o.MaxSide), o)
}
