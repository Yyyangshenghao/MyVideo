// Package vod is what MyVideo knows of an on-demand video platform: its
// feeds, search, a video and its parts, streams, danmaku, comments and
// uploaders, and signing in.
//
// The UI depends on this package only. Each platform plugs in through an
// adapter (as package bilivod) that translates a client copied from
// MyDouyin into these types, so that updating the copied client touches its
// adapter and nothing else.
package vod

import (
	"context"
	"errors"
	"time"

	"myvideo/internal/media"
)

// Video is a video as a list shows it.
type Video struct {
	ID    string // the platform's stable key, as a BV id
	Title string
	Cover string
	// Poster is its cover at the video's own proportions, where the list's
	// Cover is cropped (Douyin's): what the stage shows until it plays,
	// as the picture will be. "" where Cover is.
	Poster    string
	Duration  time.Duration
	Published time.Time
	PubText   string // the platform's own wording, when Published is zero
	Author    Author
	Views     int64
	Danmaku   int64
	Reason    string // why a feed recommends it, as 百万播放; a season's episodes, as 更新至第12话
	Score     string // a season's rating, as 9.8
	Likes     int64  // its likes, for a platform whose covers show them (Douyin's)
	Pinned    bool   // its author pinned it atop their videos
	// LiveRoom is, for a room on air a feed brought (FeedFilterer), the
	// room's ID on the platform's live site, where it plays; "" for a video.
	LiveRoom string
	// LiveStreams are, for a room on air, its streams as the feed brought
	// them, finest first, so that it plays without reading the room first;
	// nil when the feed brings none.
	LiveStreams []LiveStream
	// Pictures is, for a 图文 post (Detail.Album), how many pictures it
	// has; 0 for a video.
	Pictures int

	// What a list of the account's own knows of it: when the account
	// watched it last and how far (< 0: to the end), as 历史 does.
	Watched  time.Time
	Progress time.Duration
}

// Author is an uploader.
type Author struct {
	ID     string
	Name   string
	Avatar string
}

// Part is one part of a multi-part video, or the only one.
type Part struct {
	ID       string
	Title    string
	Duration time.Duration
}

// Stats are a video's counts.
type Stats struct {
	Views, Danmaku, Comments, Likes, Coins, Favorites, Shares int64
}

// Detail is a video as its player needs it.
type Detail struct {
	Video
	Desc  string
	Stats Stats
	Parts []Part
	Tags  []string
	// Links are words of Desc that go somewhere, as its @mentions.
	Links []Link
	// Album is, for a 图文 post, its pictures, which show in place of a
	// stream; nil for a video.
	Album *Album
	// Series is the other videos of the collection it belongs to, if any.
	Series      string
	SeriesItems []Video
}

// Album is a 图文 post's pictures, shown one after another, and the music
// under them, if it has any, looped over [MusicStart, MusicEnd) (MusicEnd
// 0: to its end) at MusicGain of the player's volume.
type Album struct {
	Pictures     []Picture
	Music        string
	MusicTitle   string // the music's name, as the platform gives it
	MusicOptions media.StreamOptions
	MusicStart   time.Duration
	MusicEnd     time.Duration
	MusicGain    float64
}

// Feed is one of a platform's lists, as 推荐 or 热门.
type Feed struct {
	ID         string
	Name       string
	NeedsLogin bool
	// Swipe is a feed watched one video at a time in the browser itself,
	// as Douyin's 推荐, rather than chosen from a grid of covers: each page
	// of it is slow and short, and comes in while one watches.
	Swipe bool
	// Ranked is a feed in rank order, as Bilibili's 排行榜: its covers
	// carry their place.
	Ranked bool
	// Poster is a feed of seasons (番剧, 电影…) shown as upright posters
	// rather than 16:9 covers.
	Poster bool
	// Group is the kind of page the feed is among the platform's, as
	// 视频, 影视 or 我的: a platform whose feeds have groups shows them
	// two levels deep, the groups over the feeds of the one chosen.
	Group string

	// How a list of the account's own (我的) shows, beyond the grid:
	// Portrait: upright 9:16 covers, as Douyin's lists of short videos.
	Portrait bool
	// Timeline: in sections by when the account watched (Video.Watched),
	// each cover with how far it got (Video.Progress), as 历史.
	Timeline bool
	// Queue: numbered rows the account works through, as 稍后再看; a
	// Remover takes a video off it.
	Queue bool
	// Folders: the feed's videos are in the account's folders (收藏夹),
	// which a FolderBrowser lists.
	Folders FolderView
}

