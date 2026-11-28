package geometry

// Arithmetic port of Pillow 13.0.0 libImaging/Resample.c. See LICENSE.pillow.
import (
	"context"
	"math"

	imagefx "github.com/goliatone/go-imagefx"
)

const precision = 22

func weight(x float64, f Filter) float64 {
	switch f {
	case Box:
		if x > -.5 && x <= .5 {
			return 1
		}
		return 0
	case Bilinear:
		x = math.Abs(x)
		if x < 1 {
			return 1 - x
		}
		return 0
	case Bicubic:
		x = math.Abs(x)
		if x < 1 {
			return math.FMA(math.FMA(1.5, x, -2.5)*x, x, 1)
		}
		if x < 2 {
			return math.FMA(math.FMA(x-5, x, 8), x, -4) * -.5
		}
		return 0
	case Hamming:
		x = math.Abs(x)
		if x == 0 {
			return 1
		}
		if x >= 1 {
			return 0
		}
		x *= math.Pi
		s, c := math.Sincos(x)
		return (s / x) * math.FMA(float64(float32(.46)), c, float64(float32(.54)))
	case Lanczos:
		if x < -3 || x >= 3 {
			return 0
		}
		return sinc(x) * sinc(x/3)
	}
	return 0
}
func sinc(x float64) float64 {
	if x == 0 {
		return 1
	}
	x *= math.Pi
	s, _ := math.Sincos(x)
	return s / x
}

type coefficients struct {
	bounds  [][2]int32
	weights []int32
	size    int
}

func coeffs(ctx context.Context, in int, lo, hi float64, n, k int, f Filter, scratch []float64) (coefficients, error) {
	c := coefficients{make([][2]int32, n), make([]int32, n*k), k}
	scale := float64(float32(hi)-float32(lo)) / float64(n)
	fs := math.Max(1, scale)
	sup := support(f) * fs
	inv := 1 / fs
	for xx := 0; xx < n; xx++ {
		if e := ctx.Err(); e != nil {
			return coefficients{}, e
		}
		center := math.FMA(float64(xx)+.5, scale, lo)
		start := max(0, int(center-sup+.5))
		end := min(in, int(center+sup+.5))
		count := end - start
		c.bounds[xx] = [2]int32{int32(start), int32(count)}
		sum := 0.0
		for x := 0; x < count; x++ {
			if x%256 == 0 {
				if e := ctx.Err(); e != nil {
					return coefficients{}, e
				}
			}
			v := weight((float64(x+start)-center+.5)*inv, f)
			scratch[x] = v
			sum += v
		}
		for x := 0; x < count; x++ {
			if x%256 == 0 {
				if e := ctx.Err(); e != nil {
					return coefficients{}, e
				}
			}
			v := scratch[x]
			if sum != 0 {
				v /= sum
			}
			if v < 0 {
				c.weights[xx*k+x] = int32(-.5 + v*(1<<precision))
			} else {
				c.weights[xx*k+x] = int32(.5 + v*(1<<precision))
			}
		}
	}
	return c, nil
}
func clip(v int32) byte { return byte(max(0, min(255, v>>precision))) }
func resample(ctx context.Context, b imagefx.Frame, r Request, p layout) (imagefx.Frame, error) {
	scratch := make([]float64, max(p.kx, p.ky))
	var cx, cy coefficients
	var e error
	if p.horizontal {
		cx, e = coeffs(ctx, int(b.Width), p.box[0], p.box[2], int(r.Width), p.kx, r.Filter, scratch)
		if e != nil {
			return imagefx.Frame{}, e
		}
	}
	if p.vertical {
		cy, e = coeffs(ctx, int(b.Height), p.box[1], p.box[3], int(r.Height), p.ky, r.Filter, scratch)
		if e != nil {
			return imagefx.Frame{}, e
		}
	}
	if !p.horizontal && !p.vertical {
		out := frame(b, r.Width, r.Height)
		for y := uint32(0); y < b.Height; y++ {
			if e = ctx.Err(); e != nil {
				return imagefx.Frame{}, e
			}
			copy(out.Pixels[y*out.Stride:(y+1)*out.Stride], b.Pixels[y*b.Stride:y*b.Stride+out.Stride])
		}
		return out, nil
	}
	if p.horizontalFirst {
		if p.horizontal {
			b, e = pass(ctx, b, r.Width, b.Height, cx, true)
			if e != nil {
				return imagefx.Frame{}, e
			}
		}
		if p.vertical {
			b, e = pass(ctx, b, b.Width, r.Height, cy, false)
		}
	} else {
		if p.vertical {
			b, e = pass(ctx, b, b.Width, r.Height, cy, false)
			if e != nil {
				return imagefx.Frame{}, e
			}
		}
		if p.horizontal {
			b, e = pass(ctx, b, r.Width, b.Height, cx, true)
		}
	}
	return b, e
}
func pass(ctx context.Context, b imagefx.Frame, w, h uint32, c coefficients, horizontal bool) (imagefx.Frame, error) {
	out := frame(b, w, h)
	channels := int(b.Format.Channels())
	for y := 0; y < int(h); y++ {
		for x := 0; x < int(w); x++ {
			if x%256 == 0 {
				if e := ctx.Err(); e != nil {
					return imagefx.Frame{}, e
				}
			}
			at := y
			if horizontal {
				at = x
			}
			start, count := int(c.bounds[at][0]), int(c.bounds[at][1])
			weights := c.weights[at*c.size:]
			for ch := 0; ch < channels; ch++ {
				sum := int32(1 << (precision - 1))
				for i := 0; i < count; i++ {
					if i%256 == 0 {
						if e := ctx.Err(); e != nil {
							return imagefx.Frame{}, e
						}
					}
					index := (start+i)*int(b.Stride) + x*channels + ch
					if horizontal {
						index = y*int(b.Stride) + (start+i)*channels + ch
					}
					sum += int32(b.Pixels[index]) * weights[i]
				}
				out.Pixels[(y*int(w)+x)*channels+ch] = clip(sum)
			}
		}
	}
	return out, nil
}
