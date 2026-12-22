// Package bilivod adapts package bili, copied from MyDouyin, to vod. It is
// the only package that imports bili: when bili is copied again from
// MyDouyin, what no longer compiles is here.
package bilivod

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"myvideo/internal/bili"
	"myvideo/internal/media"
	"myvideo/internal/vod"
)

// client is what the adapter uses of *bili.Client, so that tests can stand
// in for it.
type client interface {
	LoggedIn() bool
	CurrentAccount() bili.Account
	QRGenerate(ctx context.Context) (bili.QRCode, error)
	QRPoll(ctx context.Context, key string) (bili.QRPollResult, error)
	Logout(ctx context.Context) error

	Recommend(ctx context.Context, freshIdx int) ([]bili.Video, error)
	Popular(ctx context.Context, page int) ([]bili.Video, bool, error)
	Ranking(ctx context.Context, rid int) ([]bili.Video, error)
	DynamicVideos(ctx context.Context, offset string) (bili.DynamicPage, error)
	WatchLater(ctx context.Context) ([]bili.Video, error)
	History(ctx context.Context, cursor bili.HistoryCursor) (bili.HistoryPage, error)
	FavResources(ctx context.Context, folderID int64, page int) ([]bili.Video, bool, error)
	FavShelf(ctx context.Context) ([]bili.FavFolder, error)
	RemoveWatchLater(ctx context.Context, aid int64) error
	LikedVideos(ctx context.Context) ([]bili.Video, error)
	Search(ctx context.Context, keyword string, page int) ([]bili.Video, bool, error)
	SearchBy(ctx context.Context, keyword string, page int, order string, duration int) ([]bili.Video, bool, error)
	Related(ctx context.Context, bvid string) ([]bili.Video, error)

	VideoDetail(ctx context.Context, bvid string) (bili.VideoDetail, error)
	PlayURL(ctx context.Context, bvid string, cid int64, qn int) (bili.Playback, error)
	PlayerInfo(ctx context.Context, bvid string, cid int64) (bili.PlayerInfo, error)
	ReportProgress(ctx context.Context, aid, cid int64, progress time.Duration) error
	DanmakuSegment(ctx context.Context, cid int64, index int) ([]bili.Danmaku, error)
	Comments(ctx context.Context, aid int64, offset string, sortMode int) (bili.CommentPage, error)
	Replies(ctx context.Context, aid, rootRPID int64, page int) (bili.CommentPage, error)
	SpaceProfile(ctx context.Context, mid int64) (bili.SpaceProfile, error)
	SpaceVideos(ctx context.Context, mid int64, page int, order, fallbackAuthor string) ([]bili.Video, bool, bool, error)
	SpaceTop(ctx context.Context, mid int64) (bili.Video, error)
	MediaClient() *http.Client

	PGCIndex(ctx context.Context, seasonType int, page int) ([]bili.PGCSeason, bool, error)
	SearchPGC(ctx context.Context, keyword string, page int) ([]bili.PGCSeason, bool, error)
	SearchUsers(ctx context.Context, keyword string, page int) ([]bili.SearchUser, bool, error)
	SearchAll(ctx context.Context, keyword string) ([]bili.SearchTop, error)
	HotSearch(ctx context.Context) ([]bili.HotWord, error)
	Suggest(ctx context.Context, term string) ([]string, error)
	PGCSeasonDetail(ctx context.Context, seasonID, epID int64) (bili.PGCSeason, error)
	PGCPlayURL(ctx context.Context, epID, cid int64, qn int) (bili.Playback, error)

	VideoRelation(ctx context.Context, bvid string) (bili.VideoRelation, error)
	AuthorRelation(ctx context.Context, mid int64) (bool, error)
	LikeVideo(ctx context.Context, bvid string, like bool) error
	CoinVideo(ctx context.Context, bvid string, count int, alsoLike bool) error
	TripleVideo(ctx context.Context, bvid string) (bili.VideoRelation, error)
	FavFolders(ctx context.Context, aid int64) ([]bili.FavFolder, error)
	FavoriteVideo(ctx context.Context, aid int64, addIDs, delIDs []int64) error
	FollowAuthor(ctx context.Context, mid int64, follow bool) error
	PostComment(ctx context.Context, aid, rootRPID, parentRPID int64, message string) (bili.Comment, error)
	LikeComment(ctx context.Context, aid, rpid int64, like bool) error
	SendDanmaku(ctx context.Context, aid, cid int64, at time.Duration, text string, color uint32, mode int) (int64, error)
}

