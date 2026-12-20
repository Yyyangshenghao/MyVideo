package huya

import (
	"context"
	"regexp"
	"strings"

	"myvideo/internal/site"
)

// Emote is one of Huya's default emoji: what a danmaku writes it as
// (Escape, as /{dx; Name, as [大笑], works too) and its picture.
type Emote struct {
	Escape, Name, URL string
}

// emoteCodes are the emoji Huya's room page has of its own (its
// roomEmoticon module's 本地默认表情), by code and name; each is drawn
// from emot_png/<code>.png.
var emoteCodes = [][2]string{
	{"dx", "大笑"}, {"sh", "送花"}, {"tx", "偷笑"}, {"dk", "大哭"}, {"hh", "嘿哈"},
	{"66", "666"}, {"gd", "感动"}, {"yw", "疑问"}, {"xh", "喜欢"}, {"jx", "奸笑"},
	{"zan", "赞"}, {"ka", "可爱"}, {"am", "傲慢"}, {"kx", "开心"}, {"88", "拜拜"},
	{"hx", "害羞"}, {"zs", "衰"}, {"pu", "吐血"}, {"zc", "嘴馋"}, {"sq", "生气"},
	{"fe", "扶额"}, {"bz", "闭嘴"}, {"kw", "枯萎"}, {"xu", "嘘"}, {"xk", "笑哭"},
	{"lh", "流汗"}, {"bk", "不看"}, {"hq", "哈欠"}, {"tp", "调皮"}, {"gl", "鬼脸"},
	{"cl", "戳脸"}, {"dg", "大哥"}, {"kun", "困"}, {"yb", "拥抱"}, {"zt", "猪头"},
	{"kl", "骷髅"}, {"cc", "臭臭"}, {"xd", "心动"}, {"dao", "刀"},
}

const emoteBase = "https://a.msstatic.com/huya/main/emot_png/"

// Emotes are Huya's default emoji, in the order its panel shows them.
func Emotes() []Emote {
	out := make([]Emote, len(emoteCodes))
	for i, e := range emoteCodes {
		out[i] = Emote{Escape: "/{" + e[0], Name: "[" + e[1] + "]", URL: emoteBase + e[0] + ".png"}
	}
	return out
}

// emoteByCode is each emoji's picture, by its escape and by its name.
var emoteByCode = func() map[string]string {
	m := map[string]string{}
	for _, e := range Emotes() {
		m[e.Escape], m[e.Name] = e.URL, e.URL
	}
	return m
}()

// emoteRef finds what may be an emoji in a danmaku: an escape, /{ and a
// code, or a name in brackets. The three-letter codes come first, the
// regexp taking the first alternative that matches.
var emoteRef = regexp.MustCompile(`/\{(?:kun|dao|zan|[0-9a-z]{2})|\[[^\[\]]{1,6}\]`)

// emotes are the pictures of the emoji text names; nil for none.
func emotes(text string) map[string]string {
	if !strings.Contains(text, "/{") && !strings.Contains(text, "[") {
		return nil
	}
	var m map[string]string
	for _, ref := range emoteRef.FindAllString(text, -1) {
		if u := emoteByCode[ref]; u != "" {
			if m == nil {
				m = map[string]string{}
			}
			m[ref] = u
		}
	}
	return m
}

var _ site.EmoteLister = (*Site)(nil)

// LiveEmotes are Huya's default emoji, written as their escapes, as its
// room page's panel writes them.
func (s *Site) LiveEmotes(context.Context, *site.Detail) ([]site.Emote, error) {
	es := Emotes()
	out := make([]site.Emote, len(es))
	for i, e := range es {
		out[i] = site.Emote{Code: e.Escape, URL: e.URL}
	}
	return out, nil
}
