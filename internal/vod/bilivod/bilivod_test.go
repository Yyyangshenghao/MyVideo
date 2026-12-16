package bilivod

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"myvideo/internal/bili"
	"myvideo/internal/vod"
)

// fake stands in for *bili.Client: the embedded interface panics on any
// method a test did not expect.
type fake struct {
	client
	loggedIn   bool
	detail     bili.VideoDetail
	details    int
	playback   bili.Playback
	info       bili.PlayerInfo
	segIndex   int
	sortMode   int
	commentAID int64
	poll       bili.QRStatus
	season     bili.PGCSeason
	pgcEP      int64
	pgcCID     int64
	liked      string
	coins      int
	favAdd     []int64
}

func (f *fake) PGCSeasonDetail(context.Context, int64, int64) (bili.PGCSeason, error) {
	return f.season, nil
}
func (f *fake) PGCPlayURL(_ context.Context, epID, cid int64, qn int) (bili.Playback, error) {
	f.pgcEP, f.pgcCID = epID, cid
	return bili.Playback{DurlURL: "ep.mp4", Quality: 80}, nil
}
func (f *fake) LikeVideo(_ context.Context, bvid string, like bool) error {
	f.liked = bvid
	return nil
}
func (f *fake) CoinVideo(_ context.Context, bvid string, n int, also bool) error {
	f.coins = n
	return nil
}
func (f *fake) FavoriteVideo(_ context.Context, aid int64, add, del []int64) error {
	f.commentAID, f.favAdd = aid, add
	return nil
}

func (f *fake) LoggedIn() bool { return f.loggedIn }
func (f *fake) VideoDetail(_ context.Context, bvid string) (bili.VideoDetail, error) {
	f.details++
	return f.detail, nil
}
func (f *fake) PlayURL(context.Context, string, int64, int) (bili.Playback, error) {
	return f.playback, nil
}
func (f *fake) PlayerInfo(context.Context, string, int64) (bili.PlayerInfo, error) {
	return f.info, nil
}
func (f *fake) MediaClient() *http.Client { return nil }
func (f *fake) DanmakuSegment(_ context.Context, cid int64, index int) ([]bili.Danmaku, error) {
	f.segIndex = index
	return []bili.Danmaku{{At: time.Second, Text: "hi", Color: 0xffffff, Mode: 1}}, nil
}
func (f *fake) Comments(_ context.Context, aid int64, offset string, sortMode int) (bili.CommentPage, error) {
	f.commentAID, f.sortMode = aid, sortMode
	return bili.CommentPage{
		Items:      []bili.Comment{{RPID: 7, MID: 9, Author: "a", Content: "c", PreviewReplies: []bili.Comment{{RPID: 8}}}},
		NextOffset: "next", HasMore: true, Total: 1,
	}, nil
}
func (f *fake) QRPoll(context.Context, string) (bili.QRPollResult, error) {
	return bili.QRPollResult{Status: f.poll}, nil
}

func TestStreamOrdersCandidates(t *testing.T) {
	dash := func(url string, id int) *bili.DASHStream {
		return &bili.DASHStream{Video: bili.DASHMedia{ID: id, URLs: []string{url}}, Audio: &bili.DASHMedia{URLs: []string{url + ".a"}}}
	}
	f := &fake{loggedIn: true, info: bili.PlayerInfo{LastPlayTime: 42 * time.Second}, playback: bili.Playback{
		Quality: 80, AcceptQualities: []bili.QualityOption{{QN: 80, Label: "1080P"}, {QN: 112, Label: "1080P+", NeedVIP: true}},
		DASH: dash("hevc", 80), FallbackDASH: []*bili.DASHStream{dash("avc", 80), {}},
		DurlURL: "mp4", DurlBackupURLs: []string{"mp4b"}, Duration: time.Minute,
	}}
	s, err := newProvider(f).Stream(context.Background(), "BV1", "100", 0)
	if err != nil {
		t.Fatal(err)
	}
	var urls []string
	for _, c := range s.Candidates {
		urls = append(urls, c.URL)
	}
	want := []string{"hevc", "avc", "mp4", "mp4b"}
	if len(urls) != len(want) {
		t.Fatalf("candidates %v, want %v", urls, want)
	}
	for i := range want {
		if urls[i] != want[i] {
			t.Fatalf("candidates %v, want %v", urls, want)
		}
	}
	if s.Candidates[0].Options.DASH == nil || s.Candidates[0].Options.DASH.Audio == nil || s.Candidates[0].Options.DASH.Duration != time.Minute {
		t.Errorf("DASH source not carried: %+v", s.Candidates[0].Options.DASH)
	}
	if s.Candidates[2].Options.DASH != nil {
		t.Error("single-file fallback should not be DASH")
	}
	if s.Quality.Name != "1080P" && s.Quality.Name != bili.QualityLabel(80) {
		t.Errorf("quality name %q", s.Quality.Name)
	}
	if len(s.Qualities) != 2 || !s.Qualities[1].NeedsVIP {
		t.Errorf("qualities %+v", s.Qualities)
	}
	if s.Resume != 42*time.Second {
		t.Errorf("resume %v", s.Resume)
	}
}

