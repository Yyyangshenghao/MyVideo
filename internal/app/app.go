// Package app is MyVideo's windows: one to choose rooms, and one more for
// each room playing.
package app

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/webp" // covers from Douyin and Huya

	"myvideo/internal/site"
	"myvideo/internal/sites"
	"myvideo/internal/vod"
	"myvideo/internal/vod/bilivod"
	"myvideo/internal/vod/dyvod"
	"myvideo/internal/webpage"
)

// App is the state of the browser window and the players it opened.
type App struct {
	win     *mygo.Window
	post    func(func()) // update's in place of win's, for a test to run what it posts
	sites2  []site.Site
	sites   map[string]*siteState
	players map[string]*playerWindow

	// Videos on demand, for the sites that have them.
	vods   []*vodState
	videos map[string]*videoWindow
	login  *login
	verify *verifySheet
	// surface is where the browser's swipe page shows its picture's layer.
	surface nativeSurface

	// The platforms the window switches between, at its top left.
	platforms []*platform
	cur       *platform
	prefsFile string      // where prefs are kept; empty keeps none
	saveTimer *time.Timer // a save savePrefsSoon waits to make
	sideW     float32     // the players' side panel, as its edge was dragged; 0 its default

	// What floats over the browser, one at a time: the switcher's menu,
	// 我的, the panels, 设置.
	overlay overlay

	// 设置: the section of 通用 showing, or the platform id of the page
	// showing instead.
	settingsTab  int
	settingsPlat string

	frame uint64 // the browser's frames built, for what a frame left out

	// 播放窗口: the panel controlling every player window.
	soloAudio       bool              // only the window in front is heard
	multiWindow     bool              // a click opens a window of its own, not in place of the last
	quality         map[string]string // 默认清晰度 by platform id: one of defaultQualities
	liveQuality     map[string]string // 直播默认清晰度 by platform id: one of liveQualities
	saver           bool              // live rooms behind the one in front play at their least quality
	autoPause       bool              // 后台自动暂停: players out of sight pause (frontplay.go)
	vis             sightState        // what 后台自动暂停 keeps
	timeshift       bool              // 直播回看: live rooms record what they play (timeshift.go)
	shiftDir        string            // where they record; "" the cache folder's, tests' own
	autoplay        string            // 播完后: one of autoplayChoices
	inPlace         managed           // what opens now takes the place of this window (autoplay)
	returnMain      bool              // 关闭播放窗口后打开主窗口: the last player closing brings the browser back
	feedFilter      vod.FeedFilter    // 推荐过滤: what a swipe feed skips
	level           bool              // 音量均衡 (vod.Leveler)
	smooth          bool              // 视频预加载 (swipesmooth.go)
	fewer           bool              // too few decoders for all it opens ahead (starved), in this run
	trayOn          bool              // 菜单栏图标: the icon shows, and closing the browser keeps the app
	tray            *mygo.Tray
	quitting        bool               // a quit is under way: the browser closes for good
	sound           soundPrefs         // the volume, muted and speed the last player was left at
	danmaku         danmakuPrefs       // 设置's 弹幕, for every platform
	font            string             // 设置 › 外观's 界面字体; "" the system's
	uiScale         int                // 设置 › 外观's 界面大小, in percent; 0 is 100 (scale)
	scaleAt         time.Time          // when it was last asked for, for its toast
	theme           string             // 设置 › 外观's 主题: one of themeChoices' keys
	fontPick        fontPick           // 设置 › 外观's 界面字体 picker
	dmFontPick      fontPick           // 设置 › 弹幕's 弹幕字体 picker
	blockDraft      string             // the block word being typed in 设置 › 弹幕
	forceNew        bool               // what opens now takes a window of its own (⌘-click, middle click)
	lastPlayer      managed            // the player window last in front
	openSeq         int                // player windows opened, for their order
	windowStates    map[managed]string // what the panel last showed of each
	windowsKind     int                // watchAll…: what the panel shows
	windowsPlatform string             // the platform the panel shows, "" all
	windowsDetailed bool               // rows with covers, not one line each

	// 全局快捷键: the keys of each hotkeyAction.
	hotkeys      map[string]string
	hotkeyErrs   map[string]string // the actions the system would not take the keys of
	importedOver *prefs            // the settings 导入设置 replaced, to put back while 设置 shows
	recording    string            // the action whose field takes the keys pressed
	recordNote   string            // action + "\x00" + why the keys pressed were not taken
	recordFocus  bool              // the recording field is to take the focus

	// 观看记录: what was watched, on every platform, and its panel.
	watchLog        *watchLog
	searchLog       *searchLog   // each platform's 搜索's queries
	historyKind     int          // watchAll…
	historyPlatform string       // the platform shown, "" all
	historyCleared  []watchEntry // what 清空 took, to put back while the panel shows

	searchField ui.Handle // the search of the platform's 搜索, for ⌘F
	searchFocus bool      // 搜索's search is to take the focus

	toastMsg string    // what the toast at the bottom of the browser says
	toastAt  time.Time // since when

	// 关注直播: the followed rooms on air, on every platform, and its panel.
	follow followWatch

	upd updates // checking for new versions and installing them (update.go)

	trim *time.Timer // trimSoon's

	// replayOpener opens a 直播回看 replay in tests; nil opens it for real.
	replayOpener func(ctx context.Context, u string) (*streamPlayer, error)
}

