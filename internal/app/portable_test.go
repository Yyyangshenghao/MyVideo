package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	netimage "myvideo/internal/pics"
)

// A Windows copy with portable.txt next to it keeps its data beside it;
// one installed, or on another system, does not.
func TestFindPortable(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "MyVideo.exe")
	if got := findPortable("windows", exe); got != "" {
		t.Fatalf("no mark, portable in %q", got)
	}
	if err := os.WriteFile(filepath.Join(dir, portableMark), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := findPortable("linux", exe); got != "" {
		t.Fatalf("portable on Linux in %q", got)
	}
	want := filepath.Join(dir, "data")
	if got := findPortable("windows", exe); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if es, err := os.ReadDir(want); err != nil || len(es) != 0 {
		t.Fatalf("the folder: %v, %v", es, err)
	}
}

// Where its folder cannot be made, a copy keeps to the user's folders.
func TestFindPortableUnwritable(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{portableMark, "data"} { // a file where the folder would be
		if err := os.WriteFile(filepath.Join(dir, f), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := findPortable("windows", filepath.Join(dir, "MyVideo.exe")); got != "" {
		t.Fatalf("portable in %q, which is no folder", got)
	}
}

// Portable, all that is kept goes in its folder.
func TestPortableKeepsAllInItsFolder(t *testing.T) {
	t.Setenv("WEBVIEW2_USER_DATA_FOLDER", "")
	dir := t.TempDir()
	t.Cleanup(func() { portableDir = ""; netimage.SetDir("") })
	usePortable(dir)
	for what, p := range map[string]string{
		"sessions": dataDir("bilibili"), "logs": logDir(), "settings": prefsPath(), "history": watchLogPath(),
		"searches": searchLogPath(), "recordings": timeshiftDir(), "pictures": netimage.Dir(),
		"pages": os.Getenv("WEBVIEW2_USER_DATA_FOLDER"),
	} {
		if !strings.HasPrefix(p, dir+string(filepath.Separator)) {
			t.Errorf("%s are kept in %q, outside %q", what, p, dir)
		}
	}
}

// The mark the app looks for is the one the zip ships.
func TestPortableMarkShips(t *testing.T) {
	if _, err := os.Stat(filepath.Join("..", "..", "packaging", portableMark)); err != nil {
		t.Error(err)
	}
	b, err := os.ReadFile(filepath.Join("..", "..", "scripts", "package.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"packaging/" + portableMark, installerName("$version", "windows", "$arch", true)} {
		if !strings.Contains(string(b), s) {
			t.Errorf("scripts/package.sh does not have %s", s)
		}
	}
}
