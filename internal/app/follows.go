package app

import (
	"context"
	"log"
	"sort"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"myvideo/internal/site"
)

const (
	followPoll     = 2 * time.Minute  // how often who is live is read again
	followFresh    = 30 * time.Second // opening the panel reads again when older
	followMaxPages = 6                // pages read a platform, live rooms coming first
)

var (
	iconLiveFollows = svgIcon(`<path d="M12 19.5s-7.5-4.4-7.5-10a4.2 4.2 0 0 1 7.5-2.6 4.2 4.2 0 0 1 7.5 2.6c0 5.6-7.5 10-7.5 10z"/>`)
	iconBell        = svgIcon(`<path d="M6.5 16.5v-5a5.5 5.5 0 0 1 11 0v5l1.5 1.5h-14z"/><path d="M10 20.5a2 2 0 0 0 4 0"/>`)
	iconBellOff     = svgIcon(`<path d="M6.5 16.5v-5a5.5 5.5 0 0 1 11 0v5l1.5 1.5h-14z"/><path d="M10 20.5a2 2 0 0 0 4 0"/><path d="M4 4l16 16"/>`)
	iconStar        = svgIcon(`<path d="M12 3.6l2.6 5.3 5.8.8-4.2 4.1 1 5.8-5.2-2.7-5.2 2.7 1-5.8-4.2-4.1 5.8-.8z"/>`)
)

// The 关注 panel's views of the followed.
const (
	followAll = iota
	followLive
	followOffline
	followSpecial
)

// listGutter is room at the right of a panel's rows for the scroll bar,
// which is drawn over them.
const listGutter = 12

var followFilters = []string{"全部", "直播中", "未开播", "特别关注"}

func followKey(platformID, roomID string) string { return platformID + "/" + roomID }

// specialFollow is a streamer marked 特别关注 in MyVideo, whichever
// platform they are on, kept in settings.json: who they are as last seen,
// and whether their going live is notified.
type specialFollow struct {
	Platform string `json:"platform"`
	ID       string `json:"id"` // the room's
	User     string `json:"user,omitempty"`
	Avatar   string `json:"avatar,omitempty"`
	Title    string `json:"title,omitempty"`
	Notify   bool   `json:"notify"`
}

func (s *specialFollow) key() string { return followKey(s.Platform, s.ID) }

func (s *specialFollow) room() site.Room {
	return site.Room{ID: s.ID, Title: s.Title, User: s.User, Avatar: s.Avatar, Offline: true}
}

// followState is the followed rooms of one platform: those on air, read
// every followPoll, and those off air, read page by page as the panel
// shows them.
type followState struct {
	live []site.Room
	read bool // read once: rooms going live after are news
	err  error

	offline    []site.Room
	offSeen    map[string]bool
	offPage    int
	offMore    bool
	offLoading bool
	offErr     error
}

func newFollowState() *followState {
	return &followState{offSeen: map[string]bool{}, offMore: true}
}

// followWatch reads, on every platform signed in, which followed rooms
// are on air, and tells of the 特别关注 going live.
type followWatch struct {
	byPlatform map[string]*followState
	special    map[string]*specialFollow // by followKey
	loading    bool
	readAt     time.Time

	filter   int    // followAll…
	platform string // the platform shown, "" all
	list     ui.ListState
}

// followItem is a row of the panel: a section's title, a streamer, or the
// tail that reads more.
type followItem struct {
	header  string
	p       *platform
	room    site.Room
	live    bool
	special *specialFollow
	unknown bool // on a platform not signed in: whether they are live is not known
	tail    bool
}

func (f followItem) id() string {
	switch {
	case f.header != "":
		return "h/" + f.header
	case f.tail:
		return "tail"
	}
	return followKey(f.p.id, f.room.ID)
}

// How the account holds a streamer, as followMark tells.
const (
	markNone = iota
	markFollowed
	markSpecial // marked 特别关注 in MyVideo
)