func TestDanmakuSegmentCountsFromOneUpstream(t *testing.T) {
	f := &fake{}
	ds, err := newProvider(f).DanmakuSegment(context.Background(), "100", 0)
	if err != nil || len(ds) != 1 || ds[0].Text != "hi" {
		t.Fatalf("got %v %v", ds, err)
	}
	if f.segIndex != 1 {
		t.Errorf("asked for segment %d, want 1", f.segIndex)
	}
}

func TestCommentsResolveAidOnce(t *testing.T) {
	f := &fake{detail: bili.VideoDetail{Video: bili.Video{AID: 55, BVID: "BV1"}}}
	p := newProvider(f)
	for range 2 {
		cp, err := p.Comments(context.Background(), vod.Target{VideoID: "BV1"}, "", true)
		if err != nil {
			t.Fatal(err)
		}
		if cp.Next != "next" || len(cp.Comments) != 1 || cp.Comments[0].ID != "7" || len(cp.Comments[0].Replies) != 1 {
			t.Fatalf("page %+v", cp)
		}
	}
	if f.commentAID != 55 || f.sortMode != 2 {
		t.Errorf("aid %d sort %d", f.commentAID, f.sortMode)
	}
	if f.details != 1 {
		t.Errorf("read detail %d times, want once", f.details)
	}
}

func TestLoginOnlyFeeds(t *testing.T) {
	p := newProvider(&fake{})
	for _, id := range []string{feedDynamic, feedWatchLater, feedHistory, feedFavorites, feedLiked} {
		if _, err := p.Feed(context.Background(), id, ""); !errors.Is(err, vod.ErrLoginRequired) {
			t.Errorf("%s: %v", id, err)
		}
	}
}

func TestPollQR(t *testing.T) {
	cases := map[bili.QRStatus]vod.QRState{bili.QRWaiting: vod.QRWaiting, bili.QRScanned: vod.QRScanned, bili.QRExpired: vod.QRExpired, bili.QRSuccess: vod.QRConfirmed}
	for in, want := range cases {
		got, err := newProvider(&fake{poll: in}).PollQR(context.Background(), "k")
		if err != nil || got != want {
			t.Errorf("%v: got %v %v, want %v", in, got, err, want)
		}
	}
}

func TestDetailParts(t *testing.T) {
	f := &fake{detail: bili.VideoDetail{Video: bili.Video{AID: 1, BVID: "BV1", CID: 3, Title: "t"}, Pages: []bili.Page{{CID: 3, Index: 1}, {CID: 4, Index: 2, Part: "二"}}}}
	d, err := newProvider(f).Detail(context.Background(), "BV1")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Parts) != 2 || d.Parts[0].ID != "3" || d.Parts[0].Title != "P1" || d.Parts[1].Title != "二" {
		t.Errorf("parts %+v", d.Parts)
	}
}

// TestRealClientFits fails to compile, not to run, when bili changes a
// method the adapter uses.
var _ client = (*bili.Client)(nil)

func season() bili.PGCSeason {
	return bili.PGCSeason{SeasonID: 33, Title: "番", Episodes: []bili.PGCEpisode{
		{EPID: 101, AID: 1001, CID: 2001, BVID: "BVep1", Title: "1"},
		{EPID: 102, AID: 1002, CID: 2002, BVID: "BVep2", Title: "2", LongTitle: "第二话"},
	}}
}

