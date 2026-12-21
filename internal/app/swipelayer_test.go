package app

import (
	"testing"

	"myvideo/internal/media"
	"myvideo/internal/vod"
)

// layerLive is a fakeLive that makes layers, counting them.
type layerLive struct {
	fakeLive
	layers int
}

func (l *layerLive) NewLayer() (*media.Layer, error) {
	l.layers++
	return &media.Layer{}, nil
}

// A video opened ahead has its layer made as it comes in, not as the swipe
// hands it over: made then, it held the main thread a frame or more, and
// the swipe stuck.
func TestReadyVideoMakesItsLayerAhead(t *testing.T) {
	live := &layerLive{}
	pl := &streamPlayer{live: live, native: true, vod: true}
	r := &readyVideo{}
	d := &vod.Detail{Video: vod.Video{ID: "1"}, Parts: []vod.Part{{ID: "1"}}}
	r.opened(d, vod.Stream{}, pl, 0)
	if live.layers != 1 || pl.layer == nil {
		t.Fatalf("layers made ahead: %d, layer %v", live.layers, pl.layer)
	}
	if r.pl != pl || r.failed {
		t.Errorf("ready %+v", r)
	}
	pl.enableNative() // as the stage shows it
	if live.layers != 1 {
		t.Errorf("layer made again at handover: %d", live.layers)
	}

	failed := &readyVideo{}
	failed.opened(nil, vod.Stream{}, nil, 0)
	if !failed.failed || failed.pl != nil {
		t.Errorf("failed %+v", failed)
	}
}
