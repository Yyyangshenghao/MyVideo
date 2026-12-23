package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The time over the progress at its right end, under the pointer, comes up
// clear of the rail's last count.
func TestRailClearOfSeekTime(t *testing.T) {
	for _, h := range []int{600, 720} { // small icons and large
		sc := videoScenario(t, "抖音刷视频", true, false, false)
		tt := ui.NewTester(sc.view, sc.w, h)
		tt.Move(400, 300)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		bar, ok := tt.Find("进度")
		if !ok {
			t.Fatal("no progress")
		}
		tt.Move(bar.X+bar.W-1, bar.Y+bar.H/2)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		shotTo(t, tt, "rail-seek-time.png")
		tip, ok := tt.Find("5:00")
		if !ok {
			t.Fatalf("no time over the progress: %v", tt.Texts())
		}
		share, ok := tt.Find("分享：复制链接")
		if !ok {
			t.Fatal("no share on the rail")
		}
		if share.Y+share.H > tip.Y {
			t.Errorf("stage %d high: the share, down to %v, is over the time from %v", h, share.Y+share.H, tip.Y)
		}
	}
}
