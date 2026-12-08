//go:build !darwin && !windows

package media

// setDisplayAwake does nothing here: no player in this package keeps
// count of it on Linux or Android yet.
func setDisplayAwake(bool) {}