// followMark is how the account holds the streamer of room id on
// platform pid, as far as read: marked 特别关注, followed, or neither.
func (a *App) followMark(pid, id string) int {
	if a.follow.special[followKey(pid, id)] != nil {
		return markSpecial
	}
	if st := a.follow.byPlatform[pid]; st != nil {
		if st.offSeen[id] {
			return markFollowed
		}
		for _, r := range st.live {
			if r.ID == id {
				return markFollowed
			}
		}
	}
	if ss := a.sites[pid]; ss != nil && ss.followed != nil && ss.followed.seen[id] {
		return markFollowed
	}
	return markNone
}

// liveCount is how many followed rooms are on air, on every platform shown.
func (a *App) liveCount() int {
	n := 0
	for _, p := range a.platforms {
		if st := a.follow.byPlatform[p.id]; st != nil && !p.off {
			n += len(st.live)
		}
	}
	return n
}

// followItems are the panel's rows for its filter and platform: in 全部,
// 特别关注, then those on air, the busiest first, then those off air, each
// under its title.
func (a *App) followItems() []followItem {
	w := &a.follow
	var special, live, offline []followItem
	shown := func(p *platform) bool { return !p.off && (w.platform == "" || w.platform == p.id) }
	for _, p := range a.platforms {
		if !shown(p) {
			continue
		}
		st := w.byPlatform[p.id]
		onAir := map[string]bool{}
		if st != nil {
			for _, r := range st.live {
				onAir[r.ID] = true
				it := followItem{p: p, room: r, live: true, special: w.special[followKey(p.id, r.ID)]}
				if it.special != nil {
					special = append(special, it)
				} else {
					live = append(live, it)
				}
			}
			for _, r := range st.offline {
				if !onAir[r.ID] && w.special[followKey(p.id, r.ID)] == nil {
					offline = append(offline, followItem{p: p, room: r})
				}
			}
		}
		for _, s := range w.special {
			if s.Platform == p.id && !onAir[s.ID] {
				special = append(special, followItem{p: p, room: s.room(), special: s, unknown: st == nil || !st.read})
			}
		}
	}
	busiest := func(fs []followItem) {
		sort.SliceStable(fs, func(i, j int) bool {
			if fs[i].live != fs[j].live {
				return fs[i].live
			}
			if fs[i].room.Online != fs[j].room.Online {
				return fs[i].room.Online > fs[j].room.Online
			}
			return fs[i].room.User < fs[j].room.User
		})
	}
	busiest(special)
	busiest(live)
	var out []followItem
	section := func(title string, fs []followItem) {
		if len(fs) > 0 {
			out = append(out, followItem{header: title + " " + strconv.Itoa(len(fs))})
			out = append(out, fs...)
		}
	}
	switch w.filter {
	case followAll:
		section("特别关注", special)
		section("直播中", live)
		section("未开播", offline)
	case followLive:
		for _, f := range special {
			if f.live {
				out = append(out, f)
			}
		}
		out = append(out, live...)
	case followOffline:
		for _, f := range special {
			if !f.live {
				out = append(out, f)
			}
		}
		out = append(out, offline...)
	case followSpecial:
		out = special
	}
	if (w.filter == followAll || w.filter == followOffline) && a.offlineToRead() != nil {
		out = append(out, followItem{tail: true})
	}
	return out
}

// offlineToRead is the platform shown whose rooms off air have more to
// read, in the platforms' order, or nil.
func (a *App) offlineToRead() *platform {
	for _, p := range a.platforms {
		st := a.follow.byPlatform[p.id]
		if p.off || st == nil || a.follow.platform != "" && a.follow.platform != p.id {
			continue
		}
		if st.offMore && st.offErr == nil {
			return p
		}
	}
	return nil
}

