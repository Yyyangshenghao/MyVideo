// Scratch: times the swipe strategies on real Douyin feed videos. Not committed.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"time"

	"github.com/ebitengine/purego"

	"myvideo/internal/media"
	"myvideo/internal/vod"
	"myvideo/internal/vod/dyvod"
)

func init() { runtime.LockOSThread() }

func main() {
	h, _ := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	var run func()
	purego.RegisterLibFunc(&run, h, "CFRunLoopRun")
	go func() { bench(); os.Exit(0) }()
	run()
}

type clip struct {
	id        string
	smart, hd vod.Candidate
}

func ms(d time.Duration) string { return fmt.Sprintf("%5dms", d.Milliseconds()) }

// moving waits until l's position passes 0.
func moving(l *media.Live, limit time.Duration) bool {
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		l.Sync()
		if l.Position() > 0 {
			return true
		}
	}
	return false
}

func open(c vod.Candidate) (l *media.Live, ready, move time.Duration, err error) {
	t := time.Now()
	l, err = media.OpenNativeWithOptions(context.Background(), c.URL, c.Options, true)
	if err != nil {
		return
	}
	if _, _, err = l.WaitReady(); err != nil {
		l.Close()
		return nil, 0, 0, err
	}
	ready = time.Since(t)
	l.SetMuted(true)
	l.Play()
	moving(l, 10*time.Second)
	move = time.Since(t)
	return
}

// lag plays cur for d and says how far its clock fell behind the wall.
func lag(cur *media.Live, d time.Duration) time.Duration {
	p0, t0 := cur.Position(), time.Now()
	time.Sleep(d)
	return time.Since(t0) - (cur.Position() - p0)
}

