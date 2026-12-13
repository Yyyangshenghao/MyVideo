package app

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

func TestWordTokens(t *testing.T) {
	got := wordTokens(wordsOf{
		text:   "@乙 看 https://example.com/a?b=1。#旅行 @丙 #话题",
		links:  []vod.Link{{Text: "@乙", AuthorID: "sec-b"}},
		topics: true,
	})
	want := []token{
		{tokAuthor, "@乙", "sec-b"}, {tokText, " 看 ", ""}, {tokURL, "https://example.com/a?b=1", "https://example.com/a?b=1"},
		{tokText, "。", ""}, {tokTopic, "#旅行", "旅行"}, {tokText, " ", ""}, {tokMention, "@丙", ""},
		{tokText, " ", ""}, {tokTopic, "#话题", "话题"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tokens\n got %q\nwant %q", got, want)
	}
	// A comment's # is no topic; a link Douyin gives wins over the bare one.
	got = commentTokens(vod.Comment{Content: "#不是话题 戳 v.douyin.com/x https://v.douyin.com/abc/",
		Links: []vod.Link{{Text: "https://v.douyin.com/abc/", URL: "https://v.douyin.com/abc/"}}})
	if len(got) != 2 || got[0].kind != tokText || got[1] != (token{tokURL, "https://v.douyin.com/abc/", "https://v.douyin.com/abc/"}) {
		t.Fatalf("comment tokens %q", got)
	}
}

// profiled is a platform that reads anyone's profile.
type profiled struct{ fakeVOD }

func (profiled) Profile(_ context.Context, id string) (vod.Profile, error) {
	return vod.Profile{Author: vod.Author{ID: id}}, nil
}

// In a comment, an @mention Douyin links opens the person's page and a
// web link opens; in a description, a #topic searches.
func TestWordLinksGoSomewhere(t *testing.T) {
	defer func(f func(string)) { openExternal = f }(openExternal)
	var opened string
	openExternal = func(u string) { opened = u }
	a := testApp(t)
	a.searchLog = loadSearchLog(t.TempDir() + "/searches.json")
	st := a.vods[0]
	st.p = profiled{st.p.(fakeVOD)}
	v := vod.Video{ID: "1", Title: "视频"}
	vw := &videoWindow{app: a, st: st, key: "k", video: v, sidebar: true, side: 2,
		detail: &vod.Detail{Video: v, Desc: "周末去爬山 #徒步路线"}}
	cl := &vw.comments
	cl.target, cl.started, cl.searchAsked = vw.target(), true, true
	cl.items = []vod.Comment{{ID: "a", Author: vod.Author{Name: "甲"}, Content: "@乙 快看 https://example.com/x",
		Links: []vod.Link{{Text: "@乙", AuthorID: "sec-b"}}}}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Fill().Background(colSidebar).AlignItems(ui.Stretch).Children(func() {
			ui.Box(c).Grow(1)
			vw.side_(c)
		})
	}, 1100, 700)
	for range 5 {
		tt.Frame()
		tt.Advance(200 * time.Millisecond)
	}
	if err := tt.Click("打开链接 https://example.com/x"); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	tt.Frame()
	if opened != "https://example.com/x" {
		t.Fatalf("the link opened %q", opened)
	}
	if err := tt.Click("打开 @乙 的主页"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if st.author == nil || st.author.id != "sec-b" {
		t.Fatalf("the mention opened %+v", st.author)
	}
	st.author = nil
	vw.side = 0 // 简介
	tt.Frame()
	if err := tt.Click("搜索 徒步路线"); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	tt.Frame()
	if st.searched != "徒步路线" {
		t.Fatalf("the topic searched %q", st.searched)
	}
}

// A #topic in a swiped video's caption searches, and the words around it
// still fold and unfold the caption.
func TestCaptionTopicSearches(t *testing.T) {
	a := testApp(t)
	a.searchLog = loadSearchLog(t.TempDir() + "/searches.json")
	st := a.vods[0]
	v := vod.Video{ID: "1", Title: "看海", Author: vod.Author{Name: "作者"}}
	vw := &videoWindow{app: a, st: st, key: "k", video: v, detail: &vod.Detail{Video: v, Desc: "看海去 #海边日落"}}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Box(c).Fill().Background(ui.RGB(40, 60, 80)).Children(func() { vw.swipeCaption(c, true) })
	}, 640, 360)
	tt.Frame()
	if err := tt.Click("搜索 海边日落"); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	tt.Frame()
	if st.searched != "海边日落" {
		t.Fatalf("the topic searched %q", st.searched)
	}
	if vw.capOpen != "" {
		t.Fatal("clicking the topic unfolded the caption too")
	}
}
