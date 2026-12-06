// Package app is MyVideo's windows: one to choose rooms, and one more for
// each room playing.
package app

import (
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/webp" // covers from Douyin and Huya

	"myvideo/internal/site"
	"myvideo/internal/sites"
	"myvideo/internal/vod/bilivod"
	"myvideo/internal/vod/dyvod"
	"myvideo/internal/webpage"
)

// App is the state of the browser window and the players it opened.
type App struct {
	win     *mygo.Window
	sites2  []site.Site
	siteIdx int
	tab     int
	sites   map[string]*siteState
	players map[string]*playerWindow

	// Videos on demand, for the sites that have them.
	vods    []*vodState
	content int // contentLive or contentVideo
	videos  map[string]*videoWindow
	login   *login
	verify  *verifySheet
}

const (
	contentLive = iota
	contentVideo
)

// vodFor is the videos of the site with id, or nil.
func (a *App) vodFor(id string) *vodState {
	for _, st := range a.vods {
		if st.p.ID() == id {
			return st
		}
	}
	return nil
}

// selectVOD shows the browser at the videos of a.vods[i].
func (a *App) selectVOD(i int) {
	for j, s := range a.sites2 {
		if s.ID() == a.vods[i].p.ID() {
			a.siteIdx, a.content = j, contentVideo
		}
	}
}

// dataDir is where MyVideo keeps sessions, as ~/Library/Application Support/MyVideo/<name>.
func dataDir(name string) string {
	base, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	dir := filepath.Join(base, "MyVideo", name)
	if os.MkdirAll(dir, 0o700) != nil {
		return ""
	}
	return dir
}

// Run opens the browser window and blocks until the app quits.
func Run() error {
	if !mygo.App.RequestSingleInstanceLock() {
		log.Println("myvideo: already running")
		return nil
	}
	mygo.App.OnSecondInstance(func([]string, string) { mygo.App.Focus() })
	a := &App{sites2: sites.All, sites: map[string]*siteState{}, players: map[string]*playerWindow{}, videos: map[string]*videoWindow{}}
	bv := bilivod.New(dataDir("bilibili"))
	a.vods = []*vodState{{p: bv, auth: bv, feeds: map[string]*videoList{}}}
	dv, err := dyvod.New(dataDir("douyin"))
	if err != nil {
		log.Printf("douyin videos: %v", err)
	} else {
		a.vods = append(a.vods, &vodState{p: dv, auth: dv, feeds: map[string]*videoList{}})
	}
	mygo.Theme.SetSource(mygo.ThemeDark) // DESIGN.md: the dark is the app's, whatever the system's
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:                "MyVideo",
			BackgroundColor:      "#121212",
			Width:                1180,
			Height:               780,
			MinWidth:             720,
			MinHeight:            480,
			StateKey:             "browser",
			TitleBarStyle:        mygo.TitleBarHidden,
			TitleBarHeight:       52,
			TrafficLightPosition: &mygo.Point{X: 18, Y: 18},
			Content:              ui.View(a.view),
		})
		// Closing the browser quits, players included.
		a.win.OnClosed(func() { mygo.App.Quit() })
		if dv != nil {
			// Douyin's own page, hidden under the browser: its login and writes go through it.
			st := a.vodFor(dv.ID())
			st.page = webpage.New(a.win, dyvod.PageOptions())
			dv.UsePage(st.page)
			dv.Start(func() { a.win.Update(a.signedIn) })
		}
	})
	return mygo.App.Run()
}