func med(ds []time.Duration) string {
	if len(ds) == 0 {
		return "   n/a"
	}
	s := append([]time.Duration(nil), ds...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	return fmt.Sprintf("med %s  max %s  (n=%d)", ms(s[len(s)/2]), ms(s[len(s)-1]), len(s))
}

func bench() {
	dir, _ := os.MkdirTemp("", "swipebench-dy")
	defer os.RemoveAll(dir)
	from := os.Getenv("DY_DIR")
	for _, f := range []string{"cookies.json", "device.json"} {
		if b, err := os.ReadFile(filepath.Join(from, f)); err == nil {
			os.WriteFile(filepath.Join(dir, f), b, 0o600)
		}
	}
	p, err := dyvod.New(dir)
	if err != nil {
		panic(err)
	}
	ctx := context.Background()
	var clips []clip
	for page := 0; page < 6 && len(clips) < 10; page++ {
		pg, err := p.Feed(ctx, "recommend", "")
		if err != nil {
			fmt.Println("feed:", err)
			return
		}
		for _, v := range pg.Videos {
			if v.LiveRoom != "" || v.Pictures > 0 {
				continue
			}
			s, err := p.Stream(ctx, v.ID, v.ID, 0)
			if err != nil || len(s.Candidates) == 0 {
				continue
			}
			c := clip{id: v.ID, smart: s.Candidates[0], hd: s.Candidates[0]}
			for _, q := range s.Qualities {
				if q.Name == "1080P" {
					if hs, err := p.Stream(ctx, v.ID, v.ID, q.ID); err == nil && len(hs.Candidates) > 0 {
						c.hd = hs.Candidates[0]
					}
				}
			}
			clips = append(clips, c)
		}
	}
	fmt.Println("clips:", len(clips))
	for _, c := range clips[:3] {
		fmt.Printf("smart %s\nhd    %s\n", c.smart.URL, c.hd.URL)
	}
	if os.Getenv("URLS_ONLY") != "" {
		return
	}
	coldOnly := os.Getenv("COLD_ONLY") != ""
	if os.Getenv("LOUD") != "" {
		var onR, onM, offR, offM []time.Duration
		for i, c := range clips {
			for k := 0; k < 4; k++ {
				norm := (i+k)%2 == 0
				cand := c.smart
				cand.Options.LoudnessNorm = norm
				l, r, m, err := open(cand)
				if err != nil {
					continue
				}
				l.Close()
				if norm {
					onR, onM = append(onR, r), append(onM, m-r)
				} else {
					offR, offM = append(offR, r), append(offM, m-r)
				}
			}
		}
		fmt.Println("音量均衡 on : ready", med(onR), " | ready→moving", med(onM))
		fmt.Println("音量均衡 off: ready", med(offR), " | ready→moving", med(offM))
		return
	}

	// 1. Cold open, 智能 vs 1080P, alternating.
	var sr, sm, hr, hm []time.Duration
	for i, c := range clips {
		for _, hd := range []bool{i%2 == 0, i%2 != 0, i%2 == 0, i%2 != 0} {
			cand := c.smart
			if hd {
				cand = c.hd
			}
			l, r, m, err := open(cand)
			if err != nil {
				fmt.Println("open", c.id, hd, err)
				continue
			}
			l.Close()
			fmt.Printf("  %s hd=%v ready %s moving %s\n", c.id[len(c.id)-4:], hd, ms(r), ms(m))
			if hd {
				hr, hm = append(hr, r), append(hm, m)
			} else {
				sr, sm = append(sr, r), append(sm, m)
			}
		}
	}
	fmt.Println("cold 智能  ready", med(sr), " | moving", med(sm))
	fmt.Println("cold 1080P ready", med(hr), " | moving", med(hm))
	if coldOnly {
		return
	}

	// 2. Current plays; next prepared ahead two ways; swipe after 3 s.
	// full = MyVideo (whole player opened, prerolled, paused); warm = MyDouyin (asset tracks only).
	var fullLag, warmLag, noneLag, fullStart, warmStart, fullPrep []time.Duration
	for i := 0; i+1 < len(clips); i++ {
		cur, next := clips[i], clips[i+1]
		for _, mode := range []string{"none", "full", "warm"} {
			cl, _, _, err := open(cur.smart)
			if err != nil {
				continue
			}
			lagBase := time.Now()
			_ = lagBase
			var nl *media.Live
			var w *media.WarmVideo
			done := make(chan time.Duration, 1)
			switch mode {
			case "full":
				go func() {
					t := time.Now()
					l, err := media.OpenNativeWithOptions(ctx, next.smart.URL, next.smart.Options, true)
					if err == nil {
						if _, _, err = l.WaitReady(); err == nil {
							l.SetMuted(true)
							l.Play()
							moving(l, 3*time.Second)
							l.Pause()
							nl = l
						}
					}
					done <- time.Since(t)
				}()
			case "warm":
				w = media.PreloadStream(ctx, next.smart.URL, next.smart.Options)
			}
			lg := lag(cl, 4*time.Second)
			switch mode {
			case "none":
				noneLag = append(noneLag, lg)
			case "full":
				fullLag = append(fullLag, lg)
			case "warm":
				warmLag = append(warmLag, lg)
			}
			cl.Close()
			// swipe: time until the next moves
			t := time.Now()
			switch mode {
			case "full":
				fullPrep = append(fullPrep, <-done)
				if nl != nil {
					nl.Play()
					moving(nl, 10*time.Second)
					fullStart = append(fullStart, time.Since(t))
					nl.Close()
				}
			case "warm":
				l, err := w.OpenContext(ctx, true)
				if err == nil {
					if _, _, err = l.WaitReady(); err == nil {
						l.SetMuted(true)
						l.Play()
						moving(l, 10*time.Second)
						warmStart = append(warmStart, time.Since(t))
					}
					l.Close()
				}
			}
		}
	}
	fmt.Println("current lag over 4s, nothing ahead ", med(noneLag))
	fmt.Println("current lag over 4s, full ahead    ", med(fullLag))
	fmt.Println("current lag over 4s, warm ahead    ", med(warmLag))
	fmt.Println("full ahead: preparing took          ", med(fullPrep))
	fmt.Println("swipe → moving, full ahead          ", med(fullStart))
	fmt.Println("swipe → moving, warm ahead          ", med(warmStart))
}
