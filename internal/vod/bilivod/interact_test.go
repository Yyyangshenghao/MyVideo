package bilivod

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"myvideo/internal/bili"
	"myvideo/internal/vod"
)

// writeFake records the account's writes the provider passes on.
type writeFake struct {
	*fake
	rel        bili.VideoRelation
	following  bool
	relErr     error
	bvid       string
	mid        int64
	follow     bool
	root, par  int64
	text       string
	aid, cid   int64
	at         time.Duration
	color      uint32
	mode       int
	folders    []bili.FavFolder
	folderAID  int64
	pgcType    int
	pgcPage    int
	pgcMore    bool
	pgcSeasons []bili.PGCSeason
}

func (f *writeFake) VideoRelation(_ context.Context, bvid string) (bili.VideoRelation, error) {
	f.bvid = bvid
	return f.rel, nil
}
func (f *writeFake) AuthorRelation(_ context.Context, mid int64) (bool, error) {
	f.mid = mid
	return f.following, f.relErr
}
func (f *writeFake) TripleVideo(_ context.Context, bvid string) (bili.VideoRelation, error) {
	f.bvid = bvid
	return bili.VideoRelation{Liked: true, Coins: 2, Favorited: true}, nil
}
func (f *writeFake) FavFolders(_ context.Context, aid int64) ([]bili.FavFolder, error) {
	f.folderAID = aid
	return f.folders, nil
}
func (f *writeFake) FollowAuthor(_ context.Context, mid int64, follow bool) error {
	f.mid, f.follow = mid, follow
	return nil
}
func (f *writeFake) PostComment(_ context.Context, aid, root, parent int64, text string) (bili.Comment, error) {
	f.aid, f.root, f.par, f.text = aid, root, parent, text
	return bili.Comment{RPID: 99, Content: text}, nil
}
func (f *writeFake) SendDanmaku(_ context.Context, aid, cid int64, at time.Duration, text string, color uint32, mode int) (int64, error) {
	f.aid, f.cid, f.at, f.text, f.color, f.mode = aid, cid, at, text, color, mode
	return 1, nil
}
func (f *writeFake) PGCIndex(_ context.Context, typ, page int) ([]bili.PGCSeason, bool, error) {
	f.pgcType, f.pgcPage = typ, page
	return f.pgcSeasons, f.pgcMore, nil
}

// ep2 is the second episode of season(), as the player targets it.
var ep2 = vod.Target{VideoID: "ss33", PartID: "ep102:2002"}

func TestWritesNeedLogin(t *testing.T) {
	p := newProvider(&writeFake{fake: &fake{season: season()}})
	ctx := context.Background()
	for name, err := range map[string]error{
		"relation": func() error { _, err := p.Relation(ctx, ep2); return err }(),
		"coin":     p.Coin(ctx, ep2, 1, false),
		"triple":   func() error { _, err := p.Triple(ctx, ep2); return err }(),
		"folders":  func() error { _, err := p.Folders(ctx, ep2); return err }(),
		"set":      p.SetFolders(ctx, ep2, []string{"1"}, nil),
		"follow":   p.Follow(ctx, "5", true),
		"comment":  func() error { _, err := p.PostComment(ctx, ep2, "", "", "x"); return err }(),
		"danmaku":  func() error { _, err := p.SendDanmaku(ctx, ep2, 0, "x"); return err }(),
	} {
		if !errors.Is(err, vod.ErrLoginRequired) {
			t.Errorf("%s signed out: %v", name, err)
		}
	}
}

func TestWrites(t *testing.T) {
	f := &writeFake{fake: &fake{loggedIn: true, season: season()}, rel: bili.VideoRelation{Liked: true, Coins: 1},
		folders: []bili.FavFolder{{ID: 7, Title: "默认", Count: 3, Contains: true}}}
	p := newProvider(f)
	ctx := context.Background()

	rel, err := p.Relation(ctx, ep2)
	if err != nil || f.bvid != "BVep2" || !rel.Liked || rel.Coins != 1 || rel.Following {
		t.Errorf("relation %+v %v (bvid %q)", rel, err, f.bvid)
	}
	if err := p.Coin(ctx, ep2, 2, true); err != nil || f.coins != 2 {
		t.Errorf("coin: %d %v", f.coins, err)
	}
	if err := p.Coin(ctx, ep2, 0, true); err == nil {
		t.Error("0 coins taken")
	}
	if rel, err := p.Triple(ctx, ep2); err != nil || rel != (vod.Relation{Liked: true, Coins: 2, Favorited: true}) {
		t.Errorf("triple %+v %v", rel, err)
	}
	fs, err := p.Folders(ctx, ep2)
	if err != nil || f.folderAID != 1002 || !reflect.DeepEqual(fs, []vod.Folder{{ID: "7", Title: "默认", Count: 3, Contains: true}}) {
		t.Errorf("folders %+v %v (aid %d)", fs, err, f.folderAID)
	}
	if err := p.SetFolders(ctx, ep2, []string{"x"}, nil); err == nil {
		t.Error("a folder not a number taken")
	}
	if err := p.Follow(ctx, "5", false); err != nil || f.mid != 5 || f.follow {
		t.Errorf("follow %d %v %v", f.mid, f.follow, err)
	}
	if err := p.Follow(ctx, "up", true); err == nil {
		t.Error("an uploader not a number taken")
	}

	// A reply to a root comment with no parent answers the root.
	c, err := p.PostComment(ctx, ep2, "10", "", "好")
	if err != nil || f.aid != 1002 || f.root != 10 || f.par != 10 || c.ID != "99" {
		t.Errorf("comment %+v %v (aid %d root %d parent %d)", c, err, f.aid, f.root, f.par)
	}
	if _, err := p.PostComment(ctx, ep2, "10", "11", "好"); err != nil || f.par != 11 {
		t.Errorf("reply parent %d %v", f.par, err)
	}

	d, err := p.SendDanmaku(ctx, ep2, 3*time.Second, "弹")
	if err != nil || f.aid != 1002 || f.cid != 2002 || f.at != 3*time.Second || f.color != 0xFFFFFF || f.mode != 1 {
		t.Errorf("danmaku sent aid %d cid %d at %v color %x mode %d: %v", f.aid, f.cid, f.at, f.color, f.mode, err)
	}
	if d.Text != "弹" || d.At != 3*time.Second || d.Color != 0xFFFFFF {
		t.Errorf("danmaku shown %+v", d)
	}
}

