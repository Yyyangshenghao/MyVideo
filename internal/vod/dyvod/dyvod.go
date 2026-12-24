// Package dyvod adapts package dy, copied from MyDouyin, to vod. It is the
// only package that imports dy: when dy is copied again from MyDouyin, what
// no longer compiles is here.
//
// Signing in and writing go through a WebKit page of Douyin's own (see
// auth.go), which the app gives with UsePage. Signed out, Douyin refuses
// search, an author's posts and a video read by ID.
package dyvod

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"myvideo/internal/dy"
	"myvideo/internal/media"
	"myvideo/internal/vod"
	"myvideo/internal/webpage"
)

// client is what the adapter uses of *dy.Client, so that tests can stand
// in for it.
type client interface {
	Feed() ([]dy.Video, error)
	Picks(tab int) dy.Pager[dy.Video]
	Search(keyword string) dy.Pager[dy.Video]
	HotSearch() ([]dy.Hot, error)
	Suggest(keyword string) ([]string, error)
	Related(videoID string) dy.Pager[dy.Video]
	MixVideos(mixID string) dy.Pager[dy.Video]
	Video(id string) (dy.Video, error)
	Comments(videoID string) dy.Pager[dy.Comment]
	Replies(videoID, commentID string) dy.Pager[dy.Comment]
	Danmaku(videoID string, length, from, to time.Duration) ([]dy.Danmaku, error)
	Profile(secUID string) (dy.User, error)
	Posts(secUID string) dy.Pager[dy.Video]
	FollowFeed() dy.Pager[dy.Video]
	History() dy.Pager[dy.Video]
	Collected() dy.Pager[dy.Video]
	Liked(secUID string) dy.Pager[dy.Video]
	MyPosts(secUID string) dy.Pager[dy.Video]
	WatchLater() dy.Pager[dy.Video]
	CollectFolders() ([]dy.CollectFolder, error)
	CollectFolderVideos(id string) dy.Pager[dy.Video]

	SetWeb(w dy.Web)
	CheckLogin(cs []dy.Cookie) (bool, error)
	SaveCookies(cs []dy.Cookie) error
	Logout() error
	Self() (dy.User, error)
	RefreshGuard() error
	SyncCookies()
	KeepReplyPage()

	SetLiked(id string, on bool) error
	SetCommentLiked(videoID, cid string, reply, on bool) error
	SetSaved(id string, awemeType int, on bool) error
	SetFollowed(uid, secUID string, on bool) (int, error)
	PublishComment(req dy.PublishCommentReq) (dy.Comment, error)
	SendDanmaku(id, uid string, at time.Duration, text string) error
	Watched(id, authorUID string, awemeType int) error
}

var _ client = (*dy.Client)(nil)

// Provider is 抖音's videos.
type Provider struct {
	c client

	mu           sync.Mutex
	videos       map[string]dy.Video       // every video a list brought, by ID: Douyin will not read one by ID signed out
	order        []string                  // videos' IDs, oldest first, to forget the oldest
	pagers       map[string]any            // cursor → the dy.Pager that reads the next page
	roomSearches map[string]*roomSearch    // SearchRooms' searches, by keyword
	generals     map[string]*generalSearch // 综合's reads under way, by keyword
	nextID       int
	level        bool              // 音量均衡 (vod.Leveler)
	watched      map[string]bool   // videos told Douyin as watched, once each
	emoji        map[string]string // Douyin's emoji by name, once read (emojis)
	emojiTried   time.Time

	page       *webpage.Page                  // Douyin's own, for the login and writes; nil signed out for good
	livePage   livePage                       // 抖音直播's room page, for danmaku sent to rooms
	signed     bool                           // a login Douyin accepted
	self       *dy.User                       // the account signed in, once read
	loggingIn  bool                           // a login is under way on the page
	oldSession string                         // the session cookie before the login began
	verifying  bool                           // the login asked to verify more than the scan
	watchOnce  sync.Once                      // watchSession, started once
	rechecking bool                           // the page is being asked whether the session holds
	onLost     func()                         // told when Douyin let the session signed in go
	check      func(time.Duration) loginCheck // pageCheck; a test's stand-in
	filter     vod.FeedFilter                 // what 推荐 skips
	shown      *shownVideos                   // what 推荐 leaves out, as shown before
}

