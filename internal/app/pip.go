package app

// 截图 and 小窗 of a player window of its own (the buttons at its top
// right, S and P): the picture saved as a PNG, and the window made small,
// on top, in a corner of its screen.

import (
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var (
	iconCamera = svgIcon(`<path d="M4.5 8.5a2 2 0 0 1 2-2h2l1.5-2h4l1.5 2h2a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2h-11a2 2 0 0 1-2-2z"/><circle cx="12" cy="12.5" r="3.2"/>`)
	iconPip    = svgIcon(`<rect x="3.5" y="5.5" width="17" height="13" rx="2"/><rect x="12" y="12" width="6.5" height="4.5" rx="1"/>`)
)

// playerActions are what the title bar's buttons do to a player window.
type playerActions interface {
	snapshot()
	togglePip()
	inPip() bool
}

// pipState is what a window was before it went small, to come back to.
type pipState struct {
	on     bool
	bounds mygo.Rectangle
	top    bool
	side   bool // the video's side panel was open
}

const (
	pipLong  = 480 // the small window's long side
	pipInset = 24  // from the corner of the screen's work area
)

// enterPip makes win small and on top in the bottom right corner of its
// screen, as tall as wide as the picture (w×h, 0 for 16:9).
func (s *pipState) enter(win *mygo.Window, w, h int) {
	if win.IsFullScreen() {
		win.SetFullScreen(false)
	}
	if win.IsMaximized() {
		win.Unmaximize()
	}
	s.on, s.bounds, s.top = true, win.Bounds(), win.IsAlwaysOnTop()
	pw, ph := pipLong, pipLong*9/16
	if w > 0 && h > w { // a portrait picture: a portrait window
		pw, ph = pipLong*9/16, pipLong
	}
	area := mygo.Screen.DisplayMatching(s.bounds).WorkArea
	win.SetMinimumSize(200, 120)
	win.SetBounds(mygo.Rectangle{X: area.X + area.Width - pw - pipInset, Y: area.Y + area.Height - ph - pipInset, Width: pw, Height: ph})
	win.SetAlwaysOnTop(true)
}

// leave brings win back to where and how large it was, at least least.
func (s *pipState) leave(win *mygo.Window, least windowSize) {
	s.on = false
	win.SetMinimumSize(int(least.w), int(least.h))
	win.SetBounds(s.bounds)
	win.SetAlwaysOnTop(s.top)
}

// snapshotDir is where screenshots go: Pictures/MyVideo in the home folder.
func snapshotDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "Pictures", "MyVideo")
	return dir, os.MkdirAll(dir, 0o755)
}

// fileName is title as a file name: no path separators or characters a
// file system refuses, at most 40 characters.
func fileName(title string) string {
	title = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) || r < ' ' {
			return ' '
		}
		return r
	}, title)
	title = strings.Join(strings.Fields(title), " ")
	if r := []rune(title); len(r) > 40 {
		title = string(r[:40])
	}
	return title
}

// saveSnapshot saves p's picture now as a PNG named for title, returning
// its path. It may wait for a picture: call it off the main thread.
func saveSnapshot(p *streamPlayer, title string) (string, error) {
	if p == nil || p.closed {
		return "", errors.New("还没有画面")
	}
	img, err := p.live.Snapshot()
	if err != nil {
		return "", err
	}
	dir, err := snapshotDir()
	if err != nil {
		return "", err
	}
	name := "MyVideo " + time.Now().Format("2006-01-02 15.04.05")
	if t := fileName(title); t != "" {
		name += " " + t
	}
	path := filepath.Join(dir, name+".png")
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		os.Remove(path)
		return "", err
	}
	return path, f.Close()
}

// snapshotted says where the screenshot went, or why it did not.
func snapshotted(path string, err error) string {
	if err != nil {
		return "截图失败：" + humanErr(err)
	}
	return fmt.Sprintf("截图已保存到「图片/MyVideo」：%s", filepath.Base(path))
}

// Live rooms.

func (pw *playerWindow) snapshot() {
	p, title := pw.player, pw.room.Title
	if pw.detail != nil && pw.detail.Title != "" {
		title = pw.detail.Title
	}
	if p == nil {
		pw.say("还没有画面")
		return
	}
	go func() {
		path, err := saveSnapshot(p, title)
		pw.win.Update(func() { pw.say(snapshotted(path, err)) })
	}()
}

func (pw *playerWindow) inPip() bool { return pw.pip.on }

func (pw *playerWindow) togglePip() {
	if pw.pip.on {
		pw.pip.leave(pw.win, liveLeast)
		return
	}
	var w, h int
	if pw.player != nil {
		w, h = pw.player.Size()
	}
	pw.pip.enter(pw.win, w, h)
}

// Videos.

func (vw *videoWindow) snapshot() {
	p, title := vw.player, vw.video.Title
	if p == nil {
		vw.say("还没有画面")
		return
	}
	go func() {
		path, err := saveSnapshot(p, title)
		vw.win.Update(func() { vw.say(snapshotted(path, err)) })
	}()
}

func (vw *videoWindow) inPip() bool { return vw.pip.on }

func (vw *videoWindow) togglePip() {
	if vw.pip.on {
		vw.pip.leave(vw.win, videoLeast)
		vw.sidebar = vw.pip.side
		return
	}
	var w, h int
	if vw.player != nil {
		w, h = vw.player.Size()
	}
	vw.pip.side, vw.sidebar = vw.sidebar, false
	vw.pip.enter(vw.win, w, h)
}

// pipKeys are S and P in a player's window.
func pipKeys(c *ui.Context, m playerActions) {
	c.OnWindowShortcut(0, ui.KeyS, m.snapshot)
	c.OnWindowShortcut(0, ui.KeyP, m.togglePip)
}
