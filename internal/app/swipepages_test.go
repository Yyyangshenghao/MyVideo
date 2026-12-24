package app

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// openingVOD is hudVOD whose videos stay opening.
type openingVOD struct{ playedVOD }

func (openingVOD) Detail(ctx context.Context, _ string) (*vod.Detail, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// The swipe page goes to the next video by the button on its own stage:
// the list moves on as that stage builds, which must not build another
// on the next page in the same pass (a ui.Handle bound twice panics).
func TestSwipeNextByButton(t *testing.T) {
	a := &App{}
	st := &vodState{p: openingVOD{playedVOD{hudVOD{id: "douyin"}}}}
	l := fixedList([]vod.Video{{ID: "v1", Title: "一"}, {ID: "v2", Title: "二"}, {ID: "v3", Title: "三"}})
	sw := &swipePane{a: a, st: st, list: l}
	q := &swipeQueue{list: l, ready: map[string]*readyVideo{}}
	vw := &videoWindow{app: a, st: st, key: "k", video: l.items[0], embed: sw, volume: 1, speed: 1, swipe: q,
		detail: &vod.Detail{Video: l.items[0]}, player: fakePlayer(true), ctx: context.Background()}
	sw.vw = vw
	defer vw.stop()
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme)
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() { sw.pages(c, true) })
	}, hudTestW, 720)
	settled(tt)
	tt.Move(300, 300)
	settled(tt)
	for want := 1; want <= 2; want++ {
		if err := tt.Click("下一条（↓）"); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		tt.Move(300, float32(300+want))
		settled(tt)
		if q.idx != want || vw.video.ID != l.items[want].ID {
			t.Fatalf("at %d, playing %s; want %d", q.idx, vw.video.ID, want)
		}
	}
	if err := tt.Click("上一条（↑）"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if q.idx != 1 {
		t.Errorf("back at %d, want 1", q.idx)
	}
}
