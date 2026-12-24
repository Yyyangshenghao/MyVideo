package media

// Sprites are pictures that fly over a Layer's video, under the window's
// own UI: the danmaku. Each is a CALayer the system moves by itself, on the
// display's every refresh, where drawn by the UI each step costs a frame of
// the whole window. They live in the layer's host view, over the video, and
// are clipped as the video is. Not in MyDouyin's internal/media.
//
// Coordinates are window points from the top left of the picture's box
// (PlaceIn's picture). All methods run on the main thread.

import (
	"image"
	"structs"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

type sprite struct {
	layer objc.ID
	w, h  float64
}

type frameRateRange struct {
	_                           structs.HostLayout
	Minimum, Maximum, Preferred float32
}

var cg = sync.OnceValue(func() (f struct {
	colorSpaceNamed func(name uintptr) uintptr
	newContext      func(data uintptr, w, h, bits, stride, space uintptr, info uint32) uintptr
	data            func(ctx uintptr) unsafe.Pointer
	stride          func(ctx uintptr) uintptr
	newImage        func(ctx uintptr) uintptr
	releaseContext  func(ctx uintptr)
	releaseImage    func(img uintptr)
	srgb            uintptr
}) {
	h, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return f
	}
	purego.RegisterLibFunc(&f.colorSpaceNamed, h, "CGColorSpaceCreateWithName")
	purego.RegisterLibFunc(&f.newContext, h, "CGBitmapContextCreate")
	purego.RegisterLibFunc(&f.data, h, "CGBitmapContextGetData")
	purego.RegisterLibFunc(&f.stride, h, "CGBitmapContextGetBytesPerRow")
	purego.RegisterLibFunc(&f.newImage, h, "CGBitmapContextCreateImage")
	purego.RegisterLibFunc(&f.releaseContext, h, "CGContextRelease")
	purego.RegisterLibFunc(&f.releaseImage, h, "CGImageRelease")
	if name, err := purego.Dlsym(h, "kCGColorSpaceSRGB"); err == nil {
		f.srgb = f.colorSpaceNamed(**(**uintptr)(unsafe.Pointer(&name)))
	}
	return f
})

// cgImage is img as a CGImage, to release; 0 when it cannot be made.
func cgImage(img *image.RGBA) uintptr {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	f := cg()
	if w <= 0 || h <= 0 || f.srgb == 0 {
		return 0
	}
	const premultipliedLast = 1
	ctx := f.newContext(0, uintptr(w), uintptr(h), 8, 0, f.srgb, premultipliedLast)
	if ctx == 0 {
		return 0
	}
	defer f.releaseContext(ctx)
	p, stride := f.data(ctx), int(f.stride(ctx))
	if p == nil {
		return 0
	}
	out := unsafe.Slice((*byte)(p), stride*h)
	for y := range h {
		copy(out[y*stride:y*stride+w*4], img.Pix[y*img.Stride:])
	}
	return f.newImage(ctx)
}

// withoutActions commits what f changes with none of Core Animation's own
// animations.
func withoutActions(f func()) {
	t := objc.ID(objc.GetClass("CATransaction"))
	t.Send(sel("begin"))
	t.Send(sel("setDisableActions:"), true)
	f()
	t.Send(sel("commit"))
}

// Scale is the pixels per point of the window the layer is in.
func (v *Layer) Scale() float64 {
	defer autorelease()()
	if v.window == 0 {
		return 1
	}
	return objc.Send[float64](objc.ID(v.window), sel("backingScaleFactor"))
}

// placeSprites has the sprites' box follow the picture's, clipped as it is:
// clip is within the picture, both from their top left, in a host view of
// height hostH, flipped or not. PlaceIn calls it with actions disabled.
func (v *Layer) placeSprites(x, y, w, h, mx, my, mw, mh float64) {
	if v.stage == 0 {
		return
	}
	// The stage's own space is flipped, y from the picture's top; its origin
	// stands where the clip starts in the picture.
	v.stage.Send(sel("setBounds:"), layerRect{X: mx, Y: my, W: mw, H: mh})
	v.stage.Send(sel("setPosition:"), layerPoint{X: x + mx + mw/2, Y: y + (h - my - mh) + mh/2})
}

