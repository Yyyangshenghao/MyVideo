package app

// What MyVideo keeps on disk between runs: settings.json and history.json,
// written whole and atomically, so that a crash or a power cut mid-write
// leaves the last good copy rather than half of one.

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"
)

// writeFileAtomic writes b to path through a file beside it, renamed over
// path once written and synced.
func writeFileAtomic(path string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp, 0o600)
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// readJSON decodes path into out. A file that is there but does not
// decode is moved aside as path.broken-<time> and logged, so that the
// next write does not lose what may still be read out of it by hand; a
// missing file is no error.
func readJSON(path string, out any) error {
	if path == "" {
		return nil
	}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, out); err != nil {
		aside := fmt.Sprintf("%s.broken-%s", path, time.Now().Format("20060102-150405"))
		_ = os.Rename(path, aside)
		log.Printf("myvideo: %s does not decode (%v), moved to %s", filepath.Base(path), err, filepath.Base(aside))
		return err
	}
	return nil
}