// overlay is what floats over the browser: the switcher's menu, 我的, a
// panel or 设置, never two at once.
type overlay int

const (
	overlayNone     overlay = iota
	overlayMenu             // the platform switcher's menu
	overlayMine             // 我的: the account of the platform showing
	overlayWindows          // 播放窗口
	overlayFollows          // 关注
	overlayHistory          // 观看记录
	overlaySettings         // 设置
)

// shows reports whether o is what floats over the browser.
func (a *App) shows(o overlay) bool { return a.overlay == o }

// toggleOverlay shows o in place of what floats now, or takes it away
// when it shows.
func (a *App) toggleOverlay(o overlay) {
	if a.overlay == o {
		o = overlayNone
	}
	a.setOverlay(o)
}

// closeOverlay takes o away, if it shows.
func (a *App) closeOverlay(o overlay) {
	if a.overlay == o {
		a.setOverlay(overlayNone)
	}
}

// setOverlay shows o, leaving 设置 as closeSettings does if it showed.
func (a *App) setOverlay(o overlay) {
	if a.overlay == overlaySettings && o != overlaySettings {
		a.stopRecording()
		a.recordNote = ""
	}
	a.overlay, a.historyCleared, a.importedOver = o, nil, nil
}

// vodFor is the videos of the site with id, or nil.
func (a *App) vodFor(id string) *vodState {
	for _, st := range a.vods {
		if st.p.ID() == id {
			return st
		}
	}
	return nil
}

// selectVOD shows the browser at the videos of a.vods[i]: the feed they
// were left at, or what their search found.
func (a *App) selectVOD(i int) {
	st := a.vods[i]
	for _, p := range a.platforms {
		if p.vod != st {
			continue
		}
		a.switchTo(p)
		if st.feed >= p.feeds() {
			p.page, p.liveSearch = p.pageCount(), false
		} else {
			p.page = st.feed
		}
	}
}