// moreOffline reads the next page of p's followed rooms for those off air.
func (a *App) moreOffline(p *platform) {
	st := a.follow.byPlatform[p.id]
	f := p.follows()
	if st == nil || f == nil || st.offLoading || !st.offMore {
		return
	}
	st.offLoading = true
	page := st.offPage + 1
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		pg, err := f.Followed(ctx, page)
		a.win.Update(func() {
			if a.follow.byPlatform[p.id] != st {
				return // read again meanwhile
			}
			st.offLoading = false
			if err != nil {
				st.offErr = err
				return
			}
			st.offPage = page
			added := 0
			for _, r := range pg.Rooms {
				if r.ID == "" || st.offSeen[r.ID] {
					continue
				}
				st.offSeen[r.ID] = true
				added++
				if r.Offline {
					st.offline = append(st.offline, r)
				}
			}
			st.offMore = pg.HasMore && added > 0
		})
	}()
}

// followable is whether p's followed rooms can be read now: it lists
// them, it runs, and its account is signed in.
func followable(p *platform) bool {
	if p.off || p.follows() == nil || p.start != nil && !p.started {
		return false
	}
	auth := p.auth()
	if auth == nil {
		return false
	}
	_, ok := auth.Account()
	return ok
}

// liveOnly is whether p lists only the followed on air: Douyin does.
func liveOnly(p *platform) bool {
	_, ok := p.follows().(interface{ LiveOnlyFollows() })
	return ok
}

// startFollowWatch reads who is live now, then every followPoll.
func (a *App) startFollowWatch() {
	a.follow.byPlatform = map[string]*followState{}
	if a.follow.special == nil {
		a.follow.special = map[string]*specialFollow{}
	}
	a.readFollows(false)
	go func() {
		for range time.Tick(followPoll) {
			a.win.Update(func() { a.readFollows(false) })
		}
	}()
}

// readFollows reads every followable platform's rooms on air again; anew
// reads those off air again too.
func (a *App) readFollows(anew bool) {
	if a.follow.byPlatform == nil || a.follow.loading {
		return
	}
	var ps []*platform
	for _, p := range a.platforms {
		switch {
		case !followable(p):
			delete(a.follow.byPlatform, p.id) // signed out or turned off: nothing of it is shown
		default:
			ps = append(ps, p)
			if anew || a.follow.byPlatform[p.id] == nil {
				a.follow.byPlatform[p.id] = newFollowState()
			}
		}
	}
	if len(ps) == 0 {
		return
	}
	a.follow.loading = true
	go func() {
		type result struct {
			p     *platform
			rooms []site.Room
			err   error
		}
		res := make(chan result, len(ps))
		for _, p := range ps {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				rooms, err := readLive(ctx, p.follows())
				res <- result{p, rooms, err}
			}()
		}
		all := make([]result, 0, len(ps))
		for range ps {
			all = append(all, <-res)
		}
		a.win.Update(func() {
			a.follow.loading, a.follow.readAt = false, time.Now()
			for _, r := range all {
				for _, room := range a.followsRead(r.p, r.rooms, r.err) {
					a.notifyLive(r.p, room)
				}
			}
			a.windowsChanged()
		})
	}()
}

// readLive reads f's followed rooms until the first off air: the lists
// put those on air first.
func readLive(ctx context.Context, f site.FollowLister) ([]site.Room, error) {
	var out []site.Room
	seen := map[string]bool{}
	for page := 1; page <= followMaxPages; page++ {
		pg, err := f.Followed(ctx, page)
		if err != nil {
			return out, err
		}
		offAir := false
		for _, r := range pg.Rooms {
			if r.Offline {
				offAir = true
				continue
			}
			if !seen[r.ID] {
				seen[r.ID] = true
				out = append(out, r)
			}
		}
		if offAir || !pg.HasMore {
			break
		}
	}
	return out, nil
}