// 关注 stays unknown, not an error, when its own request fails.
func TestRelationFollowingUnknown(t *testing.T) {
	f := &writeFake{fake: &fake{loggedIn: true, detail: bili.VideoDetail{Video: bili.Video{BVID: "BV1", AID: 1, Owner: bili.Author{MID: 8}}}}, relErr: errors.New("x"), following: true}
	p := newProvider(f)
	if _, err := p.Detail(context.Background(), "BV1"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Relation(context.Background(), vod.Target{VideoID: "BV1"}); err != nil || f.mid != 8 {
		t.Errorf("relation: %v (mid %d)", err, f.mid)
	}
}

func TestPGCFeed(t *testing.T) {
	f := &writeFake{fake: &fake{}, pgcMore: true, pgcSeasons: []bili.PGCSeason{
		{SeasonID: 33, Title: "番", Cover: "c", IndexShow: "全12话", Score: "9.5", Badge: "独家"},
		{SeasonID: 0, Title: "无"},
	}}
	p := newProvider(f)
	pg, err := p.Feed(context.Background(), pgcFeedPrefix+"4", "2")
	if err != nil || f.pgcType != 4 || f.pgcPage != 2 || pg.Next != "3" || len(pg.Videos) != 1 {
		t.Fatalf("page %+v %v (type %d page %d)", pg, err, f.pgcType, f.pgcPage)
	}
	if v := pg.Videos[0]; v.ID != "ss33" || v.Reason != "全12话" || v.Score != "9.5" || v.PubText != "独家" {
		t.Errorf("video %+v", v)
	}
	if _, err := p.Feed(context.Background(), pgcFeedPrefix+"x", ""); err == nil {
		t.Error("a bad pgc feed taken")
	}
}

func TestSeasonTags(t *testing.T) {
	s := season()
	s.SeasonType, s.Areas, s.Score = "番剧", "日本", "9.8"
	s.Episodes[0].Badge = "会员"
	p := newProvider(&fake{season: s})
	d, err := p.Detail(context.Background(), "ss33")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(d.Tags, []string{"番剧", "日本", "9.8分"}) {
		t.Errorf("tags %q", d.Tags)
	}
	if d.Parts[0].Title != "1（会员）" {
		t.Errorf("badge part %q", d.Parts[0].Title)
	}
	s.Areas, s.Score = "", ""
	if d, _ := newProvider(&fake{season: s}).Detail(context.Background(), "ss33"); d.Tags != nil {
		t.Errorf("no areas nor score: tags %q", d.Tags)
	}
}

type commentLikeFake struct {
	*writeFake
	aid, rpid int64
	like      bool
}

func (f *commentLikeFake) LikeComment(_ context.Context, aid, rpid int64, like bool) error {
	f.aid, f.rpid, f.like = aid, rpid, like
	return nil
}

// A comment's like goes to the video the part plays, by its rpid.
func TestLikeComment(t *testing.T) {
	f := &commentLikeFake{writeFake: &writeFake{fake: &fake{season: season()}}}
	p := newProvider(f)
	ctx := context.Background()
	if err := p.LikeComment(ctx, ep2, "7", false, true); !errors.Is(err, vod.ErrLoginRequired) {
		t.Fatalf("signed out: %v", err)
	}
	f.loggedIn = true
	if err := p.LikeComment(ctx, ep2, "7", true, true); err != nil || f.aid != 1002 || f.rpid != 7 || !f.like {
		t.Fatalf("like: %v (aid %d rpid %d like %v)", err, f.aid, f.rpid, f.like)
	}
	if err := p.LikeComment(ctx, ep2, "x", false, true); err == nil {
		t.Error("a comment not a number taken")
	}
	if c := comment(bili.Comment{RPID: 1, Likes: 2, Liked: true}); !c.Liked || c.Likes != 2 {
		t.Errorf("mapped %+v", c)
	}
}