// Provider is 哔哩哔哩's videos and sign-in.
type Provider struct {
	c client

	mu       sync.Mutex
	aids     map[string]int64             // BV id → av id, which comments and progress need
	mids     map[string]int64             // BV id → uploader
	episodes map[string][]bili.PGCEpisode // season video ID → its episodes
	brushes  int                          // recommend pages read so far, so that a refresh brings new videos
}

var (
	_ vod.Provider = (*Provider)(nil)
	_ vod.Auth     = (*Provider)(nil)
)

// New is a Provider keeping its device and session under dir ("" keeps
// them in memory).
func New(dir string) *Provider {
	return newProvider(bili.New(bili.Config{ProfileDir: dir, Direct: true}))
}

func newProvider(c client) *Provider {
	return &Provider{c: c, aids: map[string]int64{}, mids: map[string]int64{}, episodes: map[string][]bili.PGCEpisode{}}
}

func (*Provider) ID() string   { return "bilibili" }
func (*Provider) Name() string { return "哔哩哔哩" }

const (
	feedRecommend  = "recommend"
	feedPopular    = "popular"
	feedRanking    = "ranking"
	feedDynamic    = "dynamic"
	feedWatchLater = "watchlater"
	feedHistory    = "history"
	feedFavorites  = "favorites"
	feedLiked      = "liked"
)

// Feeds are the same every time; the browser asks each frame, so they are
// made once. Clipped, a caller appending makes a copy of its own.
func (*Provider) Feeds() []vod.Feed { f := allFeeds(); return f[:len(f):len(f)] }

var allFeeds = sync.OnceValue(func() []vod.Feed {
	const video, mine = "视频", "我的"
	feeds := []vod.Feed{
		{ID: feedRecommend, Name: "推荐", Group: video},
		{ID: feedPopular, Name: "热门", Group: video},
		{ID: feedRanking, Name: "排行榜", Ranked: true, Group: video},
		{ID: feedDynamic, Name: "动态", NeedsLogin: true, Group: video},
	}
	for _, f := range pgcFeeds {
		feeds = append(feeds, vod.Feed{ID: pgcFeedPrefix + strconv.Itoa(f.typ), Name: f.name, Poster: true, Group: "影视"})
	}
	feeds = append(feeds,
		vod.Feed{ID: feedWatchLater, Name: "稍后再看", NeedsLogin: true, Group: mine, Queue: true},
		vod.Feed{ID: feedHistory, Name: "历史", NeedsLogin: true, Group: mine, Timeline: true},
		vod.Feed{ID: feedFavorites, Name: "收藏", NeedsLogin: true, Group: mine, Folders: vod.FoldersOnly},
		vod.Feed{ID: feedLiked, Name: "点赞", NeedsLogin: true, Group: mine},
	)
	return feeds
})

// page reads a cursor that counts pages from 1.
func page(cursor string) int {
	n, err := strconv.Atoi(cursor)
	if err != nil || n < 1 {
		return 1
	}
	return n
}

func next(p int, more bool) string {
	if !more {
		return ""
	}
	return strconv.Itoa(p + 1)
}

func (p *Provider) Feed(ctx context.Context, feedID, cursor string) (vod.Page, error) {
	if strings.HasPrefix(feedID, pgcFeedPrefix) {
		return p.pgcFeed(ctx, feedID, cursor)
	}
	n := page(cursor)
	switch feedID {
	case feedRecommend:
		// Every page, the first again after a refresh too, asks as the web
		// does when brushed once more, or it would bring the same videos.
		p.mu.Lock()
		p.brushes++
		b := p.brushes
		p.mu.Unlock()
		vs, err := p.c.Recommend(ctx, b)
		return vod.Page{Videos: p.videos(vs), Next: next(n, len(vs) > 0)}, err
	case feedPopular:
		vs, more, err := p.c.Popular(ctx, n)
		return vod.Page{Videos: p.videos(vs), Next: next(n, more)}, err
	case feedRanking:
		vs, err := p.c.Ranking(ctx, 0)
		return vod.Page{Videos: p.videos(vs)}, err
	case feedDynamic:
		if !p.c.LoggedIn() {
			return vod.Page{}, vod.ErrLoginRequired
		}
		d, err := p.c.DynamicVideos(ctx, cursor)
		pg := vod.Page{Videos: p.videos(d.Items)}
		if d.HasMore {
			pg.Next = d.NextOffset
		}
		return pg, err
	case feedWatchLater:
		if !p.c.LoggedIn() {
			return vod.Page{}, vod.ErrLoginRequired
		}
		vs, err := p.c.WatchLater(ctx)
		return vod.Page{Videos: p.videos(vs)}, err
	case feedHistory, feedFavorites, feedLiked:
		if !p.c.LoggedIn() {
			return vod.Page{}, vod.ErrLoginRequired
		}
		switch feedID {
		case feedHistory:
			return p.history(ctx, cursor)
		case feedFavorites:
			return p.favorites(ctx, cursor)
		}
		return p.liked(ctx)
	}
	return vod.Page{}, fmt.Errorf("bilivod: no feed %q", feedID)
}