var (
	_ vod.Provider     = (*Provider)(nil)
	_ vod.Swiper       = (*Provider)(nil)
	_ vod.SeriesLoader = (*Provider)(nil)
	_ vod.TopSearcher  = (*Provider)(nil)
)

// New is a Provider keeping its device under dir.
func New(dir string) (*Provider, error) {
	tr := &http.Transport{}
	if dt, ok := http.DefaultTransport.(*http.Transport); ok {
		tr = dt.Clone()
	}
	tr.Proxy = nil // like the other sites: Douyin is reached directly
	c, err := dy.NewAt(dir, tr)
	if err != nil {
		return nil, err
	}
	p := newProvider(c)
	p.shown = loadShown(shownPath(dir))
	return p, nil
}

func newProvider(c client) *Provider {
	return &Provider{c: c, videos: map[string]dy.Video{}, pagers: map[string]any{}, watched: map[string]bool{}, shown: loadShown(""), filter: vod.DefaultFeedFilter}
}

func (*Provider) ID() string   { return "douyin" }
func (*Provider) Name() string { return "抖音" }
func (*Provider) Swipe()       {}

const (
	feedRecommend = "recommend"
	feedFollowing = "following"
	feedHistory   = "history"
	feedSaved     = "saved"
	feedLiked     = "liked"
	feedPosts     = "posts"
	feedLater     = "later"
	feedPicks     = "picks:" // + the 精选 tab's ID
	keepVideos    = 3000
	keepPagers    = 64
	danmakuWindow = 32 * time.Second // what Douyin's page asks at a time
)

// picksTabs are the 精选 tabs the browser lists, of dy.Tabs.
var picksTabs = []string{"全部", "游戏", "二次元", "影视", "知识", "美食", "生活vlog"}

// Feeds are the same every time; the browser asks each frame, so they are
// made once. Clipped, a caller appending makes a copy of its own.
func (*Provider) Feeds() []vod.Feed { f := allFeeds(); return f[:len(f):len(f)] }

var allFeeds = sync.OnceValue(func() []vod.Feed {
	// In groups, as the browser shows them two levels deep: 视频, 精选,
	// then 直播 of the live side, and 我的 last.
	const video, picks, mine = "视频", "精选", "我的"
	// 我的 is as the app's: upright covers, 作品 first.
	feeds := []vod.Feed{{ID: feedRecommend, Name: "推荐", Swipe: true, Group: video}, {ID: feedFollowing, Name: "关注", NeedsLogin: true, Group: video},
		{ID: feedPosts, Name: "作品", NeedsLogin: true, Group: mine, Portrait: true},
		{ID: feedLiked, Name: "喜欢", NeedsLogin: true, Group: mine, Portrait: true},
		{ID: feedSaved, Name: "收藏", NeedsLogin: true, Group: mine, Portrait: true, Folders: vod.FoldersToo},
		{ID: feedHistory, Name: "历史", NeedsLogin: true, Group: mine, Portrait: true},
		{ID: feedLater, Name: "稍后再看", NeedsLogin: true, Group: mine, Portrait: true}}
	for _, name := range picksTabs {
		for _, t := range dy.Tabs {
			if t.Name != name {
				continue
			}
			feeds = append(feeds, vod.Feed{ID: feedPicks + strconv.Itoa(t.ID), Name: name, Group: picks})
		}
	}
	return feeds
})