// FolderView is how a feed of folders shows them.
type FolderView int

const (
	NoFolders FolderView = iota
	// FoldersOnly: a shelf of the folders, each opening its videos.
	FoldersOnly
	// FoldersToo: the feed's own videos, all of them, and the shelf beside
	// them, as Douyin's 收藏 has 视频 and 收藏夹.
	FoldersToo
)

// Page is one page of a list. Next is the cursor of the next page, ""
// when there is none.
type Page struct {
	Videos []Video
	Next   string
}

// Quality is one of a stream's qualities.
type Quality struct {
	ID         int
	Name       string
	NeedsLogin bool
	NeedsVIP   bool
}

// Candidate is one way to play a stream; the player tries them in order.
type Candidate struct {
	URL     string
	Options media.StreamOptions
}

// Stream is a part at one quality.
type Stream struct {
	Quality    Quality   // the quality it plays at
	Qualities  []Quality // all the platform offers for the part
	Candidates []Candidate
	Duration   time.Duration
	// Resume is where the signed-in account last left the part, or 0.
	Resume time.Duration
}

// Danmaku is one comment flying over the picture.
type Danmaku struct {
	At    time.Duration
	Text  string
	Color uint32 // 0xRRGGBB
	Mode  int    // 1 scrolls, 4 bottom, 5 top
}

// Comment is one comment, with a few of its replies.
type Comment struct {
	ID       string
	Author   Author
	Content  string
	Pictures []Picture // its pictures and sticker, in order
	// Emotes are the pictures of the inline emoji Content names, as [doge]
	// or [赞], by name.
	Emotes map[string]string
	// Searches are words of Content the platform links to its search, as
	// Douyin's and Bilibili's 🔍 words.
	Searches []SearchWord
	// Links are words of Content the platform links elsewhere: the
	// people it @mentions, the web links in it.
	Links      []Link
	Likes      int64
	Liked      bool // the account signed in has liked it
	ReplyCount int64
	Created    time.Time
	Location   string
	Pinned     bool
	ReplyTo    string
	// ParentID is, in a reply to a reply, the reply it answers, when the
	// platform tells; empty in a reply to the comment itself.
	ParentID string
	Replies  []Comment
}

// SearchWord is a word of a comment's Content that searches Query.
type SearchWord struct {
	Text, Query string
}

// Link is words of a comment or a description that go somewhere: an
// @mention to the page of AuthorID, or a web link to URL.
type Link struct {
	Text     string
	AuthorID string
	URL      string
}

// CommentSearcher suggests a word to search atop a video's comments, as
// Douyin's 大家都在搜: hint is what it says before it.
type CommentSearcher interface {
	CommentSearch(ctx context.Context, t Target) (hint, word string, err error)
}

// HotWord is a term of a platform's hot searches: Heat is how hot, 0 when
// the platform does not say.
type HotWord struct {
	Word string
	Heat int64
}

// HotSearcher lists what is searched most on the platform now, hottest
// first, as Bilibili's and Douyin's 热搜.
type HotSearcher interface {
	HotSearch(ctx context.Context) ([]HotWord, error)
}

// Suggester completes what is typed in the search, as the platform's own
// search box suggests.
type Suggester interface {
	Suggest(ctx context.Context, prefix string) ([]string, error)
}

// User is an account a search found: its uploader's face, how many follow
// it, and LiveRoom, its room on the platform's live site when on air now
// ("" when not).
type User struct {
	Author
	Followers int64
	Videos    int64
	Sign      string
	LiveRoom  string
}

// UserPage is one page of the accounts a search found.
type UserPage struct {
	Users []User
	Next  string
}

