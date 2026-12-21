package app

import (
	"testing"

	"myvideo/internal/vod"
)

func TestPreferredQuality(t *testing.T) {
	dy := vod.Stream{Quality: vod.Quality{Name: "智能"}, Qualities: []vod.Quality{
		{ID: 0, Name: "智能"}, {ID: 1, Name: "2K"}, {ID: 2, Name: "1080P"}, {ID: 3, Name: "720P"}, {ID: 4, Name: "540P"}}}
	bili := vod.Stream{Quality: vod.Quality{ID: 80, Name: "1080P 高清"}, Qualities: []vod.Quality{
		{ID: 120, Name: "4K 超清"}, {ID: 112, Name: "1080P 高码率"}, {ID: 80, Name: "1080P 高清"}, {ID: 64, Name: "720P 准高清"}, {ID: 32, Name: "480P 标清"}}}
	low := vod.Stream{Quality: vod.Quality{Name: "智能"}, Qualities: []vod.Quality{{ID: 0, Name: "智能"}, {ID: 1, Name: "1080P"}}}
	for _, tc := range []struct {
		s    vod.Stream
		pref string
		id   int
		ok   bool
	}{
		{dy, "1080P", 2, true},
		{dy, "最高", 1, true},
		{dy, "720P", 3, true},
		{dy, "智能", 0, false},
		{bili, "最高", 0, false}, // already the finest the account may watch
		{bili, "1080P", 0, false},
		{bili, "720P", 64, true},
		{low, "720P", 1, true}, // nothing that low: the least there is
	} {
		id, ok := preferredQuality(tc.s, tc.pref)
		if id != tc.id || ok != tc.ok {
			t.Errorf("%v %q: got %d %v, want %d %v", tc.s.Quality, tc.pref, id, ok, tc.id, tc.ok)
		}
	}
}

func TestQualityForPlatform(t *testing.T) {
	a := &App{platforms: []*platform{{id: "douyin"}}}
	a.applyPrefs(prefs{Quality: map[string]string{"douyin": "最高", "bilibili": "乱写"}})
	if q := a.qualityFor("douyin"); q != "最高" {
		t.Errorf("douyin: %q", q)
	}
	if q := a.qualityFor("bilibili"); q != defaultQualities[0] {
		t.Errorf("bilibili: %q", q)
	}
	a.applyPrefs(prefs{})
	if q := a.qualityFor("douyin"); q != "智能" { // unset: Douyin's own pick, as MyDouyin
		t.Errorf("douyin unset: %q", q)
	}
}
