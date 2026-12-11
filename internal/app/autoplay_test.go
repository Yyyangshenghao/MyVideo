package app

import (
	"bytes"
	"image/png"
	"testing"

	"myvideo/internal/vod"
)

func TestNextVideo(t *testing.T) {
	series := []vod.Video{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	related := []vod.Video{{ID: "c"}, {ID: "r"}}
	for _, tc := range []struct {
		mode, cur string
		series    []vod.Video
		want      string
	}{
		{"", "a", series, "b"},
		{autoplaySeries, "b", series, "c"},
		{autoplaySeries, "c", series, ""},
		{autoplayRelated, "c", series, "r"},
		{autoplayRelated, "x", nil, "c"},
		{autoplayStop, "a", series, ""},
	} {
		a := &App{autoplay: tc.mode}
		vw := &videoWindow{app: a, video: vod.Video{ID: tc.cur}, detail: &vod.Detail{SeriesItems: tc.series},
			related: related, relLoaded: true}
		got := ""
		if v, _ := vw.nextVideo(); v != nil {
			got = v.ID
		}
		if got != tc.want {
			t.Errorf("%q after %s: next = %q, want %q", tc.mode, tc.cur, got, tc.want)
		}
	}
}

func TestFileName(t *testing.T) {
	for in, want := range map[string]string{
		`a/b:c*d?"e"<f>|g`: "a b c d e f g",
		"  多  空格\n换行 ":     "多 空格 换行",
		"一二三四五六七八九十一二三四五六七八九十一二三四五六七八九十一二三四五六七八九十多出来": "一二三四五六七八九十一二三四五六七八九十一二三四五六七八九十一二三四五六七八九十",
	} {
		if got := fileName(in); got != want {
			t.Errorf("fileName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTrayIcon(t *testing.T) {
	img, err := png.Decode(bytes.NewReader(trayIcon()))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 32 || b.Dy() != 32 {
		t.Fatalf("size %v", b)
	}
	opaque := 0
	for y := range 32 {
		for x := range 32 {
			if _, _, _, a := img.At(x, y).RGBA(); a > 0xF000 {
				opaque++
			}
		}
	}
	if opaque < 80 || opaque > 600 {
		t.Errorf("%d opaque pixels: no mark, or a filled square", opaque)
	}
	if _, _, _, a := img.At(16, 16).RGBA(); a == 0 {
		t.Error("the play mark is missing")
	}
}
