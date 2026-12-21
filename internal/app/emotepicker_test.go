package app

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myvideo/internal/vod"
)

// A panel is read once; a read that failed is tried again only a while
// on; what is sent from here gets the pictures of the emoji it names.
func TestEmotePanelReads(t *testing.T) {
	var q mainQueue
	var reads atomic.Int32
	fail := true
	fetch := func(context.Context) ([]emoteItem, error) {
		reads.Add(1)
		if fail {
			return nil, errors.New("down")
		}
		return []emoteItem{{"[赞]", "u/zan"}, {"[捂脸]", "u/wl"}}, nil
	}
	p := &emotePanel{}
	p.want(fetch, q.update)
	q.wait()
	if p.loading() || len(p.items) != 0 || p.failed.IsZero() {
		t.Fatalf("after a failed read: %+v", p)
	}
	p.want(fetch, q.update) // just failed: not again yet
	if reads.Load() != 1 || p.loading() {
		t.Fatalf("read again at once: %d", reads.Load())
	}
	fail, p.failed = false, time.Now().Add(-emoteRetry)
	p.want(fetch, q.update)
	q.wait()
	p.want(fetch, q.update) // read: never again
	if reads.Load() != 2 || len(p.items) != 2 {
		t.Fatalf("reads %d, items %+v", reads.Load(), p.items)
	}
	if m := p.emotesIn("好[赞][赞]"); len(m) != 1 || m["[赞]"] != "u/zan" {
		t.Errorf("emotesIn %v", m)
	}
	if m := (*emotePanel)(nil).emotesIn("[赞]"); m != nil {
		t.Errorf("no panel: %v", m)
	}
}

// A read whose answer never comes (the window that asked closed, its
// Update dropping it) does not leave the panel, shared by the platform's
// windows, loading for ever: it is read again after emoteReadFor.
func TestEmotePanelReadDropped(t *testing.T) {
	var reads atomic.Int32
	fetch := func(context.Context) ([]emoteItem, error) {
		reads.Add(1)
		return []emoteItem{{"[赞]", "u/zan"}}, nil
	}
	drop := func(func()) {}
	p := &emotePanel{}
	p.want(fetch, drop)
	for i := 0; i < 200 && reads.Load() == 0; i++ {
		time.Sleep(5 * time.Millisecond)
	}
	if !p.loading() {
		t.Fatal("not loading while read")
	}
	p.loadingAt = time.Now().Add(-emoteReadFor)
	if p.loading() {
		t.Fatal("still loading, its answer long dropped")
	}
	var q mainQueue
	p.want(fetch, q.update)
	q.wait()
	if reads.Load() != 2 || len(p.items) != 1 || p.loading() {
		t.Errorf("reads %d, items %+v, loading %v", reads.Load(), p.items, p.loading())
	}
}

// emoterVOD is a platform whose comments write emoji.
type emoterVOD struct{ commenterVOD }

func (emoterVOD) CommentEmotes(context.Context) ([]vod.Emote, error) {
	return []vod.Emote{{Code: "[赞]", URL: "u/zan"}, {Code: "[捂脸]", URL: "u/wl"}}, nil
}

// By the comment field, the picker opens the platform's emoji; one clicked
// is written at the end of the comment.
func TestCommentEmotePicker(t *testing.T) {
	var q mainQueue
	delete(emotePanels, "comment/douyin")
	vw := &videoWindow{app: &App{}, st: &vodState{p: emoterVOD{commenterVOD{fakeVOD{id: "douyin"}}}, auth: &fakeAuth{in: true}}, post: q.update}
	tt := ui.NewTester(func(c *ui.Context) {
		q.run()
		ui.Themed(c, appTheme).Fill().Children(func() {
			ui.Column(c).Fill().Children(func() {
				ui.Spacer(c)
				vw.composer(c)
			})
		})
	}, 420, 500)
	tt.Frame()
	vw.ix.draft = "好看"
	if err := tt.Click("表情"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 200 && len(emotePanelFor("comment/douyin").items) == 0; i++ {
		time.Sleep(5 * time.Millisecond)
		tt.Frame()
	}
	tt.Frame()
	if err := tt.Click("[捂脸]"); err != nil {
		t.Fatalf("%v among %q", err, tt.Texts())
	}
	tt.Frame()
	if vw.ix.draft != "好看[捂脸]" {
		t.Errorf("draft %q", vw.ix.draft)
	}
}