// dataDir is where MyVideo keeps sessions, as ~/Library/Application Support/MyVideo/<name>.
// A portable copy keeps them beside it (portable.go).
func dataDir(name string) string {
	dir := filepath.Join(portableDir, name)
	if portableDir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(base, "MyVideo", name)
	}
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
	startPortable()    // before anything is read or written
	startLog(logDir()) // after the lock: a second instance would rotate the first's log
	clearTimeshifts()  // after the lock too: what a run before left recorded
	tuneGC()
	a := &App{sites2: sites.All, sites: map[string]*siteState{}, players: map[string]*playerWindow{}, videos: map[string]*videoWindow{}}
	mygo.App.OnSecondInstance(func(args []string, _ string) {
		mygo.App.Focus()
		for _, s := range args { // MyVideo <link>: open it in the running one
			if a.win != nil && a.openLink(s) {
				break
			}
		}
	})
	for _, s := range a.sites2 {
		if p, ok := s.(interface{ UseProfile(dir string) }); ok { // a live site with an account: Huya
			p.UseProfile(dataDir(s.ID()))
		}
	}
	bv := bilivod.New(dataDir("bilibili"))
	a.vods = []*vodState{{p: bv, auth: bv, feeds: map[string]*videoList{}}}
	dv, err := dyvod.New(dataDir("douyin"))
	if err != nil {
		log.Printf("douyin videos: %v", err)
	} else {
		a.vods = append(a.vods, &vodState{p: dv, auth: dv, feeds: map[string]*videoList{}})
	}
	a.platforms = newPlatforms(a.sites2, a.vods)
	a.prefsFile = prefsPath()
	a.watchLog = loadWatchLog(watchLogPath())
	a.searchLog = loadSearchLog(searchLogPath())
	a.watchLog.changed = func() {
		if a.shows(overlayHistory) {
			a.windowsChanged()
		}
	}
	a.applyPrefs(loadPrefs(a.prefsFile))
	mygo.App.WhenReady(func() {
		a.applyTheme()
		mygo.Theme.OnUpdated(a.systemThemeChanged)
		if runtime.GOOS == "darwin" {
			mygo.App.SetMenu(a.appMenu())
		}
		a.startDev() // before any window it counts opens
		a.win = mygo.NewWindow(framed(mygo.WindowOptions{
			Title:           "MyVideo",
			BackgroundColor: themeBackground(),
			Width:           1180,
			Height:          780,
			MinWidth:        int(browserLeast.w),
			MinHeight:       int(browserLeast.h),
			StateKey:        "browser",
			Content:         ui.View(a.view),
		}, titleBarH))
		watchFrame(a.win)
		a.watchSight(a.win)
		a.registerHotkeys()
		// Closing the browser quits, players included; with 菜单栏图标 it
		// hides, and the icon brings it back.
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if a.trayOn && a.tray != nil && !a.quitting { // a session ending closes it all the same
				e.PreventDefault()
				a.win.Hide()
			}
		})
		a.win.OnClosed(func() { mygo.App.Quit() })
		mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitting = true })
		mygo.App.OnQuitCanceled(func() { a.quitting = false })
		mygo.App.OnActivate(func(bool) { // the Dock's icon clicked
			if !a.win.IsVisible() {
				a.showMain()
			}
		})
		a.syncTray()
		if dv != nil {
			// Douyin's own page, hidden under the browser: its login and
			// writes go through it. A platform turned off makes it only
			// once it is wanted again.
			st := a.vodFor(dv.ID())
			a.platformFor(dv.ID()).start = func() {
				st.page = webpage.New(a.win, dyvod.PageOptions())
				st.page.SetKeep(func() bool { return a.commentsNeedPage(st) })
				dv.UsePage(st.page)
				dv.UseLivePage(webpage.New(a.win, dyvod.LivePageOptions()))
				dv.OnSessionLost(func() { a.update(func() { a.sessionLost(dv.Name()) }) })
				dv.Start(func() { a.win.Update(a.signedIn) })
				// Its recommend feed takes a while a page: read the first
				// before the page is opened.
				for _, f := range dv.Feeds() {
					if f.Swipe {
						a.loadVideos(st.list(f))
					}
				}
			}
		}
		for _, p := range a.platforms {
			if !p.off {
				a.wake(p)
			}
		}
		a.startFollowWatch()
		a.watchUpdates()
		mygo.Network.OnChanged(func(s mygo.NetworkStatus) {
			if s.Online {
				a.win.Update(a.networkBack)
			}
		})
		for _, s := range append([]string{os.Getenv("MYVIDEO_OPEN")}, os.Args[1:]...) {
			if s != "" && a.openLink(s) { // MyVideo <link>
				break
			}
		}
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
			a.flushPrefs()
			a.watchLog.flush()
		})
	})
	err = mygo.App.Run()
	clearTimeshifts() // the windows deleted theirs as they closed; whatever is left
	return err
}
