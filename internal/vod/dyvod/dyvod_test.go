package dyvod

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"myvideo/internal/dy"
	live "myvideo/internal/site"
	"myvideo/internal/vod"
)

// fake stands in for *dy.Client.
type fake struct {
	signedOut
	feed      []dy.Video
	pages     [][]dy.Video // what each call of a Pager gives, then nothing
	comments  [][]dy.Comment
	danmaku   []dy.Danmaku
	dmFrom    time.Duration
	dmLength  time.Duration
	byID      map[string]dy.Video
	searchErr error
	watched   []string
	hot       []dy.Hot
	onAir     map[string]*dy.Video // the rooms Profile says each sec_uid is in
}

func (f *fake) HotSearch() ([]dy.Hot, error)       { return f.hot, nil }
func (f *fake) Suggest(q string) ([]string, error) { return []string{q + "1"}, nil }

// signedOut is the part of the client a signed-out test does not reach.
type signedOut struct{ liked map[string]bool }

func (signedOut) FollowFeed() dy.Pager[dy.Video]                { return pagerOf[dy.Video](nil) }
func (signedOut) History() dy.Pager[dy.Video]                   { return pagerOf[dy.Video](nil) }
func (signedOut) Collected() dy.Pager[dy.Video]                 { return pagerOf[dy.Video](nil) }
func (signedOut) Liked(string) dy.Pager[dy.Video]               { return pagerOf[dy.Video](nil) }
func (signedOut) MyPosts(string) dy.Pager[dy.Video]             { return pagerOf[dy.Video](nil) }
func (signedOut) WatchLater() dy.Pager[dy.Video]                { return pagerOf[dy.Video](nil) }
func (signedOut) CollectFolders() ([]dy.CollectFolder, error)   { return nil, nil }
func (signedOut) CollectFolderVideos(string) dy.Pager[dy.Video] { return pagerOf[dy.Video](nil) }
func (signedOut) SetWeb(dy.Web)                                 {}
func (signedOut) CheckLogin([]dy.Cookie) (bool, error)          { return false, nil }
func (signedOut) SaveCookies([]dy.Cookie) error                 { return nil }
func (signedOut) Logout() error                                 { return nil }
func (signedOut) Self() (dy.User, error)                        { return dy.User{}, dy.ErrNeedLogin }
func (signedOut) RefreshGuard() error                           { return nil }
func (signedOut) SyncCookies()                                  {}
func (signedOut) KeepReplyPage()                                {}
func (s signedOut) SetLiked(id string, on bool) error           { s.liked[id] = on; return nil }
func (s signedOut) SetCommentLiked(videoID, cid string, reply, on bool) error {
	s.liked[fmt.Sprintf("comment %s/%s reply=%v", videoID, cid, reply)] = on
	return nil
}
func (signedOut) SetSaved(string, int, bool) error              { return nil }
func (signedOut) SetFollowed(string, string, bool) (int, error) { return 1, nil }
func (signedOut) PublishComment(r dy.PublishCommentReq) (dy.Comment, error) {
	return dy.Comment{ID: "new", Text: r.Text}, nil
}
func (signedOut) SendDanmaku(string, string, time.Duration, string) error { return nil }

func pagerOf[T any](pages [][]T) dy.Pager[T] {
	i := 0
	return func() ([]T, error) {
		if i >= len(pages) {
			return nil, nil
		}
		i++
		return pages[i-1], nil
	}
}

func (f *fake) Feed() ([]dy.Video, error)                { return f.feed, nil }
func (f *fake) Watched(id, _ string, _ int) error        { f.watched = append(f.watched, id); return nil }
func (f *fake) Picks(int) dy.Pager[dy.Video]             { return pagerOf(f.pages) }
func (f *fake) Related(string) dy.Pager[dy.Video]        { return pagerOf(f.pages) }
func (f *fake) MixVideos(string) dy.Pager[dy.Video]      { return pagerOf(f.pages) }
func (f *fake) Posts(string) dy.Pager[dy.Video]          { return pagerOf(f.pages) }
func (f *fake) Comments(string) dy.Pager[dy.Comment]     { return pagerOf(f.comments) }
func (f *fake) Replies(_, _ string) dy.Pager[dy.Comment] { return pagerOf(f.comments) }
func (f *fake) Profile(id string) (dy.User, error) {
	return dy.User{ID: id, Name: "作者", Followers: 12, Works: 3, Live: f.onAir[id]}, nil
}

