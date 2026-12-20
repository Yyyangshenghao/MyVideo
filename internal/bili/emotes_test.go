package bili

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

// The emoji panels list what may be written inline, as [doge]: 颜文字
// (no picture), big live emoji (not emoji_…) and those not unlocked
// (perm 0) are left out; signed out, they are not asked for.
func TestEmotePanels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/x/emote/user/panel/web":
			_, _ = w.Write([]byte(`{"code":0,"data":{"packages":[
				{"emote":[{"text":"[doge]","url":"http://i0.hdslb.com/doge.png"},{"text":"(⌒▽⌒)","url":""}]},
				{"emote":[{"text":"[doge]","url":"http://i0.hdslb.com/doge2.png"},{"text":"[笑哭]","url":"https://i0.hdslb.com/xk.png"}]}]}}`))
		case "/xlive/web-ucenter/v2/emoticon/GetEmoticons":
			if r.URL.Query().Get("room_id") != "7" {
				t.Errorf("room_id %q", r.URL.Query().Get("room_id"))
			}
			_, _ = w.Write([]byte(`{"code":0,"data":{"data":[{"pkg_type":1,"emoticons":[
				{"emoji":"[dog]","url":"http://i0.hdslb.com/dog.png","emoticon_unique":"emoji_208","perm":1},
				{"emoji":"[锁]","url":"http://i0.hdslb.com/lock.png","emoticon_unique":"emoji_9","perm":0}]},
				{"pkg_type":2,"emoticons":[{"emoji":"赞","url":"http://i0.hdslb.com/big.png","emoticon_unique":"official_1","perm":1}]}]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := New(Config{ProfileDir: t.TempDir(), HTTPClient: srv.Client(), BaseURL: srv.URL, LiveBaseURL: srv.URL})
	ctx := context.Background()
	if _, err := c.ReplyEmotes(ctx); err == nil {
		t.Fatal("signed out, the panel was read")
	}
	c.SetSession(Session{SESSDATA: "s", BiliJCT: "j", DedeUserID: "1"})
	got, err := c.ReplyEmotes(ctx)
	want := []Emote{{"[doge]", "https://i0.hdslb.com/doge.png"}, {"[笑哭]", "https://i0.hdslb.com/xk.png"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("reply: %v %v", got, err)
	}
	got, err = c.LiveEmotes(ctx, 7)
	if want := []Emote{{"[dog]", "https://i0.hdslb.com/dog.png"}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("live: %v %v", got, err)
	}
}
