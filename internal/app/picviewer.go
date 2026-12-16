package app

import (
	"cmp"
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"myvideo/internal/vod"
)

// The picture viewer, after MyDouyin's: a comment's pictures, its sticker
// or an emoji in it, clicked, open over the window on a dark backdrop, as
// large as the window lets them. ← → or the round arrows go through the
// comment's pictures; Esc, the × or a click beside closes it.

// picViewer is what the viewer shows: pics, the one at at.
type picViewer struct {
	open bool
	pics []vod.Picture
	at   int
	// label names the viewer ("查看评论图片" when empty); closed is told,
	// once, which picture it showed last as it closes.
	label  string
	closed func(at int)
}

var (
	iconPicPrev = svgIcon(`<path d="M14.5 6l-6 6 6 6"/>`)
	iconPicNext = svgIcon(`<path d="M9.5 6l6 6-6 6"/>`)
)

// openPictures shows pics in the viewer, from the one at at.
func (vw *videoWindow) openPictures(pics []vod.Picture, at int) {
	if len(pics) == 0 {
		return
	}
	if at < 0 || at >= len(pics) {
		at = 0
	}
	vw.viewer = picViewer{open: true, pics: pics, at: at}
}

func (v *picViewer) step(d int) {
	if n := len(v.pics); n > 1 {
		v.at = ((v.at+d)%n + n) % n
	}
}

// picViewerView is the viewer, while it is open.
func (vw *videoWindow) picViewerView(c *ui.Context) {
	v := &vw.viewer
	if !v.open || len(v.pics) == 0 {
		v.open = false
		if f := v.closed; f != nil {
			v.closed = nil
			f(v.at)
		}
		return
	}
	pic := v.pics[v.at]
	large := pic.Large()
	src, _ := netPicLoad(c, large, netimage.Options{MaxSide: 2048})
	if src == nil && pic.Thumb != "" && pic.Thumb != large {
		src, _ = netPicLoad(c, pic.Thumb, netimage.Options{MaxSide: 360}) // the list's, while the large one comes
	}
	w, h := c.Size()
	stageW, stageH := max(float32(320), w-140), max(float32(240), h-150)
	drawW, drawH := float32(320), float32(320)
	if b, ok := src.(*ui.Bitmap); ok && b != nil {
		iw, ih := b.Size()
		if iw > 0 && ih > 0 {
			bw, bh := float32(iw), float32(ih)
			fit := min(stageW/bw, stageH/bh)
			fit = min(fit, max(2, 160/max(bw, bh))) // an emoji grows to 160 at least, a picture to twice its size at most
			drawW, drawH = bw*fit, bh*fit
		}
	}
	ui.DialogBase(c.Key("pic-viewer"), &v.open, func(back, panel ui.Element) {
		if panel.OverlayShortcut(0, ui.KeyLeft) {
			v.step(-1)
		}
		if panel.OverlayShortcut(0, ui.KeyRight) {
			v.step(1)
		}
		back.Background(ui.RGBA(0, 0, 0, 0.78))
		panel.Gap(10).Padding(12, 16, 16, 16).Radius(14).Background(ui.RGBA(24, 24, 24, 0.96)).
			Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.5)).Label(cmp.Or(v.label, "查看评论图片"))
		panel.Children(func() {
			ui.Row(c.Key("pv-bar")).Gap(4).AlignItems(ui.Center).Children(func() {
				title := "图片"
				if len(v.pics) > 1 {
					title = fmt.Sprintf("%d / %d", v.at+1, len(v.pics))
				}
				ui.Text(c, title).FontSize(13).FontWeight(700).FontFeatures("tnum").TextColor(colOnMedia).Grow(1)
				if viewerButton(c, "pv-copy", iconCopy, "复制图片链接").Clicked() {
					mygo.Clipboard.WriteText(large)
					vw.say("图片链接已复制")
				}
				if viewerButton(c, "pv-open", iconOpenPage, "在浏览器中打开").Clicked() {
					_ = mygo.Shell.OpenExternal(large)
				}
				if viewerButton(c, "pv-close", iconClear, "关闭（Esc）").Clicked() {
					v.open = false
				}
			})
			ui.Row(c.Key("pv-stage")).Gap(10).AlignItems(ui.Center).Children(func() {
				many := len(v.pics) > 1
				if many && viewerNav(c, "pv-prev", iconPicPrev, "上一张（←）").Clicked() {
					v.step(-1)
				}
				box := ui.Box(c.Key("pv-pic")).Size(min(stageW, max(240, drawW)), min(stageH, max(200, drawH))).Radius(8).Clip().Center()
				box.Children(func() {
					if src == nil {
						ui.Spinner(c)
						return
					}
					ui.Image(c, src).Size(drawW, drawH).Fit(ui.Contain).Label("评论图片")
				})
				if many && viewerNav(c, "pv-next", iconPicNext, "下一张（→）").Clicked() {
					v.step(1)
				}
			})
		})
	})
}

// viewerButton is a small icon button of the viewer's bar.
func viewerButton(c *ui.Context, key string, icon *ui.SVG, label string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Size(30, 30).Radius(15).Center().FocusRing(false).Cursor(ui.CursorPointer).Label(label).Tooltip(label)
	bg := ui.Transparent
	if b.Hovered() {
		bg = ui.RGBA(255, 255, 255, 0.12)
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	return b.TextColor(colOnMedia).Children(func() { pressedIcon(c, b, icon, 16) })
}

// viewerNav is a round arrow beside the picture.
func viewerNav(c *ui.Context, key string, icon *ui.SVG, label string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Size(34, 34).Shrink(0).Radius(17).Center().FocusRing(false).Cursor(ui.CursorPointer).Label(label).Tooltip(label)
	bg := ui.RGBA(255, 255, 255, 0.1)
	if b.Hovered() {
		bg = ui.RGBA(255, 255, 255, 0.22)
	}
	return b.Background(bg).TextColor(colOnMedia).Children(func() { pressedIcon(c, b, icon, 16) })
}