// UserSearcher finds accounts (UP主, 主播) by name, as the platform's
// search's 用户 tab.
type UserSearcher interface {
	SearchUsers(ctx context.Context, keyword, cursor string) (UserPage, error)
}

// SeasonSearcher searches seasons (番剧, 电影…) apart from the videos, for
// a platform whose Search brings both in one list.
type SeasonSearcher interface {
	SearchSeasons(ctx context.Context, keyword, cursor string) (Page, error)
	// SearchVideos is Search without the seasons.
	SearchVideos(ctx context.Context, keyword, cursor string) (Page, error)
}

// Top is one card a platform's 综合 puts atop the videos for a query, as
// its own ranking picks it — an account with its latest videos, a season,
// or a room on air (a Video with LiveRoom set). Exactly one is set.
type Top struct {
	User   *TopUser
	Season *TopSeason
	Room   *Video
}

// TopUser is an account 综合 puts atop: what the platform verified it as
// (知名UP主…), and its latest videos.
type TopUser struct {
	User
	Note   string
	Videos []Video
}

// TopSeason is a season 综合 puts atop, with what its card says: its kind
// (电视剧, 番剧…), genres, when it came out, its story, how many rated it.
type TopSeason struct {
	Video
	Kind, Styles, Aired, Desc string
	Raters                    int64
}

// TopSearcher is a platform's 综合: the cards its ranking puts atop the
// videos for keyword, in its order — none when it puts none.
type TopSearcher interface {
	SearchTop(ctx context.Context, keyword string) ([]Top, error)
}

// SearchOption is one choice of a search's filter: ID "" is the
// platform's own default.
type SearchOption struct {
	ID, Name string
}

// SearchFilter is how videos found are sorted and which lengths are kept,
// by the IDs of a FilterSearcher's options; the zero value is the
// platform's default.
type SearchFilter struct {
	Sort, Duration string
}

// FilterSearcher searches videos sorted and filtered by length, as the
// platform's search page offers.
type FilterSearcher interface {
	SearchSorts() []SearchOption
	SearchDurations() []SearchOption
	// SearchFiltered is the videos alone, as SearchVideos where there is
	// one, under f.
	SearchFiltered(ctx context.Context, keyword string, f SearchFilter, cursor string) (Page, error)
}

// Picture is a picture a comment carries: Thumb for the list, Full (or
// Thumb) to look at.
type Picture struct {
	Thumb, Full string
}

// Large is the picture to look at.
func (p Picture) Large() string {
	if p.Full != "" {
		return p.Full
	}
	return p.Thumb
}

// CommentPage is one page of comments.
type CommentPage struct {
	Comments []Comment
	Next     string
	Total    int64
	// Limited says the platform shows a signed-out visitor only a few.
	Limited bool
}

// Profile is an uploader's page.
type Profile struct {
	Author
	Sign      string
	Banner    string // the picture across the top of their page, if they have one
	Level     int    // their level on the platform, 0 when it has none
	Official  string // what the platform verified them as
	Fans      int64
	Following int64
	Likes     int64
	Videos    int64
	Followed  bool
	LiveRoom  string // their room on the platform's live site while on air now, "" when not
}

// Account is the signed-in user.
type Account struct {
	ID     string
	Name   string
	Avatar string
	VIP    bool
	Coins  float64 // the coins the account has to give, on a platform with Coiner
}

// QR is a code to scan with the platform's phone app.
type QR struct {
	URL   string // what the code encodes, for the UI to draw
	Image []byte // or the code drawn already, as PNG, when the platform gives a picture
	Key   string // what to poll with
}

// QRState is how far a QR login has come.
type QRState int

const (
	QRWaiting QRState = iota
	QRScanned
	QRExpired
	QRConfirmed
	// QRVerify: the platform asks more than the scan (a captcha, a code by
	// SMS), on a page of its own the UI shows; polling goes on meanwhile.
	QRVerify
)

// ErrLoginRequired is returned for what only a signed-in user may do.
var ErrLoginRequired = errors.New("vod: 需要登录")