// followsRead takes p's rooms on air, and returns the 特别关注 with
// 开播提醒 among them that were not before, to tell of. It notes the
// 特别关注 on air as they are now: their names, avatars and titles.
func (a *App) followsRead(p *platform, rooms []site.Room, err error) (news []site.Room) {
	st := a.follow.byPlatform[p.id]
	if st == nil {
		st = newFollowState()
		a.follow.byPlatform[p.id] = st
	}
	if err != nil {
		log.Printf("%s follows: %v", p.id, err)
		st.err = err // what was read before stays
		return nil
	}
	before := map[string]bool{}
	for _, r := range st.live {
		before[r.ID] = true
	}
	changed := false
	for _, r := range rooms {
		s := a.follow.special[followKey(p.id, r.ID)]
		if s == nil {
			continue
		}
		if st.read && !before[r.ID] && s.Notify {
			news = append(news, r)
		}
		if s.User != r.User || s.Avatar != r.Avatar || s.Title != r.Title {
			s.User, s.Avatar, s.Title = r.User, r.Avatar, r.Title
			changed = true
		}
	}
	st.live, st.read, st.err = rooms, true, nil
	if changed {
		a.savePrefs()
	}
	return news
}

// notifyLive tells of r going live; clicking it opens the room.
func (a *App) notifyLive(p *platform, r site.Room) {
	defer func() {
		if e := recover(); e != nil { // no notifications outside a packaged app
			log.Printf("notify %s: %v", r.User, e)
		}
	}()
	if !mygo.NotificationsSupported() {
		return
	}
	n := mygo.NewNotification(mygo.NotificationOptions{
		ID:       "live/" + followKey(p.id, r.ID),
		Title:    r.User + " 开播了",
		Subtitle: p.name,
		Body:     r.Title,
		Group:    "live",
	})
	n.OnClick(func() {
		a.win.Update(func() { a.openRoom(p.live, r) })
	})
	if err := n.Show(); err != nil {
		log.Printf("notify %s: %v", r.User, err)
	}
}

// setSpecial marks r on p 特别关注, with 开播提醒, or no longer.
func (a *App) setSpecial(p *platform, r site.Room, on bool) {
	k := followKey(p.id, r.ID)
	if on {
		a.follow.special[k] = &specialFollow{Platform: p.id, ID: r.ID, User: r.User, Avatar: r.Avatar, Title: r.Title, Notify: true}
	} else {
		delete(a.follow.special, k)
	}
	a.savePrefs()
}

func (a *App) setNotify(s *specialFollow, on bool) {
	s.Notify = on
	a.savePrefs()
}

// followsButton is the way to 关注 at the top right, with how many
// followed rooms are on air.
func (a *App) followsButton(c *ui.Context) {
	t := c.Theme()
	n := a.liveCount()
	ui.Box(c.Key("follows-btn")).Size(34, 34).Shrink(0).Children(func() {
		if iconPill(c.Key("follows"), iconLiveFollows, "关注", false).Clicked() {
			a.toggleOverlay(overlayFollows)
			if a.shows(overlayFollows) && time.Since(a.follow.readAt) > followFresh {
				a.readFollows(false)
			}
		}
		if n > 0 {
			ui.Box(c).Absolute().Top(-3).Right(-3).Height(16).MinWidth(16).Padding(0, 4).Radius(8).
				Background(accentFill(t).rest).Center().Children(func() {
				ui.Text(c, strconv.Itoa(n)).FontSize(10).FontWeight(700).FontFeatures("tnum").TextColor(t.AccentText).SingleLine()
			})
		}
	})
}

