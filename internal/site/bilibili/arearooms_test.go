package bilibili

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"myvideo/internal/site"
)

type roundTrip func(*http.Request) string

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader([]byte(f(r)))), Request: r}, nil
}

// signedOut is a Site with what it reads before a list read already.
func signedOut() *Site {
	return &Site{buvid3: "b3", buvid4: "b4", imgKey: "7cd084941338484aae1ad9425b84077c", subKey: "4932caff0ff746eab6f01bf08b70ac45",
		keysAt: time.Now(), accessID: "w"}
}

// Signed out, the web's area list is held back (-352): the older list,
// which answers, is read instead.
func TestCategoryRoomsRiskFallback(t *testing.T) {
	var asked []string
	old := site.HTTP.Transport
	site.HTTP.Transport = roundTrip(func(r *http.Request) string {
		asked = append(asked, r.URL.Path)
		switch r.URL.Path {
		case "/xlive/web-interface/v1/second/getList":
			return `{"code":-352,"message":"-352"}`
		case "/room/v3/area/getRoomList":
			q := r.URL.Query()
			if q.Get("parent_area_id") != "2" || q.Get("area_id") != "86" || q.Get("sort_type") != "online" || q.Get("page_size") != "30" {
				t.Errorf("v3 query %v", q)
			}
			if q.Get("page") == "2" {
				return `{"code":0,"data":{"count":31,"list":[{"roomid":2,"title":"二","uname":"B","online":1,"cover":"http://i0.hdslb.com/b.jpg"}]}}`
			}
			return `{"code":0,"data":{"count":31,"list":[{"roomid":545068,"title":"<em class=\"keyword\">德云色</em>","uname":"A","online":275057,"cover":"http://i0.hdslb.com/a.jpg"}]}}`
		}
		t.Errorf("unexpected %s", r.URL)
		return `{}`
	})
	t.Cleanup(func() { site.HTTP.Transport = old })

	s := signedOut()
	sub := site.SubCategory{ID: "86", ParentID: "2"}
	p, err := s.CategoryRooms(context.Background(), sub, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Rooms) != 1 || !p.HasMore {
		t.Fatalf("page 1 = %+v", p)
	}
	if r := p.Rooms[0]; r.ID != "545068" || r.Title != "德云色" || r.User != "A" || r.Online != 275057 || r.Cover != "https://i0.hdslb.com/a.jpg@400w.jpg" {
		t.Errorf("room = %+v", r)
	}
	if p, err := s.CategoryRooms(context.Background(), sub, 2); err != nil || p.HasMore || len(p.Rooms) != 1 {
		t.Errorf("page 2 (the last of 31) = %+v, %v", p, err)
	}
	if got := strings.Join(asked, ","); !strings.Contains(got, "getList,/room/v3/area/getRoomList") {
		t.Errorf("asked %s", got)
	}
}

// Another error is not the risk control's: it is shown, not gone around.
func TestCategoryRoomsOtherError(t *testing.T) {
	old := site.HTTP.Transport
	site.HTTP.Transport = roundTrip(func(r *http.Request) string {
		if strings.Contains(r.URL.Path, "v3") {
			t.Error("fell back on an error not -352")
		}
		return `{"code":-400,"message":"请求错误"}`
	})
	t.Cleanup(func() { site.HTTP.Transport = old })
	_, err := signedOut().CategoryRooms(context.Background(), site.SubCategory{ID: "86", ParentID: "2"}, 1)
	if err == nil || !strings.Contains(err.Error(), "-400 请求错误") || isRiskBlocked(err) {
		t.Errorf("err %v", err)
	}
}