func (p *Provider) Search(ctx context.Context, keyword, cursor string) (vod.Page, error) {
	pg, err := p.SearchVideos(ctx, keyword, cursor)
	if page(cursor) == 1 {
		// Seasons matching the keyword come first, as on the web.
		if ss, serr := p.SearchSeasons(ctx, keyword, ""); serr == nil {
			pg.Videos = append(ss.Videos, pg.Videos...)
		}
	}
	return pg, err
}

func (p *Provider) SearchVideos(ctx context.Context, keyword, cursor string) (vod.Page, error) {
	return p.SearchFiltered(ctx, keyword, vod.SearchFilter{}, cursor)
}

func (p *Provider) SearchSeasons(ctx context.Context, keyword, cursor string) (vod.Page, error) {
	n := page(cursor)
	ss, more, err := p.c.SearchPGC(ctx, keyword, n)
	return vod.Page{Videos: seasons(ss), Next: next(n, more)}, err
}

func (p *Provider) SearchUsers(ctx context.Context, keyword, cursor string) (vod.UserPage, error) {
	n := page(cursor)
	us, more, err := p.c.SearchUsers(ctx, keyword, n)
	out := vod.UserPage{Users: make([]vod.User, 0, len(us)), Next: next(n, more)}
	for _, u := range us {
		out.Users = append(out.Users, searchUser(u))
	}
	return out, err
}

func searchUser(u bili.SearchUser) vod.User {
	x := vod.User{Author: vod.Author{ID: strconv.FormatInt(u.MID, 10), Name: u.Name, Avatar: u.Avatar}, Followers: u.Fans, Videos: u.Videos, Sign: u.Sign}
	if u.LiveRoom > 0 {
		x.LiveRoom = strconv.FormatInt(u.LiveRoom, 10)
	}
	return x
}

func (p *Provider) SearchTop(ctx context.Context, keyword string) ([]vod.Top, error) {
	tops, err := p.c.SearchAll(ctx, keyword)
	var out []vod.Top
	for _, t := range tops {
		switch {
		case t.User != nil:
			u := &vod.TopUser{User: searchUser(t.User.SearchUser), Note: t.User.Note, Videos: p.videos(t.User.Videos)}
			out = append(out, vod.Top{User: u})
		case t.Season != nil:
			s := t.Season
			v := seasons([]bili.PGCSeason{s.PGCSeason})
			if len(v) == 0 {
				continue
			}
			aired := s.PubText
			if !s.PubTime.IsZero() {
				aired = s.PubTime.Format("2006-01-02")
			}
			out = append(out, vod.Top{Season: &vod.TopSeason{Video: v[0], Kind: s.SeasonType, Styles: s.Styles, Aired: aired, Desc: s.Evaluate, Raters: s.Raters}})
		case t.Room != nil:
			r := t.Room
			out = append(out, vod.Top{Room: &vod.Video{
				ID: "live:" + strconv.FormatInt(r.RoomID, 10), LiveRoom: strconv.FormatInt(r.RoomID, 10), Title: r.Title, Cover: r.Cover,
				Author: vod.Author{ID: strconv.FormatInt(r.UID, 10), Name: r.UName, Avatar: r.Face}, Views: r.Online, Reason: r.AreaName,
			}})
		}
	}
	return out, err
}

