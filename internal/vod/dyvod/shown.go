package dyvod

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"myvideo/internal/vod"
)

// 推荐 leaves out what was shown before, in this run or an earlier one:
// Douyin's feed now and then brings back a video days or hours later even
// once told it was watched (measured 2026-12-24: 3 of some 60 videos had
// been watched here, their watching kept in Douyin's 观看历史). What counts
// is a video gone to, not one read: pages are read well ahead, and one
// never got to may come again.
const shownKeep = 3000 // the last this many shown are left out

// shownVideos is the videos shown, kept in path.
type shownVideos struct {
	path string // "" keeps them in memory

	mu  sync.Mutex
	ids []string // oldest first
	has map[string]bool

	wmu sync.Mutex // held while ids are taken and written, for the writes to land in order
}

func loadShown(path string) *shownVideos {
	s := &shownVideos{path: path, has: map[string]bool{}}
	if path == "" {
		return s
	}
	if b, err := os.ReadFile(path); err == nil {
		var ids []string
		if err := json.Unmarshal(b, &ids); err != nil {
			log.Printf("douyin: shown videos not read: %v", err)
		}
		for _, id := range ids {
			s.add(id)
		}
	}
	return s
}

// add reports whether id was not held yet.
func (s *shownVideos) add(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "" || s.has[id] {
		return false
	}
	s.has[id] = true
	s.ids = append(s.ids, id)
	for len(s.ids) > shownKeep {
		delete(s.has, s.ids[0])
		s.ids = s.ids[1:]
	}
	return true
}

func (s *shownVideos) holds(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.has[id]
}

// save writes the videos down, whole or not at all.
func (s *shownVideos) save() {
	if s.path == "" {
		return
	}
	s.wmu.Lock()
	defer s.wmu.Unlock()
	s.mu.Lock()
	b, err := json.Marshal(s.ids)
	s.mu.Unlock()
	if err == nil {
		if err = os.WriteFile(s.path+".tmp", b, 0o600); err == nil {
			err = os.Rename(s.path+".tmp", s.path)
		}
	}
	if err != nil {
		log.Printf("douyin: shown videos not kept: %v", err)
	}
}

func shownPath(dir string) string {
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "shown.json")
}

var _ vod.ShownNoter = (*Provider)(nil)

// Shown has 推荐 leave the video out from now on.
func (p *Provider) Shown(videoID string) {
	if p.shown.add(videoID) {
		go p.shown.save()
	}
}

// notShown is vs without the videos shown before. A room on air stays: it
// goes on, and may well be worth showing again.
func (p *Provider) notShown(vs []vod.Video) []vod.Video {
	return slices.DeleteFunc(vs, func(v vod.Video) bool { return v.LiveRoom == "" && p.shown.holds(v.ID) })
}
