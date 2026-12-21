package main

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// copied are the packages copied from MyDouyin (see VENDORED.md). Only the
// packages listed may import each one: everything else goes through the
// adapter, so that copying them again touches nothing but the adapter.
var copied = map[string][]string{
	"myvideo/internal/bili": {"internal/bili", "internal/vod/bilivod"},
	"myvideo/internal/dy":   {"internal/dy", "internal/vod/dyvod"},
	"myvideo/internal/sign": {"internal/sign", "internal/dy", "internal/site/douyin"},
}

func TestCopiedPackagesOnlyThroughAdapters(t *testing.T) {
	fset := token.NewFileSet()
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || d.Name() == "build.noindex" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		dir := filepath.ToSlash(filepath.Dir(path))
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			allowed, ok := copied[p]
			if !ok {
				continue
			}
			okHere := false
			for _, a := range allowed {
				if dir == a {
					okHere = true
				}
			}
			if !okHere {
				t.Errorf("%s imports %s; only %v may, the rest go through vod", path, p, allowed)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// replaced are MyGo's packages the app has a copy of, and why: importing
// them again would bring back what the copy changed.
var replaced = map[string]string{
	"github.com/egoist/mygo/ui/netimage": "myvideo/internal/pics, which keeps 16 MB of decoded pictures where netimage kept 128",
}

func TestReplacedPackagesNotImported(t *testing.T) {
	fset := token.NewFileSet()
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != "." && strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || d.Name() == "build.noindex" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if use, ok := replaced[p]; ok {
				t.Errorf("%s imports %s; use %s", path, p, use)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