// The search page's sorts and lengths, as the web's.
var (
	searchSorts     = []vod.SearchOption{{ID: "", Name: "综合排序"}, {ID: "click", Name: "最多播放"}, {ID: "pubdate", Name: "最新发布"}, {ID: "dm", Name: "最多弹幕"}, {ID: "stow", Name: "最多收藏"}}
	searchDurations = []vod.SearchOption{{ID: "", Name: "全部时长"}, {ID: "1", Name: "10分钟以下"}, {ID: "2", Name: "10-30分钟"}, {ID: "3", Name: "30-60分钟"}, {ID: "4", Name: "60分钟以上"}}
)

func (p *Provider) SearchSorts() []vod.SearchOption     { return searchSorts }
func (p *Provider) SearchDurations() []vod.SearchOption { return searchDurations }

func (p *Provider) SearchFiltered(ctx context.Context, keyword string, f vod.SearchFilter, cursor string) (vod.Page, error) {
	n := page(cursor)
	d, _ := strconv.Atoi(f.Duration)
	vs, more, err := p.c.SearchBy(ctx, keyword, n, f.Sort, d)
	return vod.Page{Videos: p.videos(vs), Next: next(n, more)}, err
}

func (p *Provider) Related(ctx context.Context, videoID string) ([]vod.Video, error) {
	vs, err := p.c.Related(ctx, videoID)
	return p.videos(vs), err
}

func (p *Provider) Detail(ctx context.Context, videoID string) (*vod.Detail, error) {
	if id, ok := seasonID(videoID); ok {
		return p.seasonDetail(ctx, videoID, id)
	}
	d, err := p.c.VideoDetail(ctx, videoID)
	if err != nil {
		return nil, err
	}
	p.remember(d.Video)
	out := &vod.Detail{
		Video: p.video(d.Video),
		Desc:  d.Desc,
		Stats: vod.Stats{Views: d.Stat.View, Danmaku: d.Stat.Danmaku, Comments: d.Stat.Reply, Likes: d.Stat.Like, Coins: d.Stat.Coin, Favorites: d.Stat.Favorite, Shares: d.Stat.Share},
		Tags:  d.Tags,
	}
	for _, pg := range d.Pages {
		title := pg.Part
		if title == "" {
			title = fmt.Sprintf("P%d", pg.Index)
		}
		out.Parts = append(out.Parts, vod.Part{ID: strconv.FormatInt(pg.CID, 10), Title: title, Duration: pg.Duration})
	}
	if len(out.Parts) == 0 && d.CID > 0 {
		out.Parts = []vod.Part{{ID: strconv.FormatInt(d.CID, 10), Title: d.Title, Duration: d.Duration}}
	}
	if d.Season != nil {
		out.Series = d.Season.Title
		for _, ep := range d.Season.Episodes {
			out.SeriesItems = append(out.SeriesItems, vod.Video{ID: ep.BVID, Title: ep.Title, Cover: ep.Cover, Duration: ep.Duration, Author: out.Author})
		}
	}
	return out, nil
}

func (p *Provider) Stream(ctx context.Context, videoID, partID string, quality int) (vod.Stream, error) {
	epID, cid, err := part(partID)
	if err != nil {
		return vod.Stream{}, err
	}
	if _, ok := seasonID(videoID); ok {
		pb, err := p.c.PGCPlayURL(ctx, epID, cid, quality)
		if err != nil {
			return vod.Stream{}, err
		}
		return stream(pb, p.c.MediaClient()), nil
	}
	pb, err := p.c.PlayURL(ctx, videoID, cid, quality)
	if err != nil {
		return vod.Stream{}, err
	}
	s := stream(pb, p.c.MediaClient())
	// Where the account left it; a failure costs only the resume.
	if p.c.LoggedIn() {
		if info, err := p.c.PlayerInfo(ctx, videoID, cid); err == nil {
			s.Resume = info.LastPlayTime
		}
	}
	return s, nil
}

