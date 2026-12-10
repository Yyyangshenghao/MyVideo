package app

// 弹幕屏蔽 (设置 › 弹幕): words whose danmaku are not shown — in the text,
// or, for a live room's chat, in who sent it — and duplicates merged.

import (
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"myvideo/internal/vod"
)

// dmMergeWithin is how close in time the same words count as one.
const dmMergeWithin = 5 * time.Second

// blockRegexps are the "/…/" block words compiled, by word; nil for one
// that does not compile, which then blocks nothing.
var blockRegexps sync.Map

// blockRule is a block word as a match: "/…/" a regular expression, any
// other a substring, case aside.
func blockRule(w string) func(string) bool {
	if len(w) > 2 && strings.HasPrefix(w, "/") && strings.HasSuffix(w, "/") {
		v, ok := blockRegexps.Load(w)
		if !ok {
			re, err := regexp.Compile("(?i)" + w[1:len(w)-1])
			if err != nil {
				re = nil
			}
			v, _ = blockRegexps.LoadOrStore(w, re)
		}
		re := v.(*regexp.Regexp)
		return func(s string) bool { return re != nil && re.MatchString(s) }
	}
	lw := strings.ToLower(w)
	return func(s string) bool { return strings.Contains(strings.ToLower(s), lw) }
}

// blocked reports whether a danmaku saying text, sent by user ("" when
// unknown), is blocked.
func (s *danmakuPrefs) blocked(text, user string) bool {
	for _, w := range s.Block {
		match := blockRule(w)
		if match(text) || user != "" && match(user) {
			return true
		}
	}
	return false
}

// addBlock adds w to the block words, reporting whether it was new.
func (s *danmakuPrefs) addBlock(w string) bool {
	w = strings.TrimSpace(w)
	if w == "" || slices.Contains(s.Block, w) {
		return false
	}
	s.Block = append(s.Block, w)
	return true
}

func (s *danmakuPrefs) removeBlock(w string) {
	s.Block = slices.DeleteFunc(s.Block, func(x string) bool { return x == w })
	if len(s.Block) == 0 {
		s.Block = nil
	}
}

// repeats marks each of ds, sorted by time, that says what one before it
// said within dmMergeWithin: what 合并重复弹幕 leaves out.
func repeats(ds []vod.Danmaku) []bool {
	out := make([]bool, len(ds))
	last := map[string]time.Duration{}
	for i, d := range ds {
		if at, ok := last[d.Text]; ok && d.At-at <= dmMergeWithin {
			out[i] = true
			continue // the first of a run stands for it
		}
		last[d.Text] = d.At
	}
	return out
}