func (p *Provider) Feed(ctx context.Context, feedID, cursor string) (vod.Page, error) {
	if feedID == feedRecommend {
		// The recommend feed has no cursor: each call is the next page.
		vs, err := p.c.Feed()
		if err != nil {
			return vod.Page{}, p.wrap(err)
		}
		p.mu.Lock()
		f := p.filter
		p.mu.Unlock()
		out := p.notShown(p.keepFiltered(vs, f))
		next := ""
		if len(vs) > 0 {
			next = "more"
		}
		return vod.Page{Videos: out, Next: next}, nil
	}
	if feedID == feedFollowing {
		if _, err := p.signedIn(); err != nil {
			return vod.Page{}, err
		}
		return p.videoPage(cursor, p.c.FollowFeed)
	}
	switch feedID {
	case feedHistory, feedSaved, feedLater:
		if _, err := p.signedIn(); err != nil {
			return vod.Page{}, err
		}
		switch feedID {
		case feedHistory:
			return p.videoPage(cursor, p.c.History)
		case feedLater:
			return p.videoPage(cursor, p.c.WatchLater)
		}
		return p.videoPage(cursor, p.c.Collected)
	case feedLiked, feedPosts:
		me, err := p.signedIn()
		if err != nil {
			return vod.Page{}, err
		}
		if me.ID == "" && cursor == "" { // the profile not read yet
			if !p.loadSelf() {
				return vod.Page{}, errors.New("读取抖音账号资料失败，请稍后刷新")
			}
			me, _ = p.signedIn()
		}
		if feedID == feedPosts {
			return p.videoPage(cursor, func() dy.Pager[dy.Video] { return p.c.MyPosts(me.ID) })
		}
		return p.videoPage(cursor, func() dy.Pager[dy.Video] { return p.c.Liked(me.ID) })
	}
	if tab, ok := strings.CutPrefix(feedID, feedPicks); ok {
		id, err := strconv.Atoi(tab)
		if err != nil {
			return vod.Page{}, fmt.Errorf("dyvod: bad feed %q", feedID)
		}
		return p.videoPage(cursor, func() dy.Pager[dy.Video] { return p.c.Picks(id) })
	}
	return vod.Page{}, fmt.Errorf("dyvod: no feed %q", feedID)
}

var _ vod.FolderBrowser = (*Provider)(nil)

// FeedFolders lists the account's collect folders (收藏夹), for 收藏.
func (p *Provider) FeedFolders(ctx context.Context, feedID string) ([]vod.Folder, error) {
	if feedID != feedSaved {
		return nil, fmt.Errorf("dyvod: no folders in %q", feedID)
	}
	if _, err := p.signedIn(); err != nil {
		return nil, err
	}
	fs, err := p.c.CollectFolders()
	if err != nil {
		return nil, p.wrap(err)
	}
	out := make([]vod.Folder, 0, len(fs))
	for _, f := range fs {
		var cover string
		if len(f.Cover.URLs) > 0 {
			cover = f.Cover.URLs[0]
		}
		out = append(out, vod.Folder{ID: f.ID, Title: f.Name, Count: -1, Cover: cover})
	}
	return out, nil
}

// FolderVideos reads a page of the collect folder folderID.
func (p *Provider) FolderVideos(ctx context.Context, feedID, folderID, cursor string) (vod.Page, error) {
	if feedID != feedSaved {
		return vod.Page{}, fmt.Errorf("dyvod: no folders in %q", feedID)
	}
	if _, err := p.signedIn(); err != nil {
		return vod.Page{}, err
	}
	return p.videoPage(cursor, func() dy.Pager[dy.Video] { return p.c.CollectFolderVideos(folderID) })
}

// Search is the videos of Douyin's 综合 where the client reads it: their
// first page comes of the read SearchTop's cards come of.
func (p *Provider) Search(ctx context.Context, keyword, cursor string) (vod.Page, error) {
	if _, ok := p.c.(generalSearcher); ok {
		if cursor == "" {
			g := p.general(keyword, func(g *generalSearch) bool { return !g.videosTaken }, func(g *generalSearch) { g.videosTaken = true })
			return g.wait(ctx, func() (vod.Page, error) { return g.first, g.err })
		}
		pg, err := p.videoPage(cursor, nil)
		return pg, verify(err, dy.GeneralVerifyPath(keyword))
	}
	pg, err := p.videoPage(cursor, func() dy.Pager[dy.Video] { return p.c.Search(keyword) })
	return pg, verify(err, dy.SearchVerifyPath(keyword))
}

// verify tells Douyin's holding a read back for its check as
// vod.VerifyRequired, whose key is the path the page asks once it passed.
func verify(err error, path string) error {
	if errors.Is(err, dy.ErrVerify) {
		return &vod.VerifyRequired{Key: path}
	}
	return err
}

func (p *Provider) Related(ctx context.Context, videoID string) ([]vod.Video, error) {
	vs, err := p.c.Related(videoID)()
	return p.keep(vs), p.wrap(err)
}

