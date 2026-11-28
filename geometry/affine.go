package geometry

// Arithmetic port of Pillow 13.0.0 libImaging/Geometry.c. See LICENSE.pillow.
import (
	"context"
	"math"

	imagefx "github.com/goliatone/go-imagefx"
)

func fixedCorner(a [6]float64, x, y float64) bool {
	return math.Abs(float64(x*a[0])+float64(y*a[1])+a[2]) < 32768 && math.Abs(float64(x*a[3])+float64(y*a[4])+a[5]) < 32768
}
func affine(ctx context.Context, b imagefx.Frame, r Request) (imagefx.Frame, error) {
	out := frame(b, r.Width, r.Height)
	a := r.Matrix
	if r.Operation == ResizeOp {
		a = [6]float64{float64(b.Width) / float64(r.Width), 0, 0, 0, float64(b.Height) / float64(r.Height), 0}
	}
	scale := a[1] == 0 && a[3] == 0
	fixed := !scale && fixedCorner(a, 0, 0) && fixedCorner(a, float64(r.Width), float64(r.Height)) && fixedCorner(a, 0, float64(r.Height)) && fixedCorner(a, float64(r.Width), 0)
	var f [6]int64
	if fixed {
		for _, i := range []int{0, 1, 3, 4} {
			f[i] = int64(math.Floor(a[i]*65536 + .5))
		}
		f[2] = int64(math.Floor((a[2]+float64(a[0]*.5)+float64(a[1]*.5))*65536 + .5))
		f[5] = int64(math.Floor((a[5]+float64(a[3]*.5)+float64(a[4]*.5))*65536 + .5))
	}
	xo := a[2] + float64(a[1]*.5) + float64(a[0]*.5)
	yo := a[5] + float64(a[4]*.5) + float64(a[3]*.5)
	channels := int(b.Format.Channels())
	for y := 0; y < int(r.Height); y++ {
		xx, yy := xo, yo
		fx, fy := f[2], f[5]
		for x := 0; x < int(r.Width); x++ {
			if x%256 == 0 {
				if e := ctx.Err(); e != nil {
					return imagefx.Frame{}, e
				}
			}
			sx, sy := xx, yy
			if r.Filter != Nearest {
				sx = math.FMA(a[0], float64(x)+.5, a[1]*(float64(y)+.5)) + a[2]
				sy = math.FMA(a[3], float64(x)+.5, a[4]*(float64(y)+.5)) + a[5]
			} else if fixed {
				sx = float64(fx >> 16)
				sy = float64(fy >> 16)
			}
			if sx >= 0 && sx < float64(b.Width) && sy >= 0 && sy < float64(b.Height) {
				dst := out.Pixels[(y*int(r.Width)+x)*channels:]
				if r.Filter == Nearest {
					index := int(sy)*int(b.Stride) + int(sx)*channels
					copy(dst[:channels], b.Pixels[index:index+channels])
				} else {
					sample(b, dst, sx, sy, r.Filter)
				}
			}
			xx += a[0]
			if !scale {
				yy += a[3]
			}
			fx += f[0]
			fy += f[3]
		}
		xo += a[1]
		yo += a[4]
		f[2] += f[1]
		f[5] += f[4]
	}
	return out, nil
}

// Explicit FMA preserves the qualified native rounding in WASM as well as Go.
func lerp(a, b, d float64) float64 { return math.FMA(b-a, d, a) }
func cubic(v1, v2, v3, v4, d float64) float64 {
	p1 := v2
	p2 := -v1 + v3
	p3 := 2*(v1-v2) + v3 - v4
	p4 := -v1 + v2 - v3 + v4
	return math.FMA(d, math.FMA(d, math.FMA(d, p4, p3), p2), p1)
}
func sample(b imagefx.Frame, dst []byte, sx, sy float64, f Filter) {
	sx -= .5
	sy -= .5
	x, y := int(math.Floor(sx)), int(math.Floor(sy))
	dx, dy := sx-float64(x), sy-float64(y)
	channels := int(b.Format.Channels())
	if f == Bicubic {
		x--
		y--
	}
	for ch := 0; ch < channels; ch++ {
		var rows [4]float64
		n := 2
		if f == Bicubic {
			n = 4
		}
		for j := 0; j < n; j++ {
			if j > 0 && (y+j < 0 || y+j >= int(b.Height)) {
				rows[j] = rows[j-1]
				continue
			}
			iy := max(0, min(int(b.Height)-1, y+j))
			var cols [4]float64
			for i := 0; i < n; i++ {
				ix := max(0, min(int(b.Width)-1, x+i))
				cols[i] = float64(b.Pixels[iy*int(b.Stride)+ix*channels+ch])
			}
			if f == Bicubic {
				rows[j] = cubic(cols[0], cols[1], cols[2], cols[3], dx)
			} else {
				rows[j] = lerp(cols[0], cols[1], dx)
			}
		}
		var v float64
		if f == Bicubic {
			v = cubic(rows[0], rows[1], rows[2], rows[3], dy)
		} else {
			v = lerp(rows[0], rows[1], dy)
		}
		dst[ch] = byte(math.Max(0, math.Min(255, v)))
	}
}
