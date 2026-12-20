// Sitecheck calls a site's API from the command line, to see that it still
// answers as MyVideo expects:
//
//	go run ./cmd/sitecheck huya             # categories and recommended rooms
//	go run ./cmd/sitecheck huya search 英雄联盟
//	go run ./cmd/sitecheck huya room 660000  # detail, qualities, stream
//	go run ./cmd/sitecheck huya danmaku 660000  # the room's chat for 20s
//	SITECHECK_DOUYIN_DIR=<copy of a profile> go run ./cmd/sitecheck douyin danmaku <web_rid>
//	go run ./cmd/sitecheck huya follow       # the signed-in app account's followed rooms
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"myvideo/internal/site"
	"myvideo/internal/sites"
	"myvideo/internal/vod/dyvod"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: sitecheck <site> [search <keyword> | room <id> | danmaku <id> | follow]")
		os.Exit(2)
	}
	s := sites.ByID(os.Args[1])
	if s == nil {
		fmt.Fprintln(os.Stderr, "unknown site:", os.Args[1])
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	var err error
	switch {
	case len(os.Args) >= 4 && os.Args[2] == "search":
		err = search(ctx, s, os.Args[3])
	case len(os.Args) >= 4 && os.Args[2] == "room":
		err = room(ctx, s, os.Args[3])
	case len(os.Args) >= 4 && os.Args[2] == "danmaku":
		err = danmaku(ctx, s, os.Args[3])
	case len(os.Args) >= 3 && os.Args[2] == "follow":
		err = follow(ctx, s)
	default:
		err = overview(ctx, s)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func overview(ctx context.Context, s site.Site) error {
	cats, err := s.Categories(ctx)
	if err != nil {
		return fmt.Errorf("categories: %w", err)
	}
	fmt.Printf("%d categories\n", len(cats))
	for i, c := range cats {
		if i == 4 {
			break
		}
		fmt.Printf("  %s (%s): %d areas\n", c.Name, c.ID, len(c.Children))
	}
	if len(cats) > 0 && len(cats[0].Children) > 0 {
		sub := cats[0].Children[0]
		p, err := s.CategoryRooms(ctx, sub, 1)
		if err != nil {
			return fmt.Errorf("area %s: %w", sub.Name, err)
		}
		fmt.Printf("area %s: %d rooms, more=%v\n", sub.Name, len(p.Rooms), p.HasMore)
		printRooms(p.Rooms, 3)
	}
	p, err := s.Recommend(ctx, 1)
	if err != nil {
		return fmt.Errorf("recommend: %w", err)
	}
	fmt.Printf("recommend: %d rooms, more=%v\n", len(p.Rooms), p.HasMore)
	printRooms(p.Rooms, 5)
	return nil
}

func search(ctx context.Context, s site.Site, kw string) error {
	p, err := s.Search(ctx, kw, 1)
	if err != nil {
		return err
	}
	fmt.Printf("%d rooms, more=%v\n", len(p.Rooms), p.HasMore)
	printRooms(p.Rooms, 10)
	return nil
}

func room(ctx context.Context, s site.Site, id string) error {
	d, err := s.Detail(ctx, id)
	if err != nil {
		return fmt.Errorf("detail: %w", err)
	}
	fmt.Printf("%s · %s · live=%v online=%d\n  cover %s\n", d.Title, d.User, d.Live, d.Online, d.Cover)
	qs, err := s.Qualities(ctx, d)
	if err != nil {
		return fmt.Errorf("qualities: %w", err)
	}
	for _, q := range qs {
		fmt.Printf("  quality %s (%v)\n", q.Name, q.Data)
	}
	st, err := s.Stream(ctx, d, qs[0])
	if err != nil {
		return fmt.Errorf("stream: %w", err)
	}
	for i, u := range st.URLs {
		if i == 4 {
			break
		}
		fmt.Printf("  line %d: %.160s\n", i+1, u)
	}
	fmt.Printf("  headers %v\n", st.Headers)
	return nil
}

func danmaku(ctx context.Context, s site.Site, id string) error {
	r, ok := s.(site.DanmakuReader)
	if !ok && s.ID() == "douyin" {
		// 抖音直播's chat goes through the videos' signed client: a fresh
		// profile, signed out, or a copy of one in SITECHECK_DOUYIN_DIR
		// (its cookies.json and device.json), never the app's own.
		dir, err := os.MkdirTemp("", "sitecheck-douyin")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		if from := os.Getenv("SITECHECK_DOUYIN_DIR"); from != "" {
			for _, f := range []string{"cookies.json", "device.json"} {
				if b, err := os.ReadFile(filepath.Join(from, f)); err == nil {
					_ = os.WriteFile(filepath.Join(dir, f), b, 0o600)
				}
			}
		}
		p, err := dyvod.New(dir)
		if err != nil {
			return err
		}
		r, ok = p.LiveChatReader(), true
	}
	if !ok {
		return fmt.Errorf("%s has no danmaku", s.ID())
	}
	d, err := s.Detail(ctx, id)
	if err != nil {
		return fmt.Errorf("detail: %w", err)
	}
	fmt.Printf("%s · %s · live=%v\n", d.Title, d.User, d.Live)
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	n := 0
	err = r.ReadDanmaku(ctx, d, func(dm site.Danmaku) {
		n++
		fmt.Printf("  %s: %s (#%06x)\n", dm.User, dm.Text, dm.Color)
		for code, u := range dm.Emotes {
			fmt.Printf("    emote %s → %s\n", code, u)
		}
		if dm.Sticker != "" {
			fmt.Printf("    sticker → %s\n", dm.Sticker)
		}
	})
	fmt.Printf("%d danmaku in 20s\n", n)
	if ctx.Err() != nil {
		return nil
	}
	return err
}

// follow lists the rooms the account the app is signed in to follows.
func follow(ctx context.Context, s site.Site) error {
	f, ok := s.(site.FollowLister)
	if !ok {
		return fmt.Errorf("%s has no followed rooms", s.ID())
	}
	if p, ok := s.(interface{ UseProfile(dir string) }); ok {
		if base, err := os.UserConfigDir(); err == nil {
			p.UseProfile(filepath.Join(base, "MyVideo", s.ID()))
		}
	}
	p, err := f.Followed(ctx, 1)
	if err != nil {
		return err
	}
	fmt.Printf("%d rooms, more=%v\n", len(p.Rooms), p.HasMore)
	for i, r := range p.Rooms {
		if i == 10 {
			break
		}
		fmt.Printf("  [%s] %s · %s · offline=%v online=%d\n", r.ID, r.Title, r.User, r.Offline, r.Online)
	}
	return nil
}

func printRooms(rooms []site.Room, n int) {
	for i, r := range rooms {
		if i == n {
			break
		}
		fmt.Printf("  [%s] %s · %s · %d\n", r.ID, r.Title, r.User, r.Online)
	}
}