func (f *fake) Search(string) dy.Pager[dy.Video] {
	if f.searchErr != nil {
		return func() ([]dy.Video, error) { return nil, f.searchErr }
	}
	return pagerOf(f.pages)
}

func (f *fake) Video(id string) (dy.Video, error) {
	if v, ok := f.byID[id]; ok {
		return v, nil
	}
	return dy.Video{}, errors.New("403")
}

func (f *fake) Danmaku(_ string, length, from, to time.Duration) ([]dy.Danmaku, error) {
	f.dmLength, f.dmFrom = length, from
	return f.danmaku, nil
}

func clip(id string) dy.Video {
	return dy.Video{ID: id, Desc: "标题 " + id + "\n第二行 #话题", Author: "作者", AuthorID: "sec-" + id,
		Cover: "https://p/crop/" + id, Poster: "https://p/origin/" + id, PlayURL: "https://v/" + id, Duration: 70 * time.Second, Likes: 23456, Comments: 9,
		Qualities: []dy.Quality{{Name: "1080P", URL: "https://v/" + id + "/1080"}, {Name: "720P", URL: "https://v/" + id + "/720"}}}
}

// Lists leave out live rooms (unless 推荐 is told to keep them) and ads,
// and keep 图文 posts, which have no play address.
func TestListsLeaveOutWhatDoesNotPlay(t *testing.T) {
	live, album, ad := clip("live"), clip("album"), clip("ad")
	live.Live = &dy.Live{}
	album.Album = &dy.PhotoAlbum{Photos: []dy.Photo{{URL: "a.webp"}, {FallbackURL: "b.jpg"}}, MusicURL: "m.mp3", MusicVolume: 50}
	album.PlayURL, album.Duration = "", 0
	ad.Ad = true
	p := newProvider(&fake{feed: []dy.Video{clip("1"), live, album, ad, clip("2")}})
	ctx := context.Background()
	pg, err := p.Feed(ctx, feedRecommend, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(pg.Videos) != 3 || pg.Next == "" || pg.Videos[1].ID != "album" || pg.Videos[1].Pictures != 2 || pg.Videos[0].Pictures != 0 {
		t.Fatalf("page %+v", pg)
	}
	d, err := p.Detail(ctx, "album")
	if err != nil || d.Album == nil {
		t.Fatalf("album detail %+v %v", d, err)
	}
	if al := d.Album; len(al.Pictures) != 2 || al.Pictures[0].Large() != "a.webp" || al.Pictures[1].Large() != "b.jpg" || al.Music != "m.mp3" || al.MusicGain != 0.5 {
		t.Errorf("album %+v", al)
	}
	if _, err := p.Stream(ctx, "album", "album", 0); err == nil {
		t.Error("a 图文 post has a stream")
	}
	if d, _ := p.Detail(ctx, "1"); d.Album != nil {
		t.Error("a video has an album")
	}
	v := pg.Videos[0]
	if v.Title != "标题 1" || v.Author.ID != "sec-1" || v.Reason != "2.3万赞" || v.Duration != 70*time.Second {
		t.Errorf("video %+v", v)
	}
}

func TestPagersByCursor(t *testing.T) {
	p := newProvider(&fake{pages: [][]dy.Video{{clip("1")}, {clip("2")}}})
	ctx := context.Background()
	feed := p.Feeds()[7].ID // 精选, after 推荐 关注 and 我的's five
	a, err := p.Feed(ctx, feed, "")
	if err != nil || len(a.Videos) != 1 || a.Next == "" {
		t.Fatalf("first %+v %v", a, err)
	}
	b, err := p.Feed(ctx, feed, a.Next)
	if err != nil || len(b.Videos) != 1 || b.Videos[0].ID != "2" || b.Next == "" {
		t.Fatalf("second %+v %v", b, err)
	}
	c, err := p.Feed(ctx, feed, b.Next)
	if err != nil || len(c.Videos) != 0 || c.Next != "" {
		t.Fatalf("end %+v %v", c, err)
	}
	if _, err := p.Feed(ctx, feed, a.Next); err == nil {
		t.Error("a cursor read twice")
	}
}

func TestDetailAndStreamFromTheList(t *testing.T) {
	p := newProvider(&fake{feed: []dy.Video{clip("1")}})
	ctx := context.Background()
	if _, err := p.Feed(ctx, feedRecommend, ""); err != nil {
		t.Fatal(err)
	}
	d, err := p.Detail(ctx, "1")
	if err != nil {
		t.Fatal(err)
	}
	// The stage shows the cover at the video's own proportions, not the list's crop.
	if d.Video.Cover != "https://p/crop/1" || d.Video.Poster != "https://p/origin/1" {
		t.Errorf("covers %q %q", d.Video.Cover, d.Video.Poster)
	}
	if len(d.Parts) != 1 || d.Parts[0].ID != "1" || d.Stats.Likes != 23456 || d.Desc != "标题 1\n第二行 #话题" {
		t.Errorf("detail %+v", d)
	}
	s, err := p.Stream(ctx, "1", "1", 0)
	if err != nil || s.Quality.Name != "智能" || len(s.Candidates) != 1 || s.Candidates[0].URL != "https://v/1" {
		t.Fatalf("smart %+v %v", s, err)
	}
	if len(s.Qualities) != 3 || s.Qualities[2].Name != "720P" || s.Candidates[0].Options.Headers["Referer"] == "" {
		t.Errorf("qualities %+v", s)
	}
	s, err = p.Stream(ctx, "1", "1", 2)
	if err != nil || s.Quality.Name != "720P" || len(s.Candidates) != 2 || s.Candidates[0].URL != "https://v/1/720" || s.Candidates[1].URL != "https://v/1" {
		t.Errorf("720P %+v %v", s, err)
	}
	if _, err := p.Detail(ctx, "unknown"); err == nil {
		t.Error("a video no list brought")
	}
}

// Detail names the collection without reading it, so that the video
// plays at once; SeriesItems reads it when the 选集 tab wants it.
func TestDetailLeavesTheSeriesToSeriesItems(t *testing.T) {
	ep := clip("1")
	ep.Mix = dy.Mix{ID: "m", Name: "合集名"}
	f := &fake{feed: []dy.Video{ep}, pages: [][]dy.Video{{clip("2"), clip("3")}}}
	p := newProvider(f)
	ctx := context.Background()
	if _, err := p.Feed(ctx, feedRecommend, ""); err != nil {
		t.Fatal(err)
	}
	d, err := p.Detail(ctx, "1")
	if err != nil || d.Series != "合集名" || d.SeriesItems != nil {
		t.Fatalf("detail %+v %v", d, err)
	}
	vs, err := p.SeriesItems(ctx, "1")
	if err != nil || len(vs) != 2 || vs[0].ID != "2" {
		t.Errorf("series %+v %v", vs, err)
	}
}

func TestDanmakuWindows(t *testing.T) {
	f := &fake{feed: []dy.Video{clip("1")}, danmaku: []dy.Danmaku{{At: 40 * time.Second, Text: "好"}}}
	p := newProvider(f)
	ctx := context.Background()
	p.Feed(ctx, feedRecommend, "")
	ds, err := p.DanmakuSegment(ctx, "1", 1)
	if err != nil || len(ds) != 1 || ds[0].Text != "好" || ds[0].Mode != 1 {
		t.Fatalf("danmaku %+v %v", ds, err)
	}
	if f.dmFrom != danmakuWindow || f.dmLength != 70*time.Second {
		t.Errorf("asked from %v of %v", f.dmFrom, f.dmLength)
	}
	if ds, _ := p.DanmakuSegment(ctx, "1", 3); ds != nil {
		t.Errorf("past the end: %+v", ds)
	}
}

func TestComments(t *testing.T) {
	when := time.Unix(1700000000, 0)
	f := &fake{feed: []dy.Video{clip("1")}, comments: [][]dy.Comment{{{ID: "c1", Author: "甲", AuthorID: "sec-a", Text: "好看",
		Likes: 5, Replies: 2, Time: when, Place: "广东", Pics: []dy.CommentPic{{Thumb: "t", Origin: "o"}}}}}}
	p := newProvider(f)
	ctx := context.Background()
	p.Feed(ctx, feedRecommend, "")
	cp, err := p.Comments(ctx, vod.Target{VideoID: "1", PartID: "1"}, "", false)
	if err != nil || len(cp.Comments) != 1 || cp.Total != 9 || cp.Next == "" {
		t.Fatalf("comments %+v %v", cp, err)
	}
	c := cp.Comments[0]
	if c.Author.ID != "sec-a" || c.ReplyCount != 2 || c.Location != "广东" || len(c.Pictures) != 1 || c.Pictures[0] != (vod.Picture{Thumb: "t", Full: "o"}) || !c.Created.Equal(when) {
		t.Errorf("comment %+v", c)
	}
}

func TestLoginRequired(t *testing.T) {
	p := newProvider(&fake{searchErr: dy.ErrNeedLogin})
	if _, err := p.Search(context.Background(), "猫", ""); !errors.Is(err, vod.ErrLoginRequired) {
		t.Errorf("search: %v", err)
	}
}

func TestFeedsAreKnownTabs(t *testing.T) {
	fs := (&Provider{}).Feeds()
	if len(fs) != 7+len(picksTabs) || fs[7].Name != "全部" || fs[7].Group != "精选" || !fs[1].NeedsLogin || !fs[6].NeedsLogin ||
		fs[2].Name != "作品" || !fs[2].Portrait || fs[4].Folders != vod.FoldersToo {
		t.Errorf("feeds %+v", fs)
	}
}

// Watching a video is told Douyin once, signed in, so that the recommend
// feed does not bring it back.
func TestReportProgressTellsWatchedOnce(t *testing.T) {
	f := &fake{feed: []dy.Video{clip("1")}}
	p := newProvider(f)
	ctx := context.Background()
	p.Feed(ctx, feedRecommend, "")
	p.ReportProgress(ctx, "1", "1", time.Second)
	if len(f.watched) != 0 {
		t.Fatalf("signed out told %v", f.watched)
	}
	p.signed = true
	for range 3 {
		if err := p.ReportProgress(ctx, "1", "1", time.Second); err != nil {
			t.Fatal(err)
		}
	}
	p.ReportProgress(ctx, "unknown", "unknown", 0)
	if len(f.watched) != 1 || f.watched[0] != "1" {
		t.Errorf("watched %v, want [1]", f.watched)
	}
}

func TestActionsNeedLogin(t *testing.T) {
	f := &fake{feed: []dy.Video{clip("1")}}
	f.liked = map[string]bool{}
	p := newProvider(f)
	ctx := context.Background()
	p.Feed(ctx, feedRecommend, "")
	tg := vod.Target{VideoID: "1", PartID: "1"}
	if err := p.Like(ctx, tg, true); !errors.Is(err, vod.ErrLoginRequired) {
		t.Fatalf("signed out: %v", err)
	}
	if _, err := p.Feed(ctx, feedFollowing, ""); !errors.Is(err, vod.ErrLoginRequired) {
		t.Errorf("关注 signed out: %v", err)
	}
	p.signed, p.self = true, &dy.User{ID: "me", UID: "42"}
	if err := p.Like(ctx, tg, true); err != nil || !f.liked["1"] {
		t.Fatalf("like: %v %v", err, f.liked)
	}
	rel, err := p.Relation(ctx, tg)
	if err != nil || !rel.Liked {
		t.Errorf("relation after like: %+v %v", rel, err)
	}
	if err := p.Follow(ctx, "sec-1", true); err != nil {
		t.Fatal(err)
	}
	if rel, _ := p.Relation(ctx, tg); !rel.Following {
		t.Errorf("relation after follow: %+v", rel)
	}
	c, err := p.PostComment(ctx, tg, "", "", "好")
	if err != nil || c.ID != "new" {
		t.Errorf("comment %+v %v", c, err)
	}
	if _, err := p.SendDanmaku(ctx, tg, time.Second, "好"); err != nil {
		t.Error(err)
	}
}

func TestVerifyKeepsThePage(t *testing.T) {
	calls := 0
	f := &fake{}
	p := newProvider(f)
	pager := func() ([]dy.Video, error) {
		calls++
		switch calls {
		case 1:
			return []dy.Video{clip("1")}, nil
		case 2:
			return nil, dy.ErrVerify
		}
		return []dy.Video{clip("2")}, nil
	}
	a, err := p.videoPage("", func() dy.Pager[dy.Video] { return pager })
	if err != nil || a.Next == "" {
		t.Fatal(a, err)
	}
	_, err = p.videoPage(a.Next, nil)
	var vr *vod.VerifyRequired
	if !errors.As(verify(err, "/path"), &vr) || vr.Key != "/path" {
		t.Fatalf("not a VerifyRequired: %v", verify(err, "/path"))
	}
	b, err := p.videoPage(a.Next, nil) // after the check: the same page again
	if err != nil || len(b.Videos) != 1 || b.Videos[0].ID != "2" {
		t.Fatalf("again: %+v %v", b, err)
	}
}

func TestLibraryFeedsNeedLogin(t *testing.T) {
	p := newProvider(&fake{})
	for _, id := range []string{feedHistory, feedSaved, feedLiked} {
		if _, err := p.Feed(context.Background(), id, ""); !errors.Is(err, vod.ErrLoginRequired) {
			t.Errorf("%s: %v", id, err)
		}
	}
}

func TestResolve(t *testing.T) {
	p := &Provider{}
	for in, want := range map[string]string{
		"https://www.douyin.com/video/7412345678901234567":                        "7412345678901234567",
		"https://www.iesdouyin.com/share/video/7412345678901234567/?region=CN":    "7412345678901234567",
		"https://www.douyin.com/user/MS4wLjAB?modal_id=7412345678901234567&vid=1": "7412345678901234567",
		"7412345678901234567":            "7412345678901234567",
		"猫猫":                             "",
		"https://live.douyin.com/123456": "",
	} {
		got, ok := p.Resolve(in)
		if got != want || ok != (want != "") {
			t.Errorf("Resolve(%q) = %q %v, want %q", in, got, ok, want)
		}
	}
}

// emojiFake is fake reading Douyin's emoji, as the client does.
type emojiFake struct {
	*fake
	asked int
}

func (f *emojiFake) Emojis() (map[string]string, error) {
	f.asked++
	return map[string]string{"[赞]": "https://e/zan.png", "[捂脸]": "https://e/wulian.png"}, nil
}

// A comment's [表情] come with their pictures, Douyin's emoji read once.
func TestCommentEmojis(t *testing.T) {
	f := &emojiFake{fake: &fake{feed: []dy.Video{clip("1")}, comments: [][]dy.Comment{{
		{ID: "c1", Text: "好看[赞][赞][不认识]"}, {ID: "c2", Text: "没有表情"},
	}, {{ID: "c3", Text: "[捂脸]"}}}}}
	p := newProvider(f)
	ctx := context.Background()
	p.Feed(ctx, feedRecommend, "")
	cp, err := p.Comments(ctx, vod.Target{VideoID: "1"}, "", false)
	if err != nil || len(cp.Comments) != 2 {
		t.Fatalf("comments %+v %v", cp, err)
	}
	if e := cp.Comments[0].Emotes; len(e) != 1 || e["[赞]"] != "https://e/zan.png" {
		t.Errorf("c1 emotes %v", e)
	}
	if e := cp.Comments[1].Emotes; e != nil {
		t.Errorf("c2 emotes %v", e)
	}
	cp, _ = p.Comments(ctx, vod.Target{VideoID: "1"}, cp.Next, false)
	if len(cp.Comments) != 1 || cp.Comments[0].Emotes["[捂脸]"] == "" {
		t.Errorf("page 2 %+v", cp.Comments)
	}
	if f.asked != 1 {
		t.Errorf("emoji read %d times, want once", f.asked)
	}
}

// A comment's 🔍 words come as its Searches, and the word atop the
// comments is the one the video came with.
func TestCommentSearchWords(t *testing.T) {
	v := clip("1")
	v.CommentSearch = dy.SearchPrompt{Hint: "大家都在搜", Word: "贵阳美食"}
	text := "去青岩古镇吧"
	at := strings.Index(text, "青岩古镇")
	f := &fake{feed: []dy.Video{v}, comments: [][]dy.Comment{{{ID: "c1", Text: text,
		Links: []dy.CommentLink{{Start: at, End: at + len("青岩古镇"), Kind: dy.CommentSearch, Target: "青岩古镇攻略"}}}}}}
	p := newProvider(f)
	ctx := context.Background()
	p.Feed(ctx, feedRecommend, "")
	cp, err := p.Comments(ctx, vod.Target{VideoID: "1"}, "", false)
	if err != nil || len(cp.Comments) != 1 {
		t.Fatalf("comments %+v %v", cp, err)
	}
	if s := cp.Comments[0].Searches; len(s) != 1 || s[0] != (vod.SearchWord{Text: "青岩古镇", Query: "青岩古镇攻略"}) {
		t.Errorf("searches %+v", s)
	}
	if hint, word, err := p.CommentSearch(ctx, vod.Target{VideoID: "1"}); err != nil || hint != "大家都在搜" || word != "贵阳美食" {
		t.Errorf("comment search %q %q %v", hint, word, err)
	}
}

func TestHotSearch(t *testing.T) {
	p := newProvider(&fake{hot: []dy.Hot{{Word: "置顶"}, {Word: ""}, {Word: "热词", Value: 12000}}})
	hs, err := p.HotSearch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []vod.HotWord{{Word: "置顶"}, {Word: "热词", Heat: 12000}}
	if !reflect.DeepEqual(hs, want) {
		t.Fatalf("HotSearch = %+v, want %+v", hs, want)
	}
	if ss, _ := p.Suggest(context.Background(), "猫"); !reflect.DeepEqual(ss, []string{"猫1"}) {
		t.Fatalf("Suggest = %v", ss)
	}
}

// A comment's @mentions and web links, and a description's @mentions, go
// to vod as Links; its search words stay Searches.
func TestLinks(t *testing.T) {
	text := "@乙 看 https://x.cn 搜 青岩"
	c := dy.Comment{ID: "c1", Text: text, Links: []dy.CommentLink{
		{Start: 0, End: len("@乙"), Kind: dy.CommentMention, Target: "sec-b"},
		{Start: strings.Index(text, "https"), End: strings.Index(text, " 搜"), Kind: dy.CommentURL, Target: "https://x.cn"},
		{Start: strings.Index(text, "青岩"), End: len(text), Kind: dy.CommentSearch, Target: "青岩古镇"},
		{Start: 5, End: 999, Kind: dy.CommentMention, Target: "bad"},
	}}
	got := comments([]dy.Comment{c})[0]
	want := []vod.Link{{Text: "@乙", AuthorID: "sec-b"}, {Text: "https://x.cn", URL: "https://x.cn"}}
	if !reflect.DeepEqual(got.Links, want) || len(got.Searches) != 1 || got.Searches[0].Query != "青岩古镇" {
		t.Fatalf("links %+v searches %+v", got.Links, got.Searches)
	}
	v := clip("1")
	v.Desc = "和 @丙 去爬山"
	at := strings.Index(v.Desc, "@")
	v.Mentions = []dy.Mention{{Start: at, End: at + len("@丙"), SecUID: "sec-c"}}
	p := newProvider(&fake{feed: []dy.Video{v}})
	p.Feed(context.Background(), feedRecommend, "")
	d, err := p.Detail(context.Background(), "1")
	if err != nil || !reflect.DeepEqual(d.Links, []vod.Link{{Text: "@丙", AuthorID: "sec-c"}}) {
		t.Fatalf("detail links %+v %v", d.Links, err)
	}
}

// 推荐's rooms on air are left out unless the app asks for them; ended
// rooms never come.
func TestLiveInFeed(t *testing.T) {
	room := dy.Video{ID: "live:7", Desc: "唱歌", Author: "主播", Cover: "c", Live: &dy.Live{RoomID: "7", WebRID: "123", Viewers: "1.2万",
		Streams: []dy.LiveStream{{Name: "原画", URL: "o.m3u8", FLV: "o.flv", BackupURL: "o2.m3u8"}, {Name: "标清"}}}}
	ended := dy.Video{ID: "live:8", Live: &dy.Live{RoomID: "8", WebRID: "456", Ended: true}}
	f := &fake{feed: []dy.Video{clip("1"), room, ended}}
	p := newProvider(f)
	ctx := context.Background()
	pg, err := p.Feed(ctx, feedRecommend, "")
	if err != nil || len(pg.Videos) != 1 || pg.Videos[0].ID != "1" {
		t.Fatalf("rooms off: %+v %v", pg.Videos, err)
	}
	p.SetFeedFilter(vod.FeedFilter{Ads: true})
	pg, _ = p.Feed(ctx, feedRecommend, "")
	if len(pg.Videos) != 2 {
		t.Fatalf("rooms on: %+v", pg.Videos)
	}
	got := pg.Videos[1]
	if got.LiveRoom != "123" || got.Title != "唱歌" || got.Reason != "1.2万人在看" || got.Author.Name != "主播" {
		t.Errorf("room %+v", got)
	}
	// Its streams come with it, FLV first, so that it plays at once.
	if ls := got.LiveStreams; len(ls) != 1 || ls[0].Name != "原画" || strings.Join(ls[0].URLs, " ") != "o.flv o.m3u8 o2.m3u8" || ls[0].Headers["Referer"] == "" {
		t.Errorf("streams %+v", ls)
	}
	if pg.Videos[0].LiveRoom != "" {
		t.Error("a video has a room")
	}
}

// A profile says the room they are on air in, by its address on
// live.douyin.com, and none for a room that has ended.
func TestProfileOnAir(t *testing.T) {
	f := &fake{onAir: map[string]*dy.Video{
		"live": {Live: &dy.Live{RoomID: "7", WebRID: "123"}},
		"done": {Live: &dy.Live{RoomID: "8", WebRID: "456", Ended: true}},
	}}
	p := newProvider(f)
	for id, want := range map[string]string{"live": "123", "done": "", "none": ""} {
		pr, err := p.Profile(context.Background(), id)
		if err != nil || pr.LiveRoom != want {
			t.Errorf("Profile(%q).LiveRoom = %q, %v; want %q", id, pr.LiveRoom, err, want)
		}
	}
}

// 推荐过滤 skips ads, rooms on air and 图文 posts as it says, each on its
// own; an ad's room goes with the ads.
func TestFeedFilter(t *testing.T) {
	album := clip("al")
	album.Album = &dy.PhotoAlbum{Photos: []dy.Photo{{URL: "a.webp"}}}
	album.PlayURL = ""
	ad := clip("ad")
	ad.Ad = true
	room := dy.Video{ID: "live:7", Author: "主播", Live: &dy.Live{RoomID: "7", WebRID: "123"}}
	adRoom := dy.Video{ID: "live:9", Author: "商家", Ad: true, Live: &dy.Live{RoomID: "9", WebRID: "999"}}
	p := newProvider(&fake{feed: []dy.Video{clip("1"), album, ad, room, adRoom}})
	for _, tc := range []struct {
		f    vod.FeedFilter
		want string
	}{
		{vod.DefaultFeedFilter, "1 al"},
		{vod.FeedFilter{}, "1 al ad live:7 live:9"},
		{vod.FeedFilter{Ads: true}, "1 al live:7"},
		{vod.FeedFilter{Live: true}, "1 al ad"},
		{vod.FeedFilter{Albums: true}, "1 ad live:7 live:9"},
		{vod.FeedFilter{Ads: true, Live: true, Albums: true}, "1"},
	} {
		p.SetFeedFilter(tc.f)
		pg, err := p.Feed(context.Background(), feedRecommend, "")
		var ids []string
		for _, v := range pg.Videos {
			ids = append(ids, v.ID)
		}
		if got := strings.Join(ids, " "); err != nil || got != tc.want {
			t.Errorf("%+v: %q, want %q (%v)", tc.f, got, tc.want, err)
		}
	}
}

// A reply to a reply carries the reply it answers.
func TestCommentParentID(t *testing.T) {
	if got := comments([]dy.Comment{{ID: "3", ReplyToReply: "2"}})[0].ParentID; got != "2" {
		t.Errorf("parent %q", got)
	}
}

// A live room's danmaku come with the pictures of the [表情] they name.
func TestLiveChatEmotes(t *testing.T) {
	p := newProvider(&emojiFake{fake: &fake{}})
	if e := p.emotesIn("主播[赞][不认识]"); len(e) != 1 || e["[赞]"] != "https://e/zan.png" {
		t.Errorf("emotes %v", e)
	}
	if e := p.emotesIn("没有表情"); e != nil {
		t.Errorf("plain text: emotes %v", e)
	}
}

func (f *emojiFake) EmojiList() ([]dy.Emoji, error) {
	return []dy.Emoji{{Name: "[赞]", URL: "https://e/zan.png"}, {Name: "[捂脸]", URL: "https://e/wulian.png"}}, nil
}

// Douyin's panel of emoji, in its order, is the comment box's and the
// rooms' alike.
func TestEmotePanels(t *testing.T) {
	p := newProvider(&emojiFake{fake: &fake{}})
	got, err := p.CommentEmotes(context.Background())
	if err != nil || len(got) != 2 || got[0] != (vod.Emote{Code: "[赞]", URL: "https://e/zan.png"}) {
		t.Errorf("comments: %v %v", got, err)
	}
	inRoom, err := p.LiveChatSender().(live.EmoteLister).LiveEmotes(context.Background(), nil)
	if err != nil || len(inRoom) != 2 || inRoom[1].Code != "[捂脸]" {
		t.Errorf("live: %v %v", inRoom, err)
	}
}

// slowEmojis is Douyin's emoji read slowly, till let go.
type slowEmojis struct {
	*fake
	release chan struct{}
}

func (s *slowEmojis) Emojis() (map[string]string, error) {
	<-s.release
	return map[string]string{"[赞]": "https://e/zan.png"}, nil
}

func (s *slowEmojis) LivePoll(dy.Live) func(context.Context) ([]dy.LiveMessage, time.Duration, error) {
	return func(context.Context) ([]dy.LiveMessage, time.Duration, error) {
		return []dy.LiveMessage{{User: "u", Text: "好[赞]"}}, 10 * time.Millisecond, nil
	}
}

// The room's chat, polled, never waits for Douyin's emoji: those not read
// yet are read aside, and the danmaku after have their pictures.
func TestLiveChatEmotesNeverWait(t *testing.T) {
	s := &slowEmojis{fake: &fake{}, release: make(chan struct{})}
	p := newProvider(s)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got := make(chan live.Danmaku, 100)
	go p.LiveChatReader().ReadDanmaku(ctx, &live.Detail{ID: "1", ChatID: "2"}, func(dm live.Danmaku) {
		select {
		case got <- dm:
		default:
		}
	})
	select {
	case dm := <-got:
		if dm.Emotes != nil {
			t.Fatalf("emoji before they were read: %v", dm.Emotes)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the chat waited for the emoji to be read")
	}
	close(s.release)
	deadline := time.After(3 * time.Second)
	for {
		select {
		case dm := <-got:
			if dm.Emotes["[赞]"] == "https://e/zan.png" {
				return
			}
		case <-deadline:
			t.Fatal("the danmaku after never had the pictures")
		}
	}
}

// 音量均衡 is off until told (MyDouyin's default): leveling costs each
// video some 0.4 s before it moves on macOS. Told, the videos and 图文
// music opened from then on level.
func TestLevelingOffUntilTold(t *testing.T) {
	album := clip("album")
	album.Album = &dy.PhotoAlbum{Photos: []dy.Photo{{URL: "a.webp"}}, MusicURL: "m.mp3"}
	p := newProvider(&fake{feed: []dy.Video{clip("1"), album}})
	ctx := context.Background()
	if _, err := p.Feed(ctx, feedRecommend, ""); err != nil {
		t.Fatal(err)
	}
	check := func(want bool) {
		t.Helper()
		s, err := p.Stream(ctx, "1", "1", 0)
		if err != nil || s.Candidates[0].Options.LoudnessNorm != want {
			t.Errorf("video leveling %v, want %v (%v)", s.Candidates, want, err)
		}
		d, err := p.Detail(ctx, "album")
		if err != nil || d.Album == nil || d.Album.MusicOptions.LoudnessNorm != want {
			t.Errorf("music leveling %+v, want %v (%v)", d, want, err)
		}
	}
	check(false)
	p.SetLoudnessNorm(true)
	check(true)
}