// Provider is one platform's on-demand videos.
type Provider interface {
	ID() string
	Name() string

	Feeds() []Feed
	Feed(ctx context.Context, feedID, cursor string) (Page, error)
	Search(ctx context.Context, keyword, cursor string) (Page, error)
	Related(ctx context.Context, videoID string) ([]Video, error)

	Detail(ctx context.Context, videoID string) (*Detail, error)
	// Stream plays part of the video at quality, or the best the account
	// may watch when quality is 0.
	Stream(ctx context.Context, videoID, partID string, quality int) (Stream, error)
	// ReportProgress tells the platform where the account left the part.
	ReportProgress(ctx context.Context, videoID, partID string, at time.Duration) error

	// DanmakuSegment is the index-th (from 0) DanmakuSegmentLength of
	// the part's danmaku.
	DanmakuSegment(ctx context.Context, partID string, index int) ([]Danmaku, error)
	DanmakuSegmentLength() time.Duration

	// Comments lists the comments on t, hottest first or newest first.
	Comments(ctx context.Context, t Target, cursor string, newest bool) (CommentPage, error)
	Replies(ctx context.Context, t Target, commentID, cursor string) (CommentPage, error)

	Profile(ctx context.Context, authorID string) (Profile, error)
	AuthorVideos(ctx context.Context, authorID, cursor string) (Page, error)
}

// Target is what an action is on: a video, and the part of it playing.
// For a series whose episodes are parts (as a Bilibili season), the part
// is the episode, which has comments and likes of its own.
type Target struct {
	VideoID string
	PartID  string
}

// Relation is what the signed-in account did to a video.
type Relation struct {
	Liked     bool
	Coins     int
	Favorited bool
	Following bool // the uploader
}

// Folder is one of the account's favorite folders.
type Folder struct {
	ID       string
	Title    string
	Count    int    // its videos, -1 when the platform does not say
	Contains bool   // the video is in it
	Cover    string // its cover, as a shelf of folders shows it
	Private  bool   // only the account sees it
}

// A platform's actions on videos need a signed-in account. Each is an
// interface of its own, which a Provider implements when the platform has
// that action; the UI asks with a type assertion and shows only what there
// is. They return ErrLoginRequired signed out.

// Relator reads what the account did to a video, for the buttons to show.
type Relator interface {
	Relation(ctx context.Context, t Target) (Relation, error)
}

// Liker likes a video, or takes the like back.
type Liker interface {
	Like(ctx context.Context, t Target, like bool) error
}

// Coiner gives a video coins (Bilibili's 投币), and its 一键三连.
type Coiner interface {
	// Coin gives n coins, and likes the video too when alsoLike.
	Coin(ctx context.Context, t Target, n int, alsoLike bool) error
	// Triple likes, gives coins to and favorites the video at once.
	Triple(ctx context.Context, t Target) (Relation, error)
}

// Folderer keeps a video in the account's favorite folders.
type Folderer interface {
	Folders(ctx context.Context, t Target) ([]Folder, error)
	SetFolders(ctx context.Context, t Target, add, remove []string) error
}

// FolderBrowser lists the folders of a feed whose Folders is set, and the
// videos in one of them.
type FolderBrowser interface {
	FeedFolders(ctx context.Context, feedID string) ([]Folder, error)
	FolderVideos(ctx context.Context, feedID, folderID, cursor string) (Page, error)
}

// Remover takes a video off a list of the account's, as 稍后再看 (a feed
// whose Queue is set).
type Remover interface {
	Remove(ctx context.Context, feedID, videoID string) error
}

// Saver keeps a video in the account's one list of favorites (收藏), for a
// platform without folders to choose.
type Saver interface {
	Save(ctx context.Context, t Target, save bool) error
}

// Follower follows an author.
type Follower interface {
	Follow(ctx context.Context, authorID string, follow bool) error
}

// Commenter comments on a video.
type Commenter interface {
	// PostComment comments on t, or replies to a comment when rootID is set.
	PostComment(ctx context.Context, t Target, rootID, parentID, text string) (Comment, error)
}

// Emote is an emoji a comment may write, for the picker: Code is what
// the words write it as, as [doge], and URL its picture.
type Emote struct {
	Code, URL string
}

