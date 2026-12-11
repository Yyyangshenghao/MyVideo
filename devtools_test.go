package main

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// TestDevtoolsLeftOutOfRelease checks that a release build, which mygo
// build makes with the mygo_noinspector tag, links neither the development
// monitor nor net/http/pprof, and that a development build has them.
func TestDevtoolsLeftOutOfRelease(t *testing.T) {
	deps := func(tags string) []string {
		args := []string{"list", "-deps"}
		if tags != "" {
			args = append(args, "-tags", tags)
		}
		out, err := exec.Command("go", append(args, ".")...).Output()
		if err != nil {
			t.Fatalf("go list %s: %v", tags, err)
		}
		return strings.Fields(string(out))
	}
	dev := deps("")
	if !slices.Contains(dev, "myvideo/internal/devtools") {
		t.Error("the development build has no devtools")
	}
	release := deps("mygo_nodownload,mygo_noinspector") // mygo build's tags
	for _, p := range []string{"myvideo/internal/devtools", "net/http/pprof"} {
		if slices.Contains(release, p) {
			t.Errorf("the release build links %s", p)
		}
	}
}
