package app

import (
	"fmt"
	"path/filepath"
	"testing"
)

// Each platform keeps its own queries, rooms and videos apart, in
// searches.json; going back to a query shows what it found, not a search anew.
func TestPlatformSearches(t *testing.T) {
	a := linkApp()
	a.sites = map[string]*siteState{}
	path := filepath.Join(t.TempDir(), "searches.json")
	a.searchLog = loadSearchLog(path)
	huya, bili := a.platforms[0], a.platforms[1]

	a.searchNow(bili, false, "lol")
	first := bili.vod.search
	a.searchNow(bili, false, "dota")
	a.searchNow(bili, true, "lpl")
	a.searchNow(huya, true, "lol")
	if bili.page != bili.pageCount() || !bili.liveSearch || huya.page != huya.pageCount() {
		t.Fatalf("搜索 not shown: bili page %d live %v, huya page %d", bili.page, bili.liveSearch, huya.page)
	}
	for key, want := range map[string]string{"bilibili/video": "[dota lol]", "bilibili/live": "[lpl]", "huya/live": "[lol]"} {
		if got := fmt.Sprint(a.searchLog.list(key)); got != want {
			t.Errorf("%s = %s, want %s", key, got, want)
		}
	}

	a.showSearchOf(bili, false, "lol")
	if bili.vod.search != first || bili.vod.searched != "lol" || fmt.Sprint(a.searchLog.list("bilibili/video")) != "[lol dota]" {
		t.Fatal("going back to lol searched anew")
	}
	a.searchNow(bili, false, "lol")
	if bili.vod.search == first {
		t.Fatal("searching lol again kept the old results")
	}

	a.forgetSearch(bili, false, "lol") // the one showing: back to before a search, not on to dota
	if bili.vod.searched != "" || fmt.Sprint(a.searchLog.list("bilibili/video")) != "[dota]" {
		t.Fatalf("after forgetting lol: showing %q, kept %v", bili.vod.searched, a.searchLog.list("bilibili/video"))
	}

	b := loadSearchLog(path)
	if fmt.Sprint(b.list("bilibili/video"), b.list("bilibili/live"), b.list("huya/live")) != "[dota] [lpl] [lol]" {
		t.Fatalf("searches.json = %v", b.queries)
	}

	a.clearSearches(bili, true)
	if a.searchLog.list("bilibili/live") != nil || a.state(bili.live).search != nil || a.searchLog.list("huya/live") == nil {
		t.Fatal("clearing bilibili's rooms cleared the wrong ones")
	}
}
