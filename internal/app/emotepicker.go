package app

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	netimage "myvideo/internal/pics"
	"myvideo/internal/site"
	"myvideo/internal/vod"
)

// The emoji picker by the field a danmaku or a comment is written in: a
// smiling face that opens, over the field, the platform's emoji as its own
// box offers them, a grid of their pictures; one clicked is written at the
// end of what is being written, by the code the platform reads it by
// ([捂脸], [doge], 虎牙's /{dx), and the panel stays open for another.

// iconEmote is the picker's button.
var iconEmote = svgIcon(`<circle cx="12" cy="12" r="8.5"/><path d="M8.5 14a4 4 0 0 0 7 0"/><path d="M9 9.5h.01M15 9.5h.01" stroke-width="2.6"/>`)

// emoteItem is one emoji of a panel: what it is written as, its picture.
type emoteItem struct {
	code, url string
}

// emotePanel is a platform's emoji, for what they are written in, read
// once a run: again only after a read that failed, a while on.
type emotePanel struct {
	items     []emoteItem
	loadingAt time.Time         // when the read under way began; zero for none
	failed    time.Time         // when the last read failed
	byCode    map[string]string // the items' pictures by code
}

// pictures are the panel's emoji's pictures by code, for a field to draw
// them as; nil before it is read.
func (p *emotePanel) pictures() map[string]string {
	if p == nil {
		return nil
	}
	return p.byCode
}

// emotePanels are the panels by what they are for, as "live/huya" or
// "comment/douyin". Only the main thread touches them.
var emotePanels = map[string]*emotePanel{}

// emotePanelFor is the panel for key, made empty the first time.
func emotePanelFor(key string) *emotePanel {
	p := emotePanels[key]
	if p == nil {
		p = &emotePanel{}
		emotePanels[key] = p
	}
	return p
}

// emoteRetry is how long after a read that failed the panel is read again.
const emoteRetry = 30 * time.Second

// emoteReadFor is how long a read is waited for. Its answer may never
// come, the window that asked closed meanwhile (its Update drops what is
// posted then): the panel, shared by all of the platform's windows, is
// read again after that rather than stay loading.
const emoteReadFor = 20 * time.Second

// loading reports whether a read is under way.
func (p *emotePanel) loading() bool {
	return !p.loadingAt.IsZero() && time.Since(p.loadingAt) < emoteReadFor
}

// want reads the panel with fetch, off the main thread, unless it is read,
// being read, or failed just now; post runs the answer on the main thread.
func (p *emotePanel) want(fetch func(context.Context) ([]emoteItem, error), post func(func())) {
	if len(p.items) > 0 || p.loading() || time.Since(p.failed) < emoteRetry {
		return
	}
	began := time.Now()
	p.loadingAt = began
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), emoteReadFor-5*time.Second)
		defer cancel()
		items, err := fetch(ctx)
		post(func() {
			if p.loadingAt == began { // not a read given up on, a later one under way
				p.loadingAt = time.Time{}
			}
			if err != nil || len(items) == 0 {
				p.failed = time.Now()
				return
			}
			p.items = items
			p.byCode = make(map[string]string, len(items))
			for _, e := range items {
				p.byCode[e.code] = e.url
			}
		})
	}()
}

// emotesIn are the pictures of the panel's emoji text names, by code, for
// drawing what is sent from here as the platform will; nil for none, or
// before the panel is read.
func (p *emotePanel) emotesIn(text string) map[string]string {
	if p == nil || len(p.items) == 0 || text == "" {
		return nil
	}
	var m map[string]string
	for _, e := range p.items {
		if e.code != "" && strings.Contains(text, e.code) {
			if m == nil {
				m = map[string]string{}
			}
			m[e.code] = e.url
		}
	}
	return m
}

// liveEmoteFetch reads the room's emoji through l.
func liveEmoteFetch(l site.EmoteLister, d *site.Detail) func(context.Context) ([]emoteItem, error) {
	return func(ctx context.Context) ([]emoteItem, error) {
		es, err := l.LiveEmotes(ctx, d)
		out := make([]emoteItem, len(es))
		for i, e := range es {
			out[i] = emoteItem{e.Code, e.URL}
		}
		return out, err
	}
}

// commentEmoteFetch reads the emoji comments may write through ce.
func commentEmoteFetch(ce vod.CommentEmoter) func(context.Context) ([]emoteItem, error) {
	return func(ctx context.Context) ([]emoteItem, error) {
		es, err := ce.CommentEmotes(ctx)
		out := make([]emoteItem, len(es))
		for i, e := range es {
			out[i] = emoteItem{e.Code, e.URL}
		}
		return out, err
	}
}

// Sizes of the panel: its cells, the pictures in them, its columns.
const (
	emoteCell = 36
	emotePic  = 26
	emoteCols = 8
)

// emotePicker is the panel of p over btn while open: a click on an emoji
// is handed to pick, which puts it in the field.
func emotePicker(c *ui.Context, key string, btn ui.Element, open *bool, p *emotePanel, pick func(emoteItem)) {
	t := c.Theme()
	ui.PopoverBase(c.Key(key), btn, open, func(panel ui.Element) {
		panel.AttachTo(btn, ui.AnchorTop, ui.AnchorBottom).Margin(0, 0, 8, 0).Padding(8).
			Width(emoteCell*emoteCols+16+8).Radius(12).Background(inksOf(c).pop).Border(1, t.Border).
			Shadow(0, 8, 24, 0, inksOf(c).shadow).Label("表情").
			Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.96, Y: 4}, Exit: &ui.Motion{Scale: 0.98}})
		panel.Children(func() {
			switch {
			case len(p.items) == 0 && p.loading():
				ui.Text(c, "正在读取表情…").FontSize(13).TextColor(inksOf(c).faint).Padding(12)
			case len(p.items) == 0:
				ui.Text(c, "表情没读到，稍后再试").FontSize(13).TextColor(inksOf(c).faint).Padding(12)
			default:
				ui.Scroll(c.Key("emote-scroll")).MaxHeight(emoteCell*6 + 4).Children(func() {
					ui.Row(c.Key("emote-grid")).Wrap().Children(func() {
						for _, e := range p.items {
							if emoteCellView(c, e).Clicked() {
								pick(e)
							}
						}
					})
				})
			}
		})
	})
}

// emoteCellView is one emoji of the panel, its code its name.
func emoteCellView(c *ui.Context, e emoteItem) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key("emote-"+e.code)).Size(emoteCell, emoteCell).Radius(8).Center().Cursor(ui.CursorPointer).
		FocusRing(false).Label(e.code).Tooltip(e.code)
	if b.Hovered() || b.FocusVisible() {
		b.Background(t.SurfaceHover)
	}
	return b.Children(func() {
		netPic(c, e.url, netimage.Options{MaxSide: emoteSide, Fit: ui.Contain, Placeholder: ui.Transparent}).Size(emotePic, emotePic)
	})
}