func (p *Provider) AuthorVideos(ctx context.Context, authorID, cursor string) (vod.Page, error) {
	pg, err := p.videoPage(cursor, func() dy.Pager[dy.Video] { return p.c.Posts(authorID) })
	if _, signedOut := p.signedIn(); err != nil && signedOut != nil && !errors.Is(err, vod.ErrLoginRequired) {
		err = fmt.Errorf("抖音未登录时常常不给作者的作品列表：%w", err)
	}
	return pg, err
}

// videoPage reads the next page of the Pager cursor names, or of a new one
// start makes when cursor is "".
func (p *Provider) videoPage(cursor string, start func() dy.Pager[dy.Video]) (vod.Page, error) {
	vs, next, err := nextPage(p, cursor, start)
	if err != nil {
		return vod.Page{}, p.wrap(err)
	}
	return vod.Page{Videos: p.keep(vs), Next: next}, nil
}

// nextPage reads a page of the Pager cursor names, or of start's when
// cursor is "", and names the Pager by a new cursor for the page after.
func nextPage[T any](p *Provider, cursor string, start func() dy.Pager[T]) ([]T, string, error) {
	var pg dy.Pager[T]
	if cursor == "" {
		pg = start()
	} else {
		p.mu.Lock()
		x, ok := p.pagers[cursor]
		delete(p.pagers, cursor)
		p.mu.Unlock()
		if pg, ok = x.(dy.Pager[T]); !ok {
			return nil, "", errors.New("列表已过期，请刷新")
		}
	}
	items, err := pg()
	if err != nil {
		if cursor != "" { // the same page may be asked again, as after a verification
			p.mu.Lock()
			p.pagers[cursor] = pg
			p.mu.Unlock()
		}
		return nil, "", err
	}
	if len(items) == 0 {
		return nil, "", nil // an empty page is the end
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.nextID++
	next := "p" + strconv.Itoa(p.nextID)
	p.pagers[next] = pg
	if old := "p" + strconv.Itoa(p.nextID-keepPagers); p.pagers[old] != nil {
		delete(p.pagers, old) // a list nobody read on
	}
	return items, next, nil
}

var (
	_ vod.FeedFilterer = (*Provider)(nil)
	_ vod.Leveler      = (*Provider)(nil)
)

// SetLoudnessNorm says whether the streams opened from now level their
// loudness (音量均衡).
func (p *Provider) SetLoudnessNorm(on bool) {
	p.mu.Lock()
	p.level = on
	p.mu.Unlock()
}

func (p *Provider) leveling() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.level
}

// SetFeedFilter says what 推荐 skips of what it brings.
func (p *Provider) SetFeedFilter(f vod.FeedFilter) {
	p.mu.Lock()
	p.filter = f
	p.mu.Unlock()
}

// keep remembers the videos that play, and the 图文 posts, and lists them
// as vod sees them; live rooms and ads are left out.
func (p *Provider) keep(vs []dy.Video) []vod.Video { return p.keepFiltered(vs, vod.DefaultFeedFilter) }

// keepFiltered is keep, skipping what f says: ads kept are kept as
// videos; rooms on air kept are videos with LiveRoom set that only the
// live site plays.
func (p *Provider) keepFiltered(vs []dy.Video, f vod.FeedFilter) []vod.Video {
	out := make([]vod.Video, 0, len(vs))
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, v := range vs {
		if l := v.Live; l != nil {
			if !f.Live && !(f.Ads && v.Ad) && l.WebRID != "" && !l.Ended {
				out = append(out, liveVideo(v))
			}
			continue
		}
		if v.ID == "" || f.Ads && v.Ad || f.Albums && v.IsAlbum() || v.PlayURL == "" && !v.IsAlbum() {
			continue
		}
		if _, ok := p.videos[v.ID]; !ok {
			p.order = append(p.order, v.ID)
		}
		p.videos[v.ID] = v
		out = append(out, video(v))
	}
	for len(p.order) > keepVideos {
		delete(p.videos, p.order[0])
		p.order = p.order[1:]
	}
	return out
}

// get is the video with id: as a list brought it, or read by its ID.
func (p *Provider) get(id string) (dy.Video, error) {
	p.mu.Lock()
	v, ok := p.videos[id]
	p.mu.Unlock()
	if ok {
		return v, nil
	}
	v, err := p.c.Video(id)
	if err != nil {
		return v, p.wrap(err)
	}
	p.keep([]dy.Video{v})
	return v, nil
}