// SetSprite gives sprite id its picture, of scale pixels a point, making
// the sprite out of sight (MoveSprite) if there is none.
func (v *Layer) SetSprite(id int, img *image.RGBA, scale float64) {
	defer autorelease()()
	if v.layer == 0 || v.view == 0 || scale <= 0 {
		return
	}
	withoutActions(func() {
		if v.stage == 0 {
			v.stage = objc.ID(objc.GetClass("CALayer")).Send(sel("new"))
			v.stage.Send(sel("setMasksToBounds:"), true)
			v.stage.Send(sel("setGeometryFlipped:"), !objc.Send[bool](v.view.Send(sel("layer")), sel("isGeometryFlipped")))
			v.view.Send(sel("layer")).Send(sel("addSublayer:"), v.stage)
			f := v.frame
			v.placeSprites(f[0], f[1], f[2], f[3], f[4], f[3]-f[5]-f[7], f[6], f[7])
		}
		s := v.sprites[id]
		if s == nil {
			s = &sprite{layer: objc.ID(objc.GetClass("CALayer")).Send(sel("new"))}
			s.layer.Send(sel("setAnchorPoint:"), layerPoint{})
			s.layer.Send(sel("setHidden:"), true)
			v.stage.Send(sel("addSublayer:"), s.layer)
			if v.sprites == nil {
				v.sprites = map[int]*sprite{}
			}
			v.sprites[id] = s
		}
		pic := cgImage(img)
		if pic == 0 {
			return
		}
		s.w, s.h = float64(img.Rect.Dx())/scale, float64(img.Rect.Dy())/scale
		s.layer.Send(sel("setContents:"), objc.ID(pic))
		cg().releaseImage(pic)
		s.layer.Send(sel("setContentsScale:"), scale)
		s.layer.Send(sel("setBounds:"), layerRect{W: s.w, H: s.h})
	})
}

// MoveSprite puts sprite id's top left at x, y, moving left from there at
// speed points a second until it is out of the picture; 0 stands still.
// One in front is over the others.
func (v *Layer) MoveSprite(id int, x, y, speed float64, front bool) {
	defer autorelease()()
	s := v.sprites[id]
	if s == nil {
		return
	}
	withoutActions(func() {
		z := 0.0
		if front {
			z = 1
		}
		s.layer.Send(sel("setZPosition:"), z)
		s.layer.Send(sel("setHidden:"), false)
		s.layer.Send(sel("removeAnimationForKey:"), nsString("fly"))
		if speed <= 0 || x+s.w <= 0 {
			s.layer.Send(sel("setPosition:"), layerPoint{X: x, Y: y})
			return
		}
		// Its own place is where it ends, out of sight, so that it stays
		// away once the animation is over.
		s.layer.Send(sel("setPosition:"), layerPoint{X: -s.w, Y: y})
		a := objc.ID(objc.GetClass("CABasicAnimation")).Send(sel("animationWithKeyPath:"), nsString("position.x"))
		number := func(f float64) objc.ID {
			return objc.ID(objc.GetClass("NSNumber")).Send(sel("numberWithDouble:"), f)
		}
		a.Send(sel("setFromValue:"), number(x))
		a.Send(sel("setToValue:"), number(-s.w))
		a.Send(sel("setDuration:"), (x+s.w)/speed)
		a.Send(sel("setTimingFunction:"), objc.ID(objc.GetClass("CAMediaTimingFunction")).Send(sel("functionWithName:"), nsString("linear")))
		// The display's every refresh: a slower rate judders (askDanmakuFrame).
		if objc.Send[bool](a, sel("respondsToSelector:"), sel("setPreferredFrameRateRange:")) { // macOS 12
			if screen := objc.ID(v.window).Send(sel("screen")); screen != 0 {
				if hz := float32(objc.Send[int](screen, sel("maximumFramesPerSecond"))); hz >= 60 {
					a.Send(sel("setPreferredFrameRateRange:"), frameRateRange{Minimum: min(80, hz), Maximum: hz, Preferred: hz})
				}
			}
		}
		s.layer.Send(sel("addAnimation:forKey:"), a, nsString("fly"))
	})
}

// DropSprite takes sprite id away.
func (v *Layer) DropSprite(id int) {
	defer autorelease()()
	s := v.sprites[id]
	if s == nil {
		return
	}
	delete(v.sprites, id)
	withoutActions(func() {
		s.layer.Send(sel("removeAllAnimations"))
		s.layer.Send(sel("removeFromSuperlayer"))
	})
	s.layer.Send(sel("release"))
}

// closeSprites lets go of them all, and their stage.
func (v *Layer) closeSprites() {
	for id := range v.sprites {
		v.DropSprite(id)
	}
	v.stage.Send(sel("removeFromSuperlayer"))
	v.stage.Send(sel("release"))
	v.stage = 0
}