// stream turns a playurl answer into candidates: each DASH codec and
// quality in the order bili ranks them, then the single-file fallback.
func stream(pb bili.Playback, hc *http.Client) vod.Stream {
	s := vod.Stream{
		Quality:  vod.Quality{ID: pb.Quality, Name: pb.QualityLabel},
		Duration: pb.Duration,
	}
	for _, q := range pb.AcceptQualities {
		s.Qualities = append(s.Qualities, vod.Quality{ID: q.QN, Name: q.Label, NeedsLogin: q.NeedLogin, NeedsVIP: q.NeedVIP})
	}
	if s.Quality.Name == "" {
		s.Quality.Name = bili.QualityLabel(pb.Quality)
	}
	dashes := append([]*bili.DASHStream{pb.DASH}, pb.FallbackDASH...)
	for _, d := range dashes {
		src := dashSource(d)
		if src == nil {
			continue
		}
		src.Duration = pb.Duration
		s.Candidates = append(s.Candidates, vod.Candidate{URL: d.Video.URLs[0], Options: media.StreamOptions{
			Headers: pb.MediaHeaders, Client: hc, DASH: src, Loudness: pb.Loudness,
		}})
	}
	if pb.DurlURL != "" {
		for _, u := range append([]string{pb.DurlURL}, pb.DurlBackupURLs...) {
			s.Candidates = append(s.Candidates, vod.Candidate{URL: u, Options: media.StreamOptions{Headers: pb.MediaHeaders, Client: hc, Loudness: pb.Loudness}})
		}
	}
	if len(s.Candidates) == 0 && pb.URL != "" {
		s.Candidates = append(s.Candidates, vod.Candidate{URL: pb.URL, Options: media.StreamOptions{Headers: pb.MediaHeaders, Client: hc, Loudness: pb.Loudness}})
	}
	return s
}

// dashSource is MyDouyin's toMediaDASH (internal/app/bili_interact.go).
func dashSource(ds *bili.DASHStream) *media.DASHSource {
	if ds == nil || len(ds.Video.URLs) == 0 {
		return nil
	}
	src := &media.DASHSource{Video: media.DASHTrack{
		URLs:       append([]string(nil), ds.Video.URLs...),
		InitRange:  ds.Video.InitRange,
		IndexRange: ds.Video.IndexRange,
		Bandwidth:  ds.Video.Bandwidth,
		Codecs:     ds.Video.Codecs,
		Width:      ds.Video.Width,
		Height:     ds.Video.Height,
		FrameRate:  ds.Video.FrameRate,
	}}
	if ds.Audio != nil && len(ds.Audio.URLs) > 0 {
		src.Audio = &media.DASHTrack{
			URLs:       append([]string(nil), ds.Audio.URLs...),
			InitRange:  ds.Audio.InitRange,
			IndexRange: ds.Audio.IndexRange,
			Bandwidth:  ds.Audio.Bandwidth,
			Codecs:     ds.Audio.Codecs,
		}
	}
	return src
}

func (p *Provider) ReportProgress(ctx context.Context, videoID, partID string, at time.Duration) error {
	if !p.c.LoggedIn() {
		return nil
	}
	r, err := p.resolve(ctx, vod.Target{VideoID: videoID, PartID: partID})
	if err != nil {
		return err
	}
	return p.c.ReportProgress(ctx, r.aid, r.cid, at)
}

// segment is how much of a video one danmaku segment covers.
const segment = 6 * time.Minute

func (*Provider) DanmakuSegmentLength() time.Duration { return segment }

func (p *Provider) DanmakuSegment(ctx context.Context, partID string, index int) ([]vod.Danmaku, error) {
	_, cid, err := part(partID)
	if err != nil {
		return nil, err
	}
	ds, err := p.c.DanmakuSegment(ctx, cid, index+1) // Bilibili counts from 1
	out := make([]vod.Danmaku, 0, len(ds))
	for _, d := range ds {
		out = append(out, vod.Danmaku{At: d.At, Text: d.Text, Color: d.Color, Mode: d.Mode})
	}
	return out, err
}

func (p *Provider) Comments(ctx context.Context, t vod.Target, cursor string, newest bool) (vod.CommentPage, error) {
	r, err := p.resolve(ctx, t)
	if err != nil {
		return vod.CommentPage{}, err
	}
	aid := r.aid
	sort := 3
	if newest {
		sort = 2
	}
	cp, err := p.c.Comments(ctx, aid, cursor, sort)
	out := commentPage(cp)
	if cp.HasMore {
		out.Next = cp.NextOffset
	}
	return out, err
}

func (p *Provider) Replies(ctx context.Context, t vod.Target, commentID, cursor string) (vod.CommentPage, error) {
	r, err := p.resolve(ctx, t)
	if err != nil {
		return vod.CommentPage{}, err
	}
	aid := r.aid
	root, err := strconv.ParseInt(commentID, 10, 64)
	if err != nil {
		return vod.CommentPage{}, fmt.Errorf("bilivod: bad comment %q", commentID)
	}
	n := page(cursor)
	cp, err := p.c.Replies(ctx, aid, root, n)
	out := commentPage(cp)
	out.Next = next(n, cp.HasMore)
	return out, err
}