func video(v dy.Video) vod.Video {
	return vod.Video{
		ID:        v.ID,
		Title:     title(v.Desc),
		Cover:     v.Cover,
		Poster:    v.Poster,
		Duration:  v.Duration,
		Published: v.Created,
		Author:    vod.Author{ID: v.AuthorID, Name: v.Author, Avatar: v.Avatar},
		Reason:    likes(v.Likes),
		Likes:     int64(v.Likes),
		Pinned:    v.Pinned,
		Pictures:  albumSize(v),
	}
}

func albumSize(v dy.Video) int {
	if !v.IsAlbum() {
		return 0
	}
	return len(v.Album.Photos)
}

// album is v's pictures and music, if it is a 图文 post; level is 音量均衡.
func album(v dy.Video, level bool) *vod.Album {
	if !v.IsAlbum() {
		return nil
	}
	al := v.Album
	out := &vod.Album{Music: al.MusicURL, MusicTitle: al.MusicTitle, MusicStart: al.MusicStart, MusicEnd: al.MusicEnd, MusicGain: al.MusicGain(),
		MusicOptions: media.StreamOptions{Headers: headers, LoudnessNorm: level}}
	for _, ph := range al.Photos {
		full := ph.URL // WebP, as Douyin's page shows it
		if full == "" {
			full = ph.FallbackURL
		}
		out.Pictures = append(out.Pictures, vod.Picture{Thumb: full, Full: full})
	}
	return out
}

// liveVideo is a room on air as a feed lists it.
func liveVideo(v dy.Video) vod.Video {
	t := strings.TrimSpace(v.Desc)
	if t == "" {
		t = v.Author + "的直播"
	}
	reason := "直播中"
	if v.Live.Viewers != "" {
		reason = v.Live.Viewers + "人在看"
	}
	return vod.Video{ID: v.ID, Title: t, Cover: v.Cover, Author: vod.Author{ID: v.AuthorID, Name: v.Author, Avatar: v.Avatar},
		Reason: reason, LiveRoom: v.Live.WebRID, LiveStreams: liveStreams(v.Live)}
}

// liveHeaders are what Douyin's live CDN wants.
var liveHeaders = map[string]string{
	"Referer":    "https://live.douyin.com/",
	"User-Agent": "Mozilla/5.0",
}

// liveStreams are a room's qualities as the feed brought them, each's FLV
// first, as MyDouyin plays them: nearer the live edge, and quicker to show
// (from the CDN's cached keyframe); then its HLS, then the backups.
func liveStreams(l *dy.Live) []vod.LiveStream {
	var out []vod.LiveStream
	for _, st := range l.Streams {
		var urls []string
		for _, u := range []string{st.FLV, st.URL, st.BackupFLV, st.BackupURL} {
			if u != "" && !slices.Contains(urls, u) {
				urls = append(urls, u)
			}
		}
		if st.Name != "" && len(urls) > 0 {
			out = append(out, vod.LiveStream{Name: st.Name, URLs: urls, Headers: liveHeaders})
		}
	}
	return out
}

// title is a description's first line, or 无标题.
func title(desc string) string {
	s, _, _ := strings.Cut(strings.TrimSpace(desc), "\n")
	if s = strings.TrimSpace(s); s == "" {
		return "无标题"
	}
	return s
}

func likes(n int) string {
	switch {
	case n >= 1e8-5e3:
		return strings.TrimSuffix(strconv.FormatFloat(float64(n)/1e8, 'f', 1, 64), ".0") + "亿赞"
	case n >= 10000:
		return strings.TrimSuffix(strconv.FormatFloat(float64(n)/1e4, 'f', 1, 64), ".0") + "万赞"
	}
	return strconv.Itoa(n) + "赞"
}

// wrap tells a refusal for want of login as vod.ErrLoginRequired, and
// has the page asked whether the session signed in is gone (sessionDoubt).
func (p *Provider) wrap(err error) error {
	if errors.Is(err, dy.ErrNeedLogin) {
		p.sessionDoubt()
		return vod.ErrLoginRequired
	}
	return err
}

