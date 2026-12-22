package app

import (
	"log"
	"os"
	"path/filepath"
	"runtime"

	netimage "myvideo/internal/pics"
)

// The Windows zip (scripts/package.sh) is portable: portableMark lies next
// to its executable, and everything MyVideo keeps, sessions, settings, logs
// and caches, goes in the folder data beside it rather than the user's.

// portableMark is the file whose being next to the executable makes a copy
// portable: packaging/portable.txt, which the installer does not have.
const portableMark = "portable.txt"

// portableDir is the data folder of a portable copy, "" for one installed.
var portableDir string

// findPortable is the data folder of the executable exe on goos, made if it
// is not there; "" when exe is no portable copy, or its folder cannot be
// written in, as on a read-only disk: it then keeps to the user's.
func findPortable(goos, exe string) string {
	if goos != "windows" {
		return ""
	}
	if st, err := os.Stat(filepath.Join(filepath.Dir(exe), portableMark)); err != nil || !st.Mode().IsRegular() {
		return ""
	}
	dir := filepath.Join(filepath.Dir(exe), "data")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Printf("portable: %v", err)
		return ""
	}
	f, err := os.CreateTemp(dir, ".write-*")
	if err != nil {
		log.Printf("portable: %v", err)
		return ""
	}
	f.Close()
	os.Remove(f.Name())
	return dir
}

// startPortable has a portable copy keep to its folder, before anything is
// read or written.
func startPortable() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if dir := findPortable(runtime.GOOS, exe); dir != "" {
		usePortable(dir)
	}
}

// usePortable keeps everything in dir: what goes by dataDir and
// timeshiftDir, the pictures, and the pages' browser (WebView2).
func usePortable(dir string) {
	portableDir = dir
	netimage.SetDir(filepath.Join(dir, "cache", "pictures"))
	os.Setenv("WEBVIEW2_USER_DATA_FOLDER", filepath.Join(dir, "webview"))
}