func commentPage(cp bili.CommentPage) vod.CommentPage {
	out := vod.CommentPage{Total: cp.Total, Limited: cp.GuestLimited}
	for _, c := range cp.Items {
		out.Comments = append(out.Comments, comment(c))
	}
	return out
}

func comment(c bili.Comment) vod.Comment {
	out := vod.Comment{
		ID:         strconv.FormatInt(c.RPID, 10),
		Author:     vod.Author{ID: strconv.FormatInt(c.MID, 10), Name: c.Author, Avatar: c.Avatar},
		Content:    c.Content,
		Likes:      c.Likes,
		Liked:      c.Liked,
		ReplyCount: c.ReplyCount,
		Created:    c.Created,
		Location:   c.Location,
		Pinned:     c.Pinned,
		ReplyTo:    c.ReplyTo,
	}
	if c.ParentRPID != 0 {
		out.ParentID = strconv.FormatInt(c.ParentRPID, 10)
	}
	for _, pic := range c.Pictures {
		out.Pictures = append(out.Pictures, vod.Picture{Thumb: pic.URL, Full: pic.URL})
	}
	for _, sg := range c.Segments {
		if sg.Kind == bili.SegmentSearch && sg.Text != "" {
			out.Searches = append(out.Searches, vod.SearchWord{Text: sg.Text, Query: sg.Text})
		}
		if sg.Kind == bili.SegmentEmote && sg.URL != "" {
			if out.Emotes == nil {
				out.Emotes = map[string]string{}
			}
			out.Emotes[sg.Text] = sg.URL
		}
	}
	for _, r := range c.PreviewReplies {
		out.Replies = append(out.Replies, comment(r))
	}
	return out
}

func (p *Provider) Profile(ctx context.Context, authorID string) (vod.Profile, error) {
	mid, err := strconv.ParseInt(authorID, 10, 64)
	if err != nil {
		return vod.Profile{}, fmt.Errorf("bilivod: bad uploader %q", authorID)
	}
	sp, err := p.c.SpaceProfile(ctx, mid)
	live := ""
	if sp.LiveRoom > 0 {
		live = strconv.FormatInt(sp.LiveRoom, 10)
	}
	return vod.Profile{
		Author:    vod.Author{ID: authorID, Name: sp.Name, Avatar: sp.Avatar},
		Sign:      sp.Sign,
		Banner:    sp.Banner,
		Level:     sp.Level,
		Official:  sp.Official,
		Fans:      sp.Fans,
		Following: sp.Following,
		Likes:     sp.Likes,
		Videos:    sp.ArchiveCount,
		Followed:  sp.IsFollowing,
		LiveRoom:  live,
	}, err
}

// AuthorVideos is the uploader's videos newest first, the one they pinned
// atop them.
func (p *Provider) AuthorVideos(ctx context.Context, authorID, cursor string) (vod.Page, error) {
	return p.authorVideos(ctx, authorID, cursor, "pubdate")
}

var _ vod.AuthorHotLister = (*Provider)(nil)

// AuthorHotVideos is the uploader's videos most played first (最多播放).
func (p *Provider) AuthorHotVideos(ctx context.Context, authorID, cursor string) (vod.Page, error) {
	return p.authorVideos(ctx, authorID, cursor, "click")
}

func (p *Provider) authorVideos(ctx context.Context, authorID, cursor, order string) (vod.Page, error) {
	mid, err := strconv.ParseInt(authorID, 10, 64)
	if err != nil {
		return vod.Page{}, fmt.Errorf("bilivod: bad uploader %q", authorID)
	}
	n := page(cursor)
	vs, more, _, err := p.c.SpaceVideos(ctx, mid, n, order, "")
	out := p.videos(vs)
	if err == nil && n == 1 && order == "pubdate" {
		out = p.pinned(ctx, mid, out)
	}
	return vod.Page{Videos: out, Next: next(n, more)}, err
}

// pinned is vs, the first page of mid's videos, with the one they pinned
// marked and put first: Bilibili lists it where it came out, or not at all
// when it is older than the page.
func (p *Provider) pinned(ctx context.Context, mid int64, vs []vod.Video) []vod.Video {
	top, err := p.c.SpaceTop(ctx, mid)
	if err != nil || top.BVID == "" {
		return vs // none pinned (Bilibili answers an error), or not read: the list as it is
	}
	pin := p.videos([]bili.Video{top})[0]
	if i := slices.IndexFunc(vs, func(v vod.Video) bool { return v.ID == pin.ID }); i >= 0 {
		pin = vs[i] // the list's has its counts
		vs = slices.Delete(slices.Clone(vs), i, i+1)
	}
	pin.Pinned = true
	return append([]vod.Video{pin}, vs...)
}