func TestSeasonPlaysEpisodes(t *testing.T) {
	f := &fake{season: season()}
	p := newProvider(f)
	d, err := p.Detail(context.Background(), "ss33")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Parts) != 2 || d.Parts[1].ID != "ep102:2002" || d.Parts[0].Title != "1" || d.Parts[1].Title != "第二话" {
		t.Fatalf("parts %+v", d.Parts)
	}
	s, err := p.Stream(context.Background(), "ss33", d.Parts[1].ID, 0)
	if err != nil || len(s.Candidates) != 1 {
		t.Fatalf("stream %+v %v", s, err)
	}
	if f.pgcEP != 102 || f.pgcCID != 2002 {
		t.Errorf("played ep %d cid %d", f.pgcEP, f.pgcCID)
	}
}

func TestInteractionsTargetTheEpisode(t *testing.T) {
	f := &fake{loggedIn: true, season: season()}
	p := newProvider(f)
	target := vod.Target{VideoID: "ss33", PartID: "ep102:2002"}
	if err := p.Like(context.Background(), target, true); err != nil || f.liked != "BVep2" {
		t.Errorf("liked %q %v", f.liked, err)
	}
	if err := p.SetFolders(context.Background(), target, []string{"7"}, nil); err != nil || f.commentAID != 1002 || len(f.favAdd) != 1 || f.favAdd[0] != 7 {
		t.Errorf("favorited aid %d add %v %v", f.commentAID, f.favAdd, err)
	}
	if err := p.Coin(context.Background(), target, 3, true); err == nil {
		t.Error("3 coins should be refused")
	}
}

func TestInteractionsNeedLogin(t *testing.T) {
	p := newProvider(&fake{})
	if err := p.Like(context.Background(), vod.Target{VideoID: "BV1"}, true); !errors.Is(err, vod.ErrLoginRequired) {
		t.Errorf("like signed out: %v", err)
	}
}

func TestPartIDs(t *testing.T) {
	for in, want := range map[string][2]int64{"25954616": {0, 25954616}, "ep67890:25954616": {67890, 25954616}} {
		ep, cid, err := part(in)
		if err != nil || ep != want[0] || cid != want[1] {
			t.Errorf("%q: %d %d %v", in, ep, cid, err)
		}
	}
	for _, bad := range []string{"", "ep1", "epx:2", "0", "abc"} {
		if _, _, err := part(bad); err == nil {
			t.Errorf("%q should not parse", bad)
		}
	}
}