// A video has one part, named by the video's ID.
func (p *Provider) Detail(ctx context.Context, videoID string) (*vod.Detail, error) {
	v, err := p.get(videoID)
	if err != nil {
		return nil, err
	}
	d := &vod.Detail{
		Video: video(v),
		Desc:  strings.TrimSpace(v.Desc),
		Stats: vod.Stats{Comments: int64(v.Comments), Likes: int64(v.Likes), Favorites: int64(v.Collects), Shares: int64(v.Shares)},
		Parts: []vod.Part{{ID: v.ID, Title: title(v.Desc), Duration: v.Duration}},
		Album: album(v, p.leveling()),
	}
	for _, m := range v.Mentions {
		if m.Start >= 0 && m.Start < m.End && m.End <= len(v.Desc) {
			d.Links = append(d.Links, vod.Link{Text: v.Desc[m.Start:m.End], AuthorID: m.SecUID})
		}
	}
	d.Series = v.Mix.Name // its videos are a request more: SeriesItems reads them when wanted
	return d, nil
}

// SeriesItems is the collection (合集) the video is of, which Detail leaves
// out: Douyin takes about as long to give it as the video to start.
func (p *Provider) SeriesItems(ctx context.Context, videoID string) ([]vod.Video, error) {
	v, err := p.get(videoID)
	if err != nil || v.Mix.ID == "" {
		return nil, err
	}
	vs, err := p.c.MixVideos(v.Mix.ID)()
	return p.keep(vs), p.wrap(err)
}

// headers are what Douyin's video CDN wants.
var headers = map[string]string{
	"Referer":    "https://www.douyin.com/",
	"User-Agent": "Mozilla/5.0",
}

// Quality 0 is Douyin's own pick (智能); the others count its definitions
// from 1, finest first.
func (p *Provider) Stream(ctx context.Context, videoID, partID string, quality int) (vod.Stream, error) {
	v, err := p.get(videoID)
	if err != nil {
		return vod.Stream{}, err
	}
	if v.IsAlbum() {
		return vod.Stream{}, errors.New("这是图文，没有视频")
	}
	// As MyDouyin's vodOptions: on Windows a progressive AAC MP4 plays its sound apart (#33).
	opts := media.StreamOptions{Headers: headers, Loudness: v.Loudness, LoudnessNorm: p.leveling(), SplitMP4Audio: !v.IsAlbum()}
	s := vod.Stream{Duration: v.Duration, Quality: vod.Quality{Name: "智能"}}
	s.Qualities = append(s.Qualities, s.Quality)
	for i, q := range v.Qualities {
		vq := vod.Quality{ID: i + 1, Name: q.Name}
		s.Qualities = append(s.Qualities, vq)
		if vq.ID == quality && q.URL != "" {
			s.Quality = vq
			s.Candidates = append(s.Candidates, vod.Candidate{URL: q.URL, Options: opts})
		}
	}
	if v.PlayURL != "" && (len(s.Candidates) == 0 || s.Candidates[0].URL != v.PlayURL) {
		s.Candidates = append(s.Candidates, vod.Candidate{URL: v.PlayURL, Options: opts}) // 智能, or what to fall back to
	}
	if len(s.Candidates) == 0 {
		return s, errors.New("这个视频没有可播放的地址")
	}
	return s, nil
}

// ReportProgress tells Douyin, once a video, that the account watched it:
// Douyin keeps no place in a video, but without it the recommend feed
// brings back what was watched here. Signed out, there is no page to write
// through, and nothing is told.
func (p *Provider) ReportProgress(_ context.Context, videoID, _ string, _ time.Duration) error {
	if _, err := p.signedIn(); err != nil {
		return nil
	}
	p.mu.Lock()
	v, ok := p.videos[videoID]
	if !ok || p.watched[videoID] {
		p.mu.Unlock()
		return nil
	}
	p.watched[videoID] = true
	if len(p.watched) > keepVideos {
		clear(p.watched) // a video told twice after this many is harmless
		p.watched[videoID] = true
	}
	p.mu.Unlock()
	return p.wrap(p.c.Watched(v.ID, v.AuthorUID, v.AwemeType))
}

func (*Provider) DanmakuSegmentLength() time.Duration { return danmakuWindow }

