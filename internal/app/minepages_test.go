package app

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

func TestDayOf(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.Local)
	for at, want := range map[time.Time]string{
		now.Add(-time.Hour): "今天",
		time.Date(2026, 12, 11, 23, 0, 0, 0, time.Local): "昨天",
		time.Date(2026, 12, 7, 1, 0, 0, 0, time.Local):   "近一周",
		time.Date(2026, 11, 20, 1, 0, 0, 0, time.Local):  "一个月内",
		time.Date(2025, 1, 1, 1, 0, 0, 0, time.Local):    "更早",
		{}: "更早",
	} {
		if got := dayOf(at, now); got != want {
			t.Errorf("dayOf(%v) = %s, want %s", at, got, want)
		}
	}
}

// The timeline heads each day once, and lays its videos out cols a row.
func TestTimelineRows(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.Local)
	today, yesterday := now.Add(-time.Hour), now.Add(-20*time.Hour)
	vs := []vod.Video{{Watched: today}, {Watched: today}, {Watched: today}, {Watched: yesterday}, {Watched: today}}
	rows := timelineRows(vs, 2, now)
	var got []string
	for _, r := range rows {
		if r.head != "" {
			got = append(got, r.head+":"+strconv.Itoa(r.n))
		} else {
			got = append(got, strconv.Itoa(r.from)+"-"+strconv.Itoa(r.to))
		}
	}
	want := "今天:3 0-2 2-3 昨天:2 3-5" // the last today, out of order, stays under 昨天
	if s := strings.Join(got, " "); s != want {
		t.Errorf("rows %s, want %s", s, want)
	}
}

func TestWatchedFrac(t *testing.T) {
	if f := watchedFrac(vod.Video{Duration: 100 * time.Second, Progress: 25 * time.Second}); f != 0.25 {
		t.Errorf("frac %v", f)
	}
	if f := watchedFrac(vod.Video{Duration: 100 * time.Second, Progress: -1}); f != 1 {
		t.Errorf("done %v", f)
	}
	if f := watchedFrac(vod.Video{}); f != 0 {
		t.Errorf("none %v", f)
	}
}

type mineVOD struct {
	vod.Provider
	id    string
	feeds []vod.Feed
}

func (p mineVOD) ID() string        { return p.id }
func (p mineVOD) Name() string      { return p.id }
func (p mineVOD) Feeds() []vod.Feed { return p.feeds }
func (mineVOD) FeedFolders(context.Context, string) ([]vod.Folder, error) {
	return nil, nil
}
func (mineVOD) FolderVideos(context.Context, string, string, string) (vod.Page, error) {
	return vod.Page{}, nil
}
func (mineVOD) Remove(context.Context, string, string) error { return nil }

type mineAuth struct{ vod.Auth }

func (mineAuth) Account() (vod.Account, bool) {
	return vod.Account{ID: "7", Name: "看片的人", VIP: true, Coins: 128}, true
}

// Each page of 我的 lays out as its own, under the account's head,
// without the network: a list read already and a shelf loaded.
func TestMinePagesDraw(t *testing.T) {
	now := time.Now()
	vs := []vod.Video{
		{ID: "a", Title: "一个很长很长的视频标题，长到要折成两行才放得下的那种", Author: vod.Author{Name: "UP 主甲"}, Duration: 10 * time.Minute, Progress: 3 * time.Minute, Watched: now.Add(-time.Hour), Views: 12345, Danmaku: 678, Likes: 23000, Pinned: true},
		{ID: "b", Title: "看完了的", Author: vod.Author{Name: "乙"}, Duration: 5 * time.Minute, Progress: -1, Watched: now.Add(-2 * time.Hour), Likes: 99},
		{ID: "c", Title: "昨天看的", Author: vod.Author{Name: "丙"}, Duration: 90 * time.Second, Watched: now.Add(-26 * time.Hour)},
		{ID: "d", Title: "很早以前", Author: vod.Author{Name: "丁"}, Duration: time.Hour, Progress: 50 * time.Minute, Watched: now.AddDate(0, -3, 0)},
	}
	filled := func(portrait bool) *videoList {
		l := fixedList(vs)
		l.portrait = portrait
		return l
	}
	for _, tc := range []struct {
		name, id string
		f        vod.Feed
	}{
		{"timeline", "bilibili", vod.Feed{ID: "history", Name: "历史", NeedsLogin: true, Group: "我的", Timeline: true}},
		{"queue", "bilibili", vod.Feed{ID: "later", Name: "稍后再看", NeedsLogin: true, Group: "我的", Queue: true}},
		{"shelf", "bilibili", vod.Feed{ID: "fav", Name: "收藏", NeedsLogin: true, Group: "我的", Folders: vod.FoldersOnly}},
		{"portrait", "douyin", vod.Feed{ID: "posts", Name: "作品", NeedsLogin: true, Group: "我的", Portrait: true}},
		{"saved", "douyin", vod.Feed{ID: "saved", Name: "收藏", NeedsLogin: true, Group: "我的", Portrait: true, Folders: vod.FoldersToo}},
	} {
		st := &vodState{p: mineVOD{id: tc.id, feeds: []vod.Feed{tc.f}}, auth: mineAuth{}, feeds: map[string]*videoList{}}
		st.feeds[tc.f.ID] = filled(tc.f.Portrait)
		m := st.mineOf()
		m.as = "7"
		m.profile = &vod.Profile{Author: vod.Author{ID: "7"}, Sign: "签名写在这里", Level: 6, Fans: 1234, Following: 56, Likes: 78900, Videos: 12}
		sh := st.shelf(tc.f.ID)
		sh.loaded = true
		sh.folders = []vod.Folder{{ID: "1", Title: "默认收藏夹", Count: 42, Private: true}, {ID: "2", Title: "学习", Count: 7}, {ID: "3", Title: "抖音的", Count: -1}}
		if tc.name == "saved" {
			sh.seg = 1
		}
		p := &platform{id: tc.id, name: tc.id, vod: st}
		a := &App{}
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(appTheme)
			ui.Column(c).Fill().Background(appTheme.Background).Children(func() {
				a.mineHeader(c, p)
				if !a.mineFeedView(c, st, tc.f) {
					a.videoGrid(c, st, st.list(tc.f))
				}
			})
		}, 1180, 760)
		for range 6 {
			tt.Frame()
			tt.Advance(100 * time.Millisecond)
		}
		shotTo(t, tt, "mine-"+tc.name+".png")
	}
}