func TestResolve(t *testing.T) {
	p := newProvider(&fake{})
	for in, want := range map[string]string{
		"BV1aVkxzmEEW": "BV1aVkxzmEEW",
		"https://www.bilibili.com/video/BV1aVkxzmEEW/?spm_id_from=x": "BV1aVkxzmEEW",
		"ss47836": "ss47836",
		"https://www.bilibili.com/bangumi/play/ss47836": "ss47836",
	} {
		if got, ok := p.Resolve(in); !ok || got != want {
			t.Errorf("%q: %q %v, want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"英雄联盟", "class", "BV1short"} {
		if got, ok := p.Resolve(in); ok {
			t.Errorf("%q resolved to %q", in, got)
		}
	}
}

// library stands in for the account's lists.
type library struct {
	fake
	folders []bili.FavFolder
	res     map[int64][][]bili.Video // folder → its pages
	hist    bili.HistoryCursor
	removed int64
}

func (l *library) FavFolders(context.Context, int64) ([]bili.FavFolder, error) { return l.folders, nil }
func (l *library) FavResources(_ context.Context, id int64, n int) ([]bili.Video, bool, error) {
	pages := l.res[id]
	if n > len(pages) {
		return nil, false, nil
	}
	return pages[n-1], n < len(pages), nil
}
func (l *library) History(_ context.Context, c bili.HistoryCursor) (bili.HistoryPage, error) {
	l.hist = c
	return bili.HistoryPage{
		Items:   []bili.HistoryItem{{Video: bili.Video{BVID: "BV1", Title: "a", Duration: time.Minute}, Progress: 30 * time.Second}, {Video: bili.Video{Title: "番"}, SeasonID: 9, Progress: -time.Second}},
		Next:    bili.HistoryCursor{Max: 5, ViewAt: 6, Business: "archive"},
		HasMore: true,
	}, nil
}

func TestFavoritesWalkFolders(t *testing.T) {
	l := &library{fake: fake{loggedIn: true},
		folders: []bili.FavFolder{{ID: 1, Title: "默认", Count: 3}, {ID: 2, Title: "空", Count: 0}, {ID: 3, Title: "失效", Count: 1}, {ID: 4, Title: "学习", Count: 1}},
		res:     map[int64][][]bili.Video{1: {{{BVID: "BVa"}, {BVID: "BVb"}}, {{BVID: "BVc"}}}, 4: {{{BVID: "BVd"}}}},
	}
	p := newProvider(l)
	var got []string
	cursor := ""
	for i := 0; i < 10; i++ {
		pg, err := p.Feed(context.Background(), feedFavorites, cursor)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range pg.Videos {
			got = append(got, v.ID+"/"+v.Reason)
		}
		if cursor = pg.Next; cursor == "" {
			break
		}
	}
	want := []string{"BVa/默认", "BVb/默认", "BVc/默认", "BVd/学习"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestHistory(t *testing.T) {
	l := &library{fake: fake{loggedIn: true}}
	p := newProvider(l)
	pg, err := p.Feed(context.Background(), feedHistory, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(pg.Videos) != 2 || pg.Videos[0].ID != "BV1" || pg.Videos[0].Reason != "看到 0:30" || pg.Videos[1].ID != seasonVideoID(9) || pg.Videos[1].Reason != "已看完" {
		t.Fatalf("page %+v", pg.Videos)
	}
	if _, err := p.Feed(context.Background(), feedHistory, pg.Next); err != nil {
		t.Fatal(err)
	}
	if l.hist != (bili.HistoryCursor{Max: 5, ViewAt: 6, Business: "archive"}) {
		t.Fatalf("cursor %+v from %q", l.hist, pg.Next)
	}
	if pg.Videos[0].Progress != 30*time.Second || pg.Videos[1].Progress >= 0 {
		t.Errorf("progress %v %v", pg.Videos[0].Progress, pg.Videos[1].Progress)
	}
}

func (l *library) FavShelf(context.Context) ([]bili.FavFolder, error) { return l.folders, nil }
func (l *library) RemoveWatchLater(_ context.Context, aid int64) error {
	l.removed = aid
	return nil
}

// 收藏's shelf lists the folders with their covers, and a folder opens
// its own videos a page at a time.
func TestFolderShelf(t *testing.T) {
	l := &library{fake: fake{loggedIn: true},
		folders: []bili.FavFolder{{ID: 1, Title: "默认", Count: 3, Cover: "https://c/1.jpg", Private: true}},
		res:     map[int64][][]bili.Video{1: {{{BVID: "BVa", AID: 7}}, {{BVID: "BVb"}}}},
	}
	p := newProvider(l)
	fs, err := p.FeedFolders(context.Background(), feedFavorites)
	if err != nil || len(fs) != 1 || fs[0].ID != "1" || fs[0].Cover != "https://c/1.jpg" || !fs[0].Private || fs[0].Count != 3 {
		t.Fatalf("folders %+v %v", fs, err)
	}
	pg, err := p.FolderVideos(context.Background(), feedFavorites, "1", "")
	if err != nil || len(pg.Videos) != 1 || pg.Videos[0].ID != "BVa" || pg.Next != "2" {
		t.Fatalf("first %+v %v", pg, err)
	}
	pg, err = p.FolderVideos(context.Background(), feedFavorites, "1", pg.Next)
	if err != nil || len(pg.Videos) != 1 || pg.Videos[0].ID != "BVb" || pg.Next != "" {
		t.Fatalf("second %+v %v", pg, err)
	}
	if err := p.Remove(context.Background(), feedWatchLater, "BVa"); err != nil || l.removed != 7 {
		t.Fatalf("remove: %v, aid %d", err, l.removed)
	}
	if err := p.Remove(context.Background(), feedHistory, "BVa"); err == nil {
		t.Fatal("removed from 历史")
	}
}

// A comment's emotes, as [doge], come with their pictures, and its
// pictures as both thumbnail and the one to look at.
func TestCommentEmotes(t *testing.T) {
	c := comment(bili.Comment{RPID: 1, Content: "[doge]好[doge]", Segments: []bili.CommentSegment{
		{Kind: bili.SegmentEmote, Text: "[doge]", URL: "https://i0/doge.png"}, {Kind: bili.SegmentText, Text: "好"}, {Kind: bili.SegmentSearch, Text: "好"},
	}, Pictures: []bili.CommentPicture{{URL: "https://i0/p.jpg"}}})
	if len(c.Emotes) != 1 || c.Emotes["[doge]"] != "https://i0/doge.png" {
		t.Errorf("emotes %v", c.Emotes)
	}
	if len(c.Searches) != 1 || c.Searches[0].Query != "好" {
		t.Errorf("searches %v", c.Searches)
	}
	if len(c.Pictures) != 1 || c.Pictures[0].Large() != "https://i0/p.jpg" {
		t.Errorf("pictures %v", c.Pictures)
	}
}

func (f *fake) HotSearch(context.Context) ([]bili.HotWord, error) {
	return []bili.HotWord{{Keyword: "kw", ShowName: "展示"}}, nil
}

func TestHotSearch(t *testing.T) {
	hs, err := newProvider(&fake{}).HotSearch(context.Background())
	if err != nil || len(hs) != 1 || hs[0] != (vod.HotWord{Word: "kw"}) {
		t.Fatalf("HotSearch = %+v, %v", hs, err)
	}
}

// space is a fake uploader's space: its videos in the order asked, and the
// one pinned.
type space struct {
	*fake
	orders []string
	top    string
}

func (f *space) SpaceVideos(_ context.Context, mid int64, page int, order, _ string) ([]bili.Video, bool, bool, error) {
	f.orders = append(f.orders, order)
	if page > 1 {
		return []bili.Video{{BVID: "BV3"}}, false, false, nil
	}
	return []bili.Video{{BVID: "BV1", Stat: bili.Stat{View: 10}}, {BVID: "BV2", Stat: bili.Stat{View: 20}}}, true, false, nil
}

func (f *space) SpaceTop(context.Context, int64) (bili.Video, error) {
	if f.top == "" {
		return bili.Video{}, errors.New("none pinned")
	}
	return bili.Video{BVID: f.top}, nil
}

// An uploader's newest videos have the one pinned first and marked, with
// the list's counts; the most played are asked by plays and pin none.
func TestAuthorVideosPinnedAndHot(t *testing.T) {
	ids := func(vs []vod.Video) (s []string) {
		for _, v := range vs {
			id := v.ID
			if v.Pinned {
				id += "*"
			}
			s = append(s, id)
		}
		return s
	}
	f := &space{fake: &fake{}, top: "BV2"}
	p := newProvider(f)
	pg, err := p.AuthorVideos(context.Background(), "9", "")
	if got := strings.Join(ids(pg.Videos), ","); err != nil || got != "BV2*,BV1" || pg.Videos[0].Views != 20 {
		t.Fatalf("newest = %s (%+v) err=%v", got, pg.Videos, err)
	}
	f.top = "BV9" // older than the page: put before it
	pg, _ = p.AuthorVideos(context.Background(), "9", "")
	if got := strings.Join(ids(pg.Videos), ","); got != "BV9*,BV1,BV2" {
		t.Fatalf("pinned off the page: %s", got)
	}
	f.top = ""
	pg, _ = p.AuthorVideos(context.Background(), "9", "")
	if got := strings.Join(ids(pg.Videos), ","); got != "BV1,BV2" {
		t.Fatalf("none pinned: %s", got)
	}
	f.top, f.orders = "BV2", nil
	pg, _ = p.AuthorHotVideos(context.Background(), "9", "")
	if got := strings.Join(ids(pg.Videos), ","); got != "BV1,BV2" || f.orders[0] != "click" {
		t.Fatalf("hot = %s by %v", got, f.orders)
	}
}

// A reply to a reply carries the reply it answers.
func TestCommentParentID(t *testing.T) {
	if got := comment(bili.Comment{RPID: 3, ParentRPID: 2}).ParentID; got != "2" {
		t.Errorf("to a reply: parent %q", got)
	}
	if got := comment(bili.Comment{RPID: 3}).ParentID; got != "" {
		t.Errorf("to the comment: parent %q", got)
	}
}

// searcher is a fake whose search finds a video, a season and two users,
// one of them on air; it notes the filter it was asked with.
type searcher struct {
	*fake
	order    string
	duration int
}

func (f *searcher) SearchBy(_ context.Context, _ string, page int, order string, duration int) ([]bili.Video, bool, error) {
	f.order, f.duration = order, duration
	return []bili.Video{{BVID: "BV1", Title: "视频"}}, page < 2, nil
}

func (*searcher) SearchPGC(context.Context, string, int) ([]bili.PGCSeason, bool, error) {
	return []bili.PGCSeason{{SeasonID: 47, Title: "番剧"}}, false, nil
}

func (*searcher) SearchUsers(_ context.Context, _ string, page int) ([]bili.SearchUser, bool, error) {
	return []bili.SearchUser{{MID: 9, Name: "UP", Fans: 100, LiveRoom: 21452505}, {MID: 8, Name: "UP2"}}, page < 3, nil
}

func TestSearchApart(t *testing.T) {
	f := &searcher{fake: &fake{}}
	p := newProvider(f)
	ctx := context.Background()
	all, _ := p.Search(ctx, "k", "")
	vs, _ := p.SearchVideos(ctx, "k", "")
	ss, _ := p.SearchSeasons(ctx, "k", "")
	if len(all.Videos) != 2 || all.Videos[0].ID != ss.Videos[0].ID || len(vs.Videos) != 1 || vs.Videos[0].ID != "BV1" || len(ss.Videos) != 1 || ss.Next != "" {
		t.Fatalf("Search %+v, SearchVideos %+v, SearchSeasons %+v", all.Videos, vs.Videos, ss)
	}
	us, err := p.SearchUsers(ctx, "k", "")
	want := []vod.User{
		{Author: vod.Author{ID: "9", Name: "UP"}, Followers: 100, LiveRoom: "21452505"},
		{Author: vod.Author{ID: "8", Name: "UP2"}},
	}
	if err != nil || fmt.Sprint(us.Users) != fmt.Sprint(want) || us.Next == "" {
		t.Fatalf("SearchUsers = %+v, %v", us, err)
	}
	if _, err := p.SearchFiltered(ctx, "k", vod.SearchFilter{Sort: "pubdate", Duration: "4"}, ""); err != nil || f.order != "pubdate" || f.duration != 4 {
		t.Fatalf("SearchFiltered asked order %q duration %d, %v", f.order, f.duration, err)
	}
	if p.SearchSorts()[0].ID != "" || p.SearchDurations()[0].ID != "" {
		t.Error("the first option is not the default")
	}
}

func (*searcher) SearchAll(context.Context, string) ([]bili.SearchTop, error) {
	return []bili.SearchTop{
		{User: &bili.TopUser{SearchUser: bili.SearchUser{MID: 9, Name: "UP", LiveRoom: 7}, Note: "知名UP主", Videos: []bili.Video{{BVID: "BV7"}}}},
		{Season: &bili.TopSeason{PGCSeason: bili.PGCSeason{SeasonID: 47, Title: "洛基", SeasonType: "电视剧"}, Styles: "科幻", PubText: "敬请期待", Raters: 5}},
		{Room: &bili.LiveRoom{RoomID: 3, Title: "在播", Online: 99}},
	}, nil
}

// 综合's cards keep their order and what their cards say; a season opens
// as one, a room as a room.
func TestSearchTop(t *testing.T) {
	tops, err := newProvider(&searcher{fake: &fake{}}).SearchTop(context.Background(), "k")
	if err != nil || len(tops) != 3 {
		t.Fatalf("SearchTop = %+v, %v", tops, err)
	}
	u, s, r := tops[0].User, tops[1].Season, tops[2].Room
	if u == nil || u.ID != "9" || u.LiveRoom != "7" || u.Note != "知名UP主" || len(u.Videos) != 1 || u.Videos[0].ID != "BV7" {
		t.Errorf("user = %+v", u)
	}
	if s == nil || s.ID != seasonVideoID(47) || s.Kind != "电视剧" || s.Aired != "敬请期待" || s.Raters != 5 {
		t.Errorf("season = %+v", s)
	}
	if r == nil || r.LiveRoom != "3" || r.Views != 99 {
		t.Errorf("room = %+v", r)
	}
}