// --- sign-in ---

func (p *Provider) Account() (vod.Account, bool) {
	if !p.c.LoggedIn() {
		return vod.Account{}, false
	}
	a := p.c.CurrentAccount()
	return vod.Account{ID: strconv.FormatInt(a.MID, 10), Name: a.Name, Avatar: a.Avatar, VIP: a.IsVIP(), Coins: a.Coins}, true
}

func (p *Provider) LoginQR(ctx context.Context) (vod.QR, error) {
	q, err := p.c.QRGenerate(ctx)
	return vod.QR{URL: q.URL, Key: q.Key}, err
}

func (p *Provider) PollQR(ctx context.Context, key string) (vod.QRState, error) {
	r, err := p.c.QRPoll(ctx, key)
	if err != nil {
		return vod.QRWaiting, err
	}
	switch r.Status {
	case bili.QRScanned:
		return vod.QRScanned, nil
	case bili.QRExpired:
		return vod.QRExpired, nil
	case bili.QRSuccess:
		return vod.QRConfirmed, nil
	}
	return vod.QRWaiting, nil
}

func (p *Provider) Logout(ctx context.Context) error { return p.c.Logout(ctx) }

// --- conversions ---

// keepIDs and keepSeasons bound what remember and seasonDetail hold over a
// long session.
const (
	keepIDs     = 5000
	keepSeasons = 64
)

func (p *Provider) remember(v bili.Video) {
	if v.BVID == "" || v.AID <= 0 {
		return
	}
	p.mu.Lock()
	if len(p.aids) >= keepIDs {
		// A miss reads the video's detail again, which remembers both anew.
		clear(p.aids)
		clear(p.mids)
	}
	p.aids[v.BVID] = v.AID
	if v.Owner.MID > 0 {
		p.mids[v.BVID] = v.Owner.MID
	}
	p.mu.Unlock()
}

// aid is the av id of a BV id, read from its detail the first time.
func (p *Provider) aid(ctx context.Context, bvid string) (int64, error) {
	p.mu.Lock()
	aid := p.aids[bvid]
	p.mu.Unlock()
	if aid > 0 {
		return aid, nil
	}
	d, err := p.c.VideoDetail(ctx, bvid)
	if err != nil {
		return 0, err
	}
	p.remember(d.Video)
	if d.AID <= 0 {
		return 0, fmt.Errorf("bilivod: %s has no av id", bvid)
	}
	return d.AID, nil
}

func (p *Provider) videos(vs []bili.Video) []vod.Video {
	out := make([]vod.Video, 0, len(vs))
	for _, v := range vs {
		if v.BVID == "" {
			continue
		}
		p.remember(v)
		out = append(out, p.video(v))
	}
	return out
}

func (p *Provider) video(v bili.Video) vod.Video {
	var author vod.Author
	if v.Owner.MID > 0 || v.Owner.Name != "" {
		author = vod.Author{ID: strconv.FormatInt(v.Owner.MID, 10), Name: v.Owner.Name, Avatar: v.Owner.Avatar}
	}
	return vod.Video{
		ID:        v.BVID,
		Title:     v.Title,
		Cover:     v.Cover,
		Duration:  v.Duration,
		Published: v.PubDate,
		PubText:   v.PubText,
		Author:    author,
		Views:     v.Stat.View,
		Danmaku:   v.Stat.Danmaku,
		Reason:    v.RcmdReason,
	}
}

var (
	_ vod.HotSearcher = (*Provider)(nil)
	_ vod.Suggester   = (*Provider)(nil)
)

// HotSearch is Bilibili's 热搜, which says no heat.
func (p *Provider) HotSearch(ctx context.Context) ([]vod.HotWord, error) {
	ws, err := p.c.HotSearch(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]vod.HotWord, 0, len(ws))
	for _, w := range ws {
		out = append(out, vod.HotWord{Word: w.Keyword})
	}
	return out, nil
}

func (p *Provider) Suggest(ctx context.Context, prefix string) ([]string, error) {
	return p.c.Suggest(ctx, prefix)
}
