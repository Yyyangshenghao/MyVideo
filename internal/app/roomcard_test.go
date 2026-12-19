package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/site"
)

// A room's card, as a video's: its heat at the foot of the cover on the
// left and its area on the right, over the cover's shade rather than on
// chips at its corners; 未开播 there off air; its title clear of the cover.
func TestRoomCardLayout(t *testing.T) {
	a := linkApp()
	a.sites = map[string]*siteState{}
	s := a.platforms[0].live
	l := newRoomList(nil)
	for _, r := range []site.Room{
		{ID: "1", Title: "直播的标题", User: "主播甲", Online: 5213660, Area: "英雄联盟"},
		{ID: "2", Title: "下播的标题", User: "主播乙", Offline: true, Area: "户外"},
	} {
		l.seen[r.ID] = true
		l.items = append(l.items, r)
	}
	l.page, l.more, l.readAt = 1, false, time.Now()
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appTheme).Fill().Children(func() { a.rooms(c, s, l) })
	}, 1000, 600)
	tt.Frame()
	find := func(s string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(s)
		if !ok {
			t.Fatalf("%q not shown", s)
		}
		return r
	}
	heat, area, user := find("521.4万"), find("英雄联盟"), find("主播甲")
	if area.X <= heat.X+heat.W || absf(area.Y-heat.Y) > 2 {
		t.Errorf("area %v not on the heat's line, to its right %v", area, heat)
	}
	coverBottom := heat.Y + heat.H + 6 // they sit 6 above the cover's foot
	// The title's line, above the owner's, is roomCoverGap under the cover.
	if top := user.Y - 20; top < coverBottom+roomCoverGap-1 {
		t.Errorf("title at %v, under the cover's foot %v by less than %v", top, coverBottom, roomCoverGap)
	}
	off, offArea := find("未开播"), find("户外")
	if absf(off.Y-heat.Y) > 2 || offArea.X <= off.X+off.W {
		t.Errorf("off air: 未开播 %v and area %v not as a live one's heat and area", off, offArea)
	}
}

func absf(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
