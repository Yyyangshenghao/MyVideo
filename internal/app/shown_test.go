package app

import (
	"context"
	"slices"
	"testing"

	"myvideo/internal/vod"
)

// notingVOD notes what it is told was shown.
type notingVOD struct {
	waitingVOD
	shown *[]string
}

// Detail comes only as its asker gives up: the video is still loading.
func (notingVOD) Detail(ctx context.Context, _ string) (*vod.Detail, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func (n notingVOD) Shown(id string) { *n.shown = append(*n.shown, id) }

// A video swiped to is told as shown at once, though it has not loaded,
// and those of the list not gone to are not.
func TestSwipeTellsShown(t *testing.T) {
	vw, _ := parkableWindow(t)
	var shown []string
	vw.st.p = notingVOD{waitingVOD{hudVOD{id: "douyin"}}, &shown}
	vw.swipe.list = fixedList([]vod.Video{{ID: "v1"}, {ID: "v2"}, {ID: "v3"}, {ID: "v4"}})
	vw.swipe.closeWarm()
	vw.show(1)
	vw.show(2)
	if !slices.Equal(shown, []string{"v2", "v3"}) {
		t.Fatalf("told %v, want v2 and v3", shown)
	}
}
