package huya

import (
	"errors"
	"testing"
)

func TestParseFollowed(t *testing.T) {
	p, err := parseFollowed([]byte(`{"status":1000,"result":{"page":1,"totalPage":2,"list":[
		{"nick":"A","screenshot":"http://x/a.jpg","intro":"hi","totalCount":12,"isLive":true,"profileRoom":10188},
		{"nick":"B","avatar180":"https://x/b.jpg","intro":"","totalCount":3,"isLive":false,"profileRoom":"798"}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if !p.HasMore || len(p.Rooms) != 2 {
		t.Fatalf("page = %+v", p)
	}
	a, b := p.Rooms[0], p.Rooms[1]
	if a.ID != "10188" || a.Offline || a.Online != 12 || a.Title != "hi" || a.Cover == "" || a.Cover[:8] != "https://" {
		t.Fatalf("a = %+v", a)
	}
	if b.ID != "798" || !b.Offline || b.Title != "B" || b.Cover == "" {
		t.Fatalf("b = %+v", b)
	}
	if _, err := parseFollowed([]byte(`{"status":1401,"message":"未登录！"}`)); !errors.Is(err, ErrLoginRequired) {
		t.Fatalf("signed out: %v", err)
	}
}
