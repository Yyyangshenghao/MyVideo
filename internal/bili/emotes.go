package bili

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
)

// Emote is one emoji the account may write: its text, as [doge], which
// Bilibili draws as its picture.
type Emote struct {
	Text, URL string
}

// ReplyEmotes are the emoji the signed-in account may write in comments,
// as the comment box's panel lists them, package by package; those that
// are not pictures (颜文字) are left out.
func (c *Client) ReplyEmotes(ctx context.Context) ([]Emote, error) {
	if err := c.requireLogin(); err != nil {
		return nil, err
	}
	data, _, err := c.getAPI(ctx, "/x/emote/user/panel/web", map[string]string{"business": "reply"}, false, "")
	if err != nil {
		return nil, err
	}
	var payload struct {
		Packages []struct {
			Emote []struct {
				Text string `json:"text"`
				URL  string `json:"url"`
			} `json:"emote"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, err
	}
	var out []Emote
	seen := map[string]bool{}
	for _, p := range payload.Packages {
		for _, e := range p.Emote {
			if isBracketed(e.Text) && e.URL != "" && !seen[e.Text] {
				seen[e.Text] = true
				out = append(out, Emote{Text: e.Text, URL: NormalizeImageURL(e.URL)})
			}
		}
	}
	return out, nil
}

// LiveEmotes are the emoji the signed-in account may write in room's
// danmaku: those of its panel written inline, as [dog] (their
// emoticon_unique emoji_…), that it may use (perm 1). The big ones, sent
// on their own, are left out.
func (c *Client) LiveEmotes(ctx context.Context, room int64) ([]Emote, error) {
	if err := c.requireLogin(); err != nil {
		return nil, err
	}
	data, _, err := c.getAPIAt(ctx, c.liveBaseURL, "/xlive/web-ucenter/v2/emoticon/GetEmoticons", map[string]string{
		"platform": "pc", "room_id": strconv.FormatInt(room, 10),
	}, false, liveReferer)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Data []struct {
			Emoticons []struct {
				Emoji  string `json:"emoji"`
				URL    string `json:"url"`
				Unique string `json:"emoticon_unique"`
				Perm   int    `json:"perm"`
			} `json:"emoticons"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, err
	}
	var out []Emote
	seen := map[string]bool{}
	for _, p := range payload.Data {
		for _, e := range p.Emoticons {
			if strings.HasPrefix(e.Unique, "emoji_") && e.Perm == 1 && isBracketed(e.Emoji) && e.URL != "" && !seen[e.Emoji] {
				seen[e.Emoji] = true
				out = append(out, Emote{Text: e.Emoji, URL: NormalizeImageURL(e.URL)})
			}
		}
	}
	return out, nil
}

// isBracketed reports whether s is a name in brackets, as [doge].
func isBracketed(s string) bool {
	return len(s) > 2 && strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]")
}