// followsPanel is 关注: the followed on every platform signed in, on air
// or not, and the 特别关注, to open, filtered by state and platform; right
// is the panel's distance from the window's right edge.
func (a *App) followsPanel(c *ui.Context, right float32) {
	if !a.shows(overlayFollows) {
		return
	}
	t := c.Theme()
	w := &a.follow
	items := a.followItems()
	c.OnWindowShortcut(0, ui.KeyEscape, func() { a.closeOverlay(overlayFollows) })
	ui.Box(c.Key("follows-backdrop")).Absolute().Top(0).Left(0).Right(0).Bottom(0).ZIndex(44).
		HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown {
				a.closeOverlay(overlayFollows)
				return true
			}
			return false
		})
	_, h := c.Size()
	ui.Column(c.Key("follows-panel")).Absolute().Top(48).Right(right).Width(420).Padding(6).Gap(2).Radius(14).
		Background(inksOf(c).pop).Border(1, t.Border).Shadow(0, 8, 24, 0, inksOf(c).shadow).ZIndex(45).
		TransformOrigin(0.9, 0).Transition(menuMotion).Children(func() {
		ui.Row(c).Padding(6, 6, 2, 10).Gap(2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "关注").FontSize(15).FontWeight(700)
			if n := a.liveCount(); n > 0 {
				ui.Text(c, strconv.Itoa(n)+" 人在直播").FontSize(13).TextColor(inksOf(c).faint).FontFeatures("tnum").MarginLeft(8)
			}
			ui.Spacer(c)
			if w.loading {
				ui.Spinner(c).Size(16, 16).Margin(0, 6)
			} else if panelButton(c.Key("follows-reload"), iconReload, "刷新", false).Clicked() {
				a.readFollows(true)
			}
		})
		ui.Row(c).Padding(0, 6, 4, 4).Gap(4).AlignItems(ui.Center).Children(func() {
			if sortSwitch(c, "follow-filter", &w.filter, followFilters...) {
				w.list = ui.ListState{}
			}
			ui.Spacer(c)
			a.followPlatforms(c)
		})
		ui.Box(c).Height(1).Margin(0, 6, 4).Background(t.Border)
		out, anyIn := a.followSignedOut()
		if len(items) == 0 && len(out) > 0 && !anyIn && !w.loading && w.filter != followSpecial {
			ui.Text(c, "登录后，关注的主播会出现在这里").FontSize(13).TextColor(t.TextMuted).Padding(10, 10, 2)
			ui.Row(c.Key("follows-login")).Gap(8).Padding(8, 10, 10).Children(func() {
				a.followLogins(c, out, 34)
			})
			return
		}
		if len(items) == 0 {
			empty := "关注的主播都没在直播"
			switch {
			case w.loading:
				empty = "正在读取…"
			case w.filter == followSpecial:
				empty = "还没有特别关注：点主播右侧的星标"
			case w.filter == followOffline:
				empty = "没有未开播的关注"
			}
			ui.Text(c, empty).FontSize(13).TextColor(t.TextMuted).Padding(10, 10, 6)
		} else {
			listH := float32(0) // the rows' heights, up to what the window leaves
			for _, f := range items {
				switch {
				case f.header != "":
					listH += 30
				case f.tail:
					listH += 44
				default:
					listH += 54
				}
			}
			listH = min(listH, max(200, h-210))
			w.list.Key = func(i int) any {
				if i < len(items) {
					return items[i].id()
				}
				return i
			}
			ui.List(c.Key("follows-list"), &w.list, len(items), func(i int) {
				a.followListRow(c, items[i])
			}).Height(listH)
		}
		if note := a.followsNote(); note != "" {
			ui.Text(c, note).FontSize(12).TextColor(inksOf(c).faint).Padding(8, 10, 8)
		}
		if len(out) > 0 {
			ui.Row(c.Key("follows-login")).Gap(6).Padding(6, 10, 6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "登录后显示更多").FontSize(12).TextColor(inksOf(c).faint).MarginRight(2)
				a.followLogins(c, out, 26)
			})
		}
	})
}

// followPlatforms are the platforms to show the followed of: all, or one,
// as their logos.
func (a *App) followPlatforms(c *ui.Context) {
	w := &a.follow
	var ps []*platform
	for _, p := range a.platforms {
		if !p.off && p.follows() != nil {
			ps = append(ps, p)
		}
	}
	if platformPicker(c, "fp", &w.platform, ps) {
		w.list = ui.ListState{}
	}
}