func (p *Provider) DanmakuSegment(ctx context.Context, partID string, index int) ([]vod.Danmaku, error) {
	v, err := p.get(partID)
	if err != nil {
		return nil, err
	}
	from := time.Duration(index) * danmakuWindow
	if v.Duration > 0 && from >= v.Duration {
		return nil, nil
	}
	ds, err := p.c.Danmaku(v.ID, v.Duration, from, from+danmakuWindow)
	out := make([]vod.Danmaku, 0, len(ds))
	for _, d := range ds {
		out = append(out, vod.Danmaku{At: d.At, Text: d.Text, Color: 0xFFFFFF, Mode: 1})
	}
	return out, p.wrap(err)
}

// Comments come hottest first only: Douyin's web list has no other order.
func (p *Provider) Comments(ctx context.Context, t vod.Target, cursor string, newest bool) (vod.CommentPage, error) {
	cs, next, err := nextPage(p, cursor, func() dy.Pager[dy.Comment] { return p.c.Comments(t.VideoID) })
	if err != nil {
		return vod.CommentPage{}, verify(p.wrap(err), "/aweme/v1/web/comment/list/?device_platform=webapp&aid=6383&channel=channel_pc_web&aweme_id="+t.VideoID+
			"&cursor=0&count=20&item_type=0&insert_ids=&whale_cut_token=&cut_version=1&rcFT=")
	}
	cp := vod.CommentPage{Comments: p.comments(cs), Next: next}
	p.mu.Lock()
	if v, ok := p.videos[t.VideoID]; ok {
		cp.Total = int64(v.Comments)
	}
	p.mu.Unlock()
	return cp, nil
}

func (p *Provider) Replies(ctx context.Context, t vod.Target, commentID, cursor string) (vod.CommentPage, error) {
	cs, next, err := nextPage(p, cursor, func() dy.Pager[dy.Comment] { return p.c.Replies(t.VideoID, commentID) })
	if err != nil {
		return vod.CommentPage{}, verify(p.wrap(err), dy.RepliesVerifyPath(t.VideoID, commentID))
	}
	return vod.CommentPage{Comments: p.comments(cs), Next: next}, nil
}

// emojiName finds what may name an emoji in a comment, as [捂脸].
var emojiName = regexp.MustCompile(`\[[^\[\]]{1,8}\]`)

// searchPrompter is a client that asks Douyin for the word it suggests
// atop a video's comments.
type searchPrompter interface {
	CommentSearchPrompt(videoID string) (dy.SearchPrompt, error)
}

// CommentSearch is the 大家都在搜 word atop the comments of t: the one the
// video came with, else asked for.
func (p *Provider) CommentSearch(ctx context.Context, t vod.Target) (hint, word string, err error) {
	p.mu.Lock()
	v, ok := p.videos[t.VideoID]
	p.mu.Unlock()
	if ok && v.CommentSearch.Word != "" {
		return v.CommentSearch.Hint, v.CommentSearch.Word, nil
	}
	sp, ok := p.c.(searchPrompter)
	if !ok {
		return "", "", nil
	}
	pr, err := sp.CommentSearchPrompt(t.VideoID)
	if err != nil {
		return "", "", p.wrap(err)
	}
	return pr.Hint, pr.Word, nil
}

// emojiSource is a client that reads Douyin's emoji, the pictures of the
// names comments write them with.
type emojiSource interface {
	Emojis() (map[string]string, error)
}

// emojis are Douyin's emoji by name, read once; nil while they cannot be,
// asked again a minute on.
func (p *Provider) emojis() map[string]string {
	src, ok := p.c.(emojiSource)
	if !ok {
		return nil
	}
	p.mu.Lock()
	if p.emoji != nil || time.Since(p.emojiTried) < time.Minute {
		m := p.emoji
		p.mu.Unlock()
		return m
	}
	p.emojiTried = time.Now()
	p.mu.Unlock()
	m, err := src.Emojis()
	if err != nil || len(m) == 0 {
		return nil
	}
	p.mu.Lock()
	p.emoji = m
	p.mu.Unlock()
	return m
}

