package dyvod

import (
	"context"
	"errors"
	"testing"

	"myvideo/internal/dy"
	"myvideo/internal/vod"
)

// A comment's like goes to Douyin as its level: a comment, or a reply.
func TestLikeComment(t *testing.T) {
	f := &fake{}
	f.liked = map[string]bool{}
	p := newProvider(f)
	ctx := context.Background()
	tg := vod.Target{VideoID: "v1"}
	if err := p.LikeComment(ctx, tg, "c1", false, true); !errors.Is(err, vod.ErrLoginRequired) {
		t.Fatalf("signed out: %v", err)
	}
	p.signed = true
	if err := p.LikeComment(ctx, tg, "c1", false, true); err != nil || !f.liked["comment v1/c1 reply=false"] {
		t.Fatalf("like a comment: %v %v", err, f.liked)
	}
	if err := p.LikeComment(ctx, tg, "r1", true, false); err != nil {
		t.Fatal(err)
	}
	if on, ok := f.liked["comment v1/r1 reply=true"]; !ok || on {
		t.Fatalf("take back a reply's like: %v", f.liked)
	}
}

func TestCommentLikedMapped(t *testing.T) {
	cs := comments([]dy.Comment{{ID: "a", Likes: 3, Liked: true}, {ID: "b"}})
	if !cs[0].Liked || cs[0].Likes != 3 || cs[1].Liked {
		t.Fatalf("comments %+v", cs)
	}
}