// CommentEmoter lists the emoji comments may write, as the platform's
// comment box offers them.
type CommentEmoter interface {
	CommentEmotes(ctx context.Context) ([]Emote, error)
}

// CommentLiker likes a comment on a video, or takes the like back.
type CommentLiker interface {
	// LikeComment likes comment id under t; reply says it is a reply in a
	// comment's thread, not a comment of the video itself.
	LikeComment(ctx context.Context, t Target, id string, reply, like bool) error
}

// DanmakuSender flies danmaku over a video.
type DanmakuSender interface {
	// SendDanmaku flies text at the part's at.
	SendDanmaku(ctx context.Context, t Target, at time.Duration, text string) (Danmaku, error)
}

// FeedFilter is what a swipe feed skips: ads, rooms on air, 图文 posts.
type FeedFilter struct {
	Ads, Live, Albums bool
}

// DefaultFeedFilter skips ads and rooms on air, and keeps 图文 posts.
var DefaultFeedFilter = FeedFilter{Ads: true, Live: true}

// FeedFilterer is a platform whose swipe feed brings ads, rooms on air and
// 图文 posts among its videos, as Douyin's 推荐: it skips what the filter
// says (DefaultFeedFilter until told). A room kept is a Video with
// LiveRoom set.
type FeedFilterer interface {
	SetFeedFilter(f FeedFilter)
}

// ShownNoter is a platform whose swipe feed brings back videos already
// shown, as Douyin's 推荐: told of each one gone to, it leaves them out.
type ShownNoter interface {
	Shown(videoID string)
}

// Leveler is a platform whose streams can level their loudness (音量均衡),
// off until told: on macOS AVPlayer rebuilds a video's sound once the
// leveling goes on, some 0.4 s more before each video moves (measured on
// Douyin's 推荐, 2026-12: 0.50 s from ready to moving on, 0.07 s off).
type Leveler interface {
	SetLoudnessNorm(on bool)
}

// LinkResolver reads a pasted link or ID, as a BV id or a share link, as a
// video the Provider can open. The UI tries it before searching.
type LinkResolver interface {
	Resolve(input string) (videoID string, ok bool)
}

// VerifyRequired is a read the platform held back until the user passes
// its check (a captcha) on the platform's own page. Key says what to
// verify, for Verifier.
type VerifyRequired struct {
	Key string
}

func (*VerifyRequired) Error() string { return "需要先完成平台的验证" }

// Verifier passes a check a VerifyRequired asks: Verify brings the check
// up on the platform's page, which the UI shows meanwhile, and returns once
// the user passed it (nil) or not. The read held back can then be retried.
type Verifier interface {
	Verify(ctx context.Context, key string) error
}

// LoginCanceler is an Auth told when the user closes its login unfinished.
type LoginCanceler interface {
	CancelLogin()
}

// SeriesLoader is a platform whose Detail names a video's collection
// (Series) without its videos, which take a request of their own: the
// UI reads them when they are wanted, so that the video plays at once.
type SeriesLoader interface {
	SeriesItems(ctx context.Context, videoID string) ([]Video, error)
}

// AuthorHotLister is a platform that lists an uploader's videos most
// played first, as Bilibili's 最多播放. Without it the UI orders the
// videos it read by their likes.
type AuthorHotLister interface {
	AuthorHotVideos(ctx context.Context, authorID, cursor string) (Page, error)
}

// Swiper is a platform of short videos watched one after another, as
// Douyin's: the UI plays a list in one window that steps through it, rather
// than a window for each video.
type Swiper interface {
	Swipe()
}

// Auth is a platform's sign-in by QR code. Its session lasts across runs.
type Auth interface {
	Account() (Account, bool)
	LoginQR(ctx context.Context) (QR, error)
	PollQR(ctx context.Context, key string) (QRState, error)
	Logout(ctx context.Context) error
}

// LiveStream is a quality of a room on air as a feed brings it: its lines,
// the one to try first first, and the headers they want.
type LiveStream struct {
	Name    string
	URLs    []string
	Headers map[string]string
}
