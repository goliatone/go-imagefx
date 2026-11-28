package raster

import (
	"bytes"
	"context"
	"math"
	"strconv"
)

// Rotate uses pixel-edge center geometry and transparent expansion. Exact quarter
// turns permute bytes, preserving hidden RGB independently of interpolation.
func Rotate(ctx context.Context, b Buffer, degrees float64, expand bool, filter Filter) (Buffer, error) {
	if e := ctx.Err(); e != nil {
		return Buffer{}, e
	}
	if b.Validate() != nil || math.IsNaN(degrees) || math.IsInf(degrees, 0) {
		return Buffer{}, ErrInvalid
	}
	degrees = math.Mod(math.Mod(degrees, 360)+360, 360)
	if degrees == 0 {
		return Buffer{b.Width, b.Height, b.Channels, bytes.Clone(b.Pixels)}, nil
	}
	if degrees == 180 || (degrees == 90 || degrees == 270) && (expand || b.Width == b.Height) {
		w, h := b.Width, b.Height
		if degrees != 180 {
			w, h = h, w
		}
		out := Buffer{w, h, b.Channels, make([]byte, w*h*b.Channels)}
		for y := 0; y < h; y++ {
			if e := ctx.Err(); e != nil {
				return Buffer{}, e
			}
			for x := 0; x < w; x++ {
				sx, sy := b.Width-1-x, b.Height-1-y
				if degrees == 90 {
					sx, sy = b.Width-1-y, x
				} else if degrees == 270 {
					sx, sy = y, b.Height-1-x
				}
				copy(out.Pixels[(y*w+x)*b.Channels:], b.Pixels[(sy*b.Width+sx)*b.Channels:][:b.Channels])
			}
		}
		return out, nil
	}
	a := -degrees * math.Pi / 180
	round15 := func(v float64) float64 { n, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'f', 15, 64), 64); return n }
	m := [6]float64{round15(math.Cos(a)), round15(math.Sin(a)), 0, round15(-math.Sin(a)), round15(math.Cos(a)), 0}
	w, h := b.Width, b.Height
	cx, cy := float64(w)/2, float64(h)/2
	m[2], m[5] = m[0]*-cx+m[1]*-cy+cx, m[3]*-cx+m[4]*-cy+cy
	transform := func(x, y float64) (float64, float64) { return m[0]*x + m[1]*y + m[2], m[3]*x + m[4]*y + m[5] }
	if expand {
		loX, loY, hiX, hiY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		for _, p := range [][2]float64{{0, 0}, {float64(w), 0}, {float64(w), float64(h)}, {0, float64(h)}} {
			x, y := transform(p[0], p[1])
			loX, loY, hiX, hiY = min(loX, x), min(loY, y), max(hiX, x), max(hiY, y)
		}
		nw, nh := int(math.Ceil(hiX)-math.Floor(loX)), int(math.Ceil(hiY)-math.Floor(loY))
		m[2], m[5] = transform(-float64(nw-w)/2, -float64(nh-h)/2)
		w, h = nw, nh
	}
	return Affine(ctx, b, w, h, m, filter)
}
