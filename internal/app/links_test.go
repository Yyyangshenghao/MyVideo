package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"myvideo/internal/sites"
	"myvideo/internal/vod/bilivod"
	"myvideo/internal/vod/dyvod"
)

func linkApp() *App {
	a := &App{vods: []*vodState{{p: &bilivod.Provider{}}, {p: &dyvod.Provider{}}}}
	a.platforms = newPlatforms(sites.All, a.vods)
	a.cur = a.platforms[0]
	return a
}

func TestResolveLink(t *testing.T) {
	a := linkApp()
	for in, want := range map[string]string{
		"https://www.huya.com/lpl":                                    "live huya lpl",
		"https://m.huya.com/660000?from=share":                        "live huya 660000",
		"https://live.bilibili.com/21452505?spm_id_from=333":          "live bilibili 21452505",
		"https://live.douyin.com/80017709309":                         "live douyin 80017709309",
		"https://www.bilibili.com/video/BV1GJ411x7h7/":                "vod bilibili BV1GJ411x7h7",
		"【标题】 https://www.douyin.com/video/7412345678901234567 复制此链接": "vod douyin 7412345678901234567",
		"https://www.huya.com/g/lol":                                  "",
		"英雄联盟":                                                        "",
	} {
		got := ""
		if lt, ok := a.resolveLink(in); ok {
			switch {
			case lt.live != nil:
				got = "live " + lt.live.ID() + " " + lt.room
			case lt.vod != nil:
				got = "vod " + lt.vod.p.ID() + " " + lt.video
			}
		}
		if got != want {
			t.Errorf("resolveLink(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFollowRedirects(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/s":
			http.Redirect(w, r, "/mid", http.StatusFound)
		case "/mid":
			http.Redirect(w, r, "https://www.iesdouyin.com/share/video/7412345678901234567/", http.StatusFound)
		}
	}))
	defer srv.Close()
	// The last hop leaves the test server: stop before it is fetched.
	redirectsTransport := redirects.Transport
	defer func() { redirects.Transport = redirectsTransport }()
	redirects.Transport = &stopAt{host: "www.iesdouyin.com", next: http.DefaultTransport}
	got, err := followRedirects(context.Background(), srv.URL+"/s")
	if err != nil || got != "https://www.iesdouyin.com/share/video/7412345678901234567/" {
		t.Fatalf("followRedirects = %q, %v", got, err)
	}
}

// stopAt answers requests to host with 200 and nothing else, without
// going there.
type stopAt struct {
	host string
	next http.RoundTripper
}

func (s *stopAt) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host == s.host {
		return &http.Response{StatusCode: 200, Body: http.NoBody, Request: r, Header: http.Header{}}, nil
	}
	return s.next.RoundTrip(r)
}

func TestGlobalSearchRows(t *testing.T) {
	a := linkApp()
	a.platforms[2].off = true // douyin
	a.startGlobalSearch("lol")
	var got []string
	for _, r := range a.global.rows {
		kind := "videos"
		if r.rooms != nil {
			kind = "rooms"
		}
		got = append(got, r.p.id+" "+kind)
	}
	want := []string{"huya rooms", "bilibili rooms", "bilibili videos"}
	if fmt.Sprint(got) != fmt.Sprint(want) || !a.globalOpen {
		t.Fatalf("rows %v, want %v", got, want)
	}
	a.seeAll(a.global.rows[2])
	if a.globalOpen || a.cur.id != "bilibili" || a.cur.vod.searched != "lol" || a.cur.page != a.cur.pageCount() || a.cur.liveSearch {
		t.Fatalf("see all: open %v, platform %s, page %d", a.globalOpen, a.cur.id, a.cur.page)
	}
	if n, cw := globalCols(1180); n != 4 || cw < cardMin {
		t.Errorf("globalCols(1180) = %d, %v", n, cw)
	}
}