// platformPicker is a choice of one of ps, or all ("" in chosen): 28px
// round buttons, 全 and each platform's logo, the one chosen outlined. It
// reports a change.
func platformPicker(c *ui.Context, key string, chosen *string, ps []*platform) bool {
	t := c.Theme()
	changed := false
	pick := func(id, label string, draw func()) {
		on := *chosen == id
		b := ui.ButtonBase(c.Key(key+"-"+id)).Size(28, 28).Radius(14).Shrink(0).Center().Cursor(ui.CursorPointer).
			Label(label).Tooltip(label).AccessSelected(on).Transition(hoverFade)
		switch {
		case on:
			b.Background(t.SurfacePressed).Border(1.5, t.Text)
		case b.Hovered():
			b.Background(t.SurfaceHover)
		}
		b.Children(draw)
		if b.Clicked() && !on {
			*chosen, changed = id, true
		}
	}
	pick("", "全部平台", func() { ui.Text(c, "全").FontSize(11).FontWeight(700) })
	for _, p := range ps {
		pick(p.id, "只看"+p.name, func() { platformLogo(c, p, 18) })
	}
	return changed
}

// followSignedOut are the platforms the panel would show the followed of
// were they signed in to, and whether any of them is.
func (a *App) followSignedOut() (out []*platform, anyIn bool) {
	for _, p := range a.platforms {
		if p.off || p.follows() == nil || p.auth() == nil || a.follow.platform != "" && a.follow.platform != p.id {
			continue
		}
		if _, ok := p.auth().Account(); ok {
			anyIn = true
			continue
		}
		out = append(out, p)
	}
	return out, anyIn
}

// followLogins are round buttons, size wide, with the logos of ps, each
// starting its sign-in.
func (a *App) followLogins(c *ui.Context, ps []*platform, size float32) {
	t := raisedTheme(c.Theme())
	for _, p := range ps {
		label := "登录" + p.name
		b := ui.ButtonBase(c.Key("follows-login-"+p.id)).Size(size, size).Radius(size / 2).Shrink(0).Cursor(ui.CursorPointer).
			Label(label).Tooltip(label).Transition(hoverFade)
		bg := t.Surface
		switch {
		case b.Pressed():
			bg = t.SurfacePressed
		case b.Hovered():
			bg = t.SurfaceHover
		}
		b.Background(bg).Center().Children(func() { platformLogo(c, p, size*0.6) })
		if b.Clicked() {
			a.closeOverlay(overlayFollows)
			a.loginTo(p)
		}
	}
}

// followsNote says what the panel leaves out of the platforms signed in
// to, and why.
func (a *App) followsNote() string {
	var failed, onlyLive []string
	for _, p := range a.platforms {
		if p.off || p.follows() == nil || a.follow.platform != "" && a.follow.platform != p.id {
			continue
		}
		st := a.follow.byPlatform[p.id]
		switch {
		case st != nil && (st.err != nil || st.offErr != nil):
			failed = append(failed, p.name)
		case !followable(p): // followSignedOut's, or not started yet
		case liveOnly(p) && a.follow.filter != followLive:
			onlyLive = append(onlyLive, p.name)
		}
	}
	s := ""
	add := func(what string, names []string) {
		if len(names) == 0 {
			return
		}
		if s != "" {
			s += "；"
		}
		s += what + joinNames(names)
	}
	add("读取失败：", failed)
	if len(onlyLive) > 0 {
		add("", onlyLive)
		s += " 只能列出正在直播的关注"
	}
	return s
}

func joinNames(ns []string) string {
	s := ""
	for i, n := range ns {
		if i > 0 {
			s += "、"
		}
		s += n
	}
	return s
}