// emojisNow are Douyin's emoji if read already, never waiting: one not
// read, nor tried lately, is read on a goroutine of its own, for those
// that come after. A room's chat, polled, must not stand still for it.
func (p *Provider) emojisNow() map[string]string {
	p.mu.Lock()
	m, stale := p.emoji, p.emoji == nil && time.Since(p.emojiTried) >= time.Minute
	p.mu.Unlock()
	if stale {
		go p.emojis()
	}
	return m
}

// comments are cs as vod's, with the pictures of the emoji they name.
func (p *Provider) comments(cs []dy.Comment) []vod.Comment {
	out := comments(cs)
	for i := range out {
		out[i].Emotes = p.emotesIn(out[i].Content)
	}
	return out
}

// emotesIn are the pictures of the emoji text names; nil for none, or
// while Douyin's cannot be read.
func (p *Provider) emotesIn(text string) map[string]string { return emotesWith(text, p.emojis) }

// emotesWith is emotesIn with Douyin's emoji from names, asked for only
// when text names one.
func emotesWith(text string, names func() map[string]string) map[string]string {
	var m, all map[string]string
	for _, name := range emojiName.FindAllString(text, -1) {
		if all == nil {
			if all = names(); all == nil {
				return nil
			}
		}
		if u := all[name]; u != "" {
			if m == nil {
				m = map[string]string{}
			}
			m[name] = u
		}
	}
	return m
}

func comments(cs []dy.Comment) []vod.Comment {
	out := make([]vod.Comment, 0, len(cs))
	for _, c := range cs {
		vc := vod.Comment{
			ID:         c.ID,
			Author:     vod.Author{ID: c.AuthorID, Name: c.Author, Avatar: c.Avatar},
			Content:    c.Text,
			Likes:      int64(c.Likes),
			Liked:      c.Liked,
			ReplyCount: int64(c.Replies),
			Created:    c.Time,
			Location:   c.Place,
			ReplyTo:    c.ReplyTo,
			ParentID:   c.ReplyToReply,
		}
		for _, pic := range c.Pics {
			vc.Pictures = append(vc.Pictures, vod.Picture{Thumb: pic.Thumb, Full: pic.Full()})
		}
		for _, l := range c.Links {
			if l.Start < 0 || l.End > len(c.Text) || l.Start >= l.End {
				continue
			}
			text := c.Text[l.Start:l.End]
			switch l.Kind {
			case dy.CommentSearch:
				vc.Searches = append(vc.Searches, vod.SearchWord{Text: text, Query: l.Target})
			case dy.CommentMention:
				vc.Links = append(vc.Links, vod.Link{Text: text, AuthorID: l.Target})
			case dy.CommentURL:
				vc.Links = append(vc.Links, vod.Link{Text: text, URL: l.Target})
			}
		}
		out = append(out, vc)
	}
	return out
}

func (p *Provider) Profile(ctx context.Context, authorID string) (vod.Profile, error) {
	u, err := p.c.Profile(authorID)
	if err != nil {
		return vod.Profile{}, p.wrap(err)
	}
	live := ""
	if u.Live != nil && u.Live.Live != nil && !u.Live.Live.Ended {
		live = u.Live.Live.WebRID
	}
	return vod.Profile{
		Author:    vod.Author{ID: u.ID, Name: u.Name, Avatar: u.Avatar},
		LiveRoom:  live,
		Sign:      u.Signature,
		Fans:      int64(u.Followers),
		Following: int64(u.Following),
		Likes:     int64(u.Liked),
		Videos:    int64(u.Works),
		Followed:  u.FollowStatus != 0,
	}, nil
}

var (
	_ vod.HotSearcher = (*Provider)(nil)
	_ vod.Suggester   = (*Provider)(nil)
)

// HotSearch is Douyin's 热搜, hottest first.
func (p *Provider) HotSearch(context.Context) ([]vod.HotWord, error) {
	hs, err := p.c.HotSearch()
	if err != nil {
		return nil, p.wrap(err)
	}
	out := make([]vod.HotWord, 0, len(hs))
	for _, h := range hs {
		if h.Word != "" {
			out = append(out, vod.HotWord{Word: h.Word, Heat: int64(h.Value)})
		}
	}
	return out, nil
}

func (p *Provider) Suggest(_ context.Context, prefix string) ([]string, error) {
	ss, err := p.c.Suggest(prefix)
	return ss, p.wrap(err)
}
