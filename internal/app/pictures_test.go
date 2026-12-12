package app

import "testing"

func TestSized(t *testing.T) {
	for _, tc := range []struct {
		url  string
		side int
		want string
	}{
		{"https://i0.hdslb.com/bfs/archive/a.jpg", 480, "https://i0.hdslb.com/bfs/archive/a.jpg@480w_480h"},
		{"https://i0.hdslb.com/bfs/archive/a.jpg", 0, "https://i0.hdslb.com/bfs/archive/a.jpg"},
		{"https://i0.hdslb.com/bfs/face/a.jpg@100w.png", 480, "https://i0.hdslb.com/bfs/face/a.jpg@100w.png"},
		{"https://i0.hdslb.com/bfs/archive/a.jpg?x=1", 480, "https://i0.hdslb.com/bfs/archive/a.jpg?x=1"},
		{"https://live-cover.msstatic.com/huyalive/a.jpg", 480, "https://live-cover.msstatic.com/huyalive/a.jpg?x-oss-process=image/resize,m_lfit,w_480,h_480"},
		{"https://live-cover.msstatic.com/huyalive/a.jpg?x-oss-process=style/w338_h190&", 480, "https://live-cover.msstatic.com/huyalive/a.jpg?x-oss-process=style/w338_h190&"},
		{"https://p3-pc-sign.douyinpic.com/a.jpeg", 480, "https://p3-pc-sign.douyinpic.com/a.jpeg"},
	} {
		if got := sized(tc.url, tc.side); got != tc.want {
			t.Errorf("sized(%q, %d) = %q, want %q", tc.url, tc.side, got, tc.want)
		}
	}
}
