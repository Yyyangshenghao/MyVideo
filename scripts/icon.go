//go:build ignore

// Draws resources/icon.png, the app's icon: DESIGN.md's charcoal, a
// near-white play mark, and the one signal color, the live dot.
//
//	go run scripts/icon.go
package main

import (
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
)

const size = 1024

// The macOS icon grid: an 824px body in the middle, its corners 185px.
const (
	body   = 824
	inset  = (size - body) / 2
	corner = 185
)

type rgba struct{ r, g, b, a float64 } // straight, 0–1

func hex(s string) rgba {
	var v [3]float64
	for i := range v {
		var n int
		for _, c := range s[1+2*i : 3+2*i] {
			n *= 16
			switch {
			case c >= '0' && c <= '9':
				n += int(c - '0')
			default:
				n += int(c-'A') + 10
			}
		}
		v[i] = float64(n) / 255
	}
	return rgba{v[0], v[1], v[2], 1}
}

func mix(a, b rgba, t float64) rgba {
	return rgba{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t, a.a + (b.a-a.a)*t}
}

// over puts src over dst, src's alpha scaled by cov.
func over(dst, src rgba, cov float64) rgba {
	a := src.a * cov
	out := dst.a*(1-a) + a
	if out == 0 {
		return rgba{}
	}
	f := func(d, s float64) float64 { return (s*a + d*dst.a*(1-a)) / out }
	return rgba{f(dst.r, src.r), f(dst.g, src.g), f(dst.b, src.b), out}
}

func clamp(x float64) float64 { return math.Max(0, math.Min(1, x)) }

// cover is how much of a pixel a shape at signed distance d covers.
func cover(d float64) float64 { return clamp(0.5 - d) }

func roundRect(x, y, x0, y0, w, h, r float64) float64 {
	cx, cy := x0+w/2, y0+h/2
	qx := math.Abs(x-cx) - (w/2 - r)
	qy := math.Abs(y-cy) - (h/2 - r)
	return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - r
}

func circle(x, y, cx, cy, r float64) float64 { return math.Hypot(x-cx, y-cy) - r }

// triangle is the signed distance to the triangle a b c.
func triangle(x, y float64, p [3][2]float64) float64 {
	d := math.Inf(1)
	sign := 1.0
	inside := true
	var s0 float64
	for i := range 3 {
		ax, ay := p[i][0], p[i][1]
		bx, by := p[(i+1)%3][0], p[(i+1)%3][1]
		ex, ey := bx-ax, by-ay
		wx, wy := x-ax, y-ay
		t := clamp((wx*ex + wy*ey) / (ex*ex + ey*ey))
		d = math.Min(d, math.Hypot(wx-ex*t, wy-ey*t))
		s := ex*wy - ey*wx
		if i == 0 {
			s0 = s
		} else if s*s0 < 0 {
			inside = false
		}
	}
	if inside {
		sign = -1
	}
	return sign * d
}

func main() {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	top, bottom := hex("#2A2A2A"), hex("#121212")
	ink, inkLow := hex("#FFFFFF"), hex("#D6D6D6")
	live := hex("#FF4D5E")

	// The play mark, its corners rounded by r: optically centered, a
	// little right of the middle.
	const r = 36
	play := [3][2]float64{{408 + r*0.9, 318 + r*1.6}, {408 + r*0.9, 706 - r*1.6}, {730 - r*1.8, 512}}
	const dotX, dotY, dotR = 712, 318, 50

	for py := range size {
		for px := range size {
			x, y := float64(px)+0.5, float64(py)+0.5
			var c rgba

			// A soft shadow under the body.
			sd := roundRect(x, y, inset, inset+14, body, body, corner)
			c = over(c, rgba{0, 0, 0, 0.38}, clamp(1-(sd+4)/36)*clamp(1-(sd+4)/36))

			bd := roundRect(x, y, inset, inset, body, body, corner)
			fill := mix(top, bottom, clamp((y-inset)/body))
			c = over(c, fill, cover(bd))
			// A hairline of light along the top edge.
			rim := clamp(1-math.Abs(bd+1.5)/1.5) * clamp(1-(y-inset)/(body*0.5))
			c = over(c, rgba{1, 1, 1, 0.10}, rim)

			pd := triangle(x, y, play) - r
			c = over(c, mix(ink, inkLow, clamp((y-318)/388)), cover(pd))

			// The live dot, like a studio's tally light, with a faint glow.
			dd := circle(x, y, dotX, dotY, dotR)
			c = over(c, rgba{live.r, live.g, live.b, 0.22}, clamp(1-(dd)/40)*clamp(1-(dd)/40)*cover(bd))
			c = over(c, live, cover(dd))

			img.SetNRGBA(px, py, color.NRGBA{uint8(c.r*255 + 0.5), uint8(c.g*255 + 0.5), uint8(c.b*255 + 0.5), uint8(c.a*255 + 0.5)})
		}
	}
	f, err := os.Create("resources/icon.png")
	if err != nil {
		log.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}