// followListRow is one row of the list: a section's title, the tail that
// reads more, or a streamer.
func (a *App) followListRow(c *ui.Context, f followItem) {
	switch {
	case f.header != "":
		ui.Text(c, f.header).FontSize(12).FontWeight(700).TextColor(c.Theme().TextMuted).Padding(10, 10, 4)
	case f.tail:
		ui.Row(c).Height(44).Margin(0, listGutter, 0, 0).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			if p := a.offlineToRead(); p != nil {
				a.moreOffline(p) // the tail shows: read the next page
			}
			ui.Spinner(c).Size(16, 16)
		})
	default:
		a.followRow(c, f)
	}
}

// followRow is one streamer: who, what they stream or that they do not,
// the star of 特别关注 and, for one, the bell of 开播提醒; the row opens
// the room.
func (a *App) followRow(c *ui.Context, f followItem) {
	t := c.Theme()
	k := followKey(f.p.id, f.room.ID)
	b := ui.ButtonBase(c.Key("follow-"+k)).Row().Padding(8, 6, 8, 10).Margin(0, listGutter, 0, 0).Gap(10).Radius(10).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("打开 " + f.room.User + " 的直播间").Transition(hoverFade)
	hover := b.Hovered()
	bg := t.SurfaceHover.Alpha(0)
	if hover {
		bg = t.SurfaceHover
	}
	dim := float32(1)
	if !f.live {
		dim = 0.55
	}
	b.Background(bg).Children(func() {
		ui.Box(c).Size(36, 36).Shrink(0).Opacity(dim).Children(func() {
			if !avatarImage(c, f.room.Avatar, 36) {
				ui.Box(c).Size(36, 36).Radius(18).Background(t.SurfacePressed)
			}
			ui.Box(c).Absolute().Right(-3).Bottom(-3).Size(18, 18).Radius(9).Background(inksOf(c).pop).Center().Children(func() {
				platformLogo(c, f.p, 14)
			})
		})
		ui.Column(c).Grow(1).Shrink(1).Gap(2).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ink := t.Text
				if !f.live {
					ink = t.TextMuted
				}
				ui.Text(c, f.room.User).FontSize(13).FontWeight(700).TextColor(ink).SingleLine().Ellipsis("…").Shrink(1)
				if f.live {
					ui.Box(c).Size(6, 6).Radius(3).Background(colLive).Shrink(0)
				}
			})
			sub := f.room.Title
			switch {
			case f.unknown:
				sub = "登录" + f.p.name + "后可看开播状态"
			case !f.live && sub != "":
				sub = "未开播 · " + sub
			case !f.live:
				sub = "未开播"
			}
			ui.Text(c, sub).FontSize(12).TextColor(inksOf(c).faint).SingleLine().Ellipsis("…")
		})
		if f.live && f.room.Online > 0 {
			ui.Text(c, count(f.room.Online)).FontSize(12).TextColor(inksOf(c).faint).FontFeatures("tnum").Shrink(0)
		}
		if s := f.special; s != nil {
			icon, label := iconBellOff, "开播提醒：关（点击开启）"
			if s.Notify {
				icon, label = iconBell, "开播提醒：开（点击关闭）"
			}
			if panelButton(c.Key("follow-bell-"+k), icon, label, false).Clicked() {
				a.setNotify(s, !s.Notify)
			}
		}
		if f.special != nil || hover {
			label := "设为特别关注"
			if f.special != nil {
				label = "取消特别关注"
			}
			if panelButton(c.Key("follow-star-"+k), iconStar, label, f.special != nil).Clicked() {
				a.setSpecial(f.p, f.room, f.special == nil)
			}
		}
	})
	a.playCard(b, roomURL(f.p.id, f.room.ID), func() {
		a.closeOverlay(overlayFollows)
		a.openRoom(f.p.live, f.room)
	}, func(m *ui.Menu) {
		s := f.special
		if m.Item("特别关注").Checked(s != nil).Chosen() {
			a.setSpecial(f.p, f.room, s == nil)
		}
		if s != nil && m.Item("开播提醒").Checked(s.Notify).Chosen() {
			a.setNotify(s, !s.Notify)
		}
	})
}
