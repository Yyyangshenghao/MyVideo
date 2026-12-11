package bilibili

import (
	"encoding/json"
	"net/url"
	"testing"
	"time"
)

// TestWbiSign checks the signature against the public example in
// bilibili-API-collect (img_key 7cd0…, sub_key 4932…), and a second one
// worked out apart from this code.
func TestWbiSign(t *testing.T) {
	keys := "7cd084941338484aae1ad9425b84077c" + "4932caff0ff746eab6f01bf08b70ac45"
	now := time.Unix(1702204169, 0)
	for _, c := range []struct {
		q    url.Values
		want string
	}{
		{url.Values{"foo": {"114"}, "bar": {"514"}, "zab": {"1919810"}}, "8f6f2b5b3d485fe1886cec6a0be8c5d4"},
		{url.Values{"foo": {"one two"}, "bar": {"a!b'c(d)e*f"}, "w_rid": {"stale"}}, "b21904997bbb06f408ceff5171e05ebb"},
	} {
		if err := wbiSign(c.q, keys, now); err != nil {
			t.Fatal(err)
		}
		if got := c.q.Get("w_rid"); got != c.want {
			t.Errorf("w_rid = %s, want %s (%v)", got, c.want, c.q)
		}
		if c.q.Get("wts") != "1702204169" {
			t.Errorf("wts = %s", c.q.Get("wts"))
		}
	}
	if err := wbiSign(url.Values{}, "short", now); err == nil {
		t.Error("short keys signed")
	}
}

func TestRooms(t *testing.T) {
	var list []listRoom
	in := `[{"roomid":123,"title":"<em class=\"keyword\">英雄</em>联盟","cover":"//i0.hdslb.com/a.jpg","uname":"<em>主播</em>","online":"4567"},
		{"roomid":"9","title":"无封面","cover":"","uname":"b","online":0}]`
	if err := json.Unmarshal([]byte(in), &list); err != nil {
		t.Fatal(err)
	}
	rs := rooms(list)
	if len(rs) != 2 {
		t.Fatalf("%d rooms", len(rs))
	}
	r := rs[0]
	if r.ID != "123" || r.Title != "英雄联盟" || r.User != "主播" || r.Online != 4567 || r.Cover != "https://i0.hdslb.com/a.jpg@400w.jpg" {
		t.Errorf("room 0: %+v", r)
	}
	if rs[1].ID != "9" || rs[1].Cover != "" {
		t.Errorf("room 1: %+v", rs[1])
	}
}

func TestEnvelope(t *testing.T) {
	ok := envelope[int]{Code: 0}
	if ok.err("x") != nil {
		t.Error("code 0 is an error")
	}
	bad := envelope[int]{Code: -412, Message: "请求被拦截"}
	if err := bad.err("search"); err == nil || err.Error() != "bilibili: search: -412 请求被拦截" {
		t.Errorf("err = %v", err)
	}
}
