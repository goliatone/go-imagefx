package geometry

import (
	"context"
	fx "github.com/goliatone/go-imagefx"
)

// reduce preserves Pillow Reduce.c's 24-bit float32-derived reciprocal, including
// partial edge blocks. Power-of-two specializations yield the same integer result.
// Input RGBA is already premultiplied when required; do not round-trip alpha here.
func reduce(ctx context.Context, b fx.Frame, xs, ys uint32) (fx.Frame, error) {
	out := frame(b, (b.Width-1)/xs+1, (b.Height-1)/ys+1)
	channels := b.Format.Channels()
	for y := uint32(0); y < out.Height; y++ {
		for x := uint32(0); x < out.Width; x++ {
			if e := ctx.Err(); e != nil {
				return fx.Frame{}, e
			}
			nx, ny := min(xs, b.Width-x*xs), min(ys, b.Height-y*ys)
			area := nx * ny
			multiplier := uint32(float32(4294967296) / float32(area*256))
			var sum [4]uint32
			for c := range channels {
				sum[c] = area / 2
			}
			for yy := range ny {
				for xx := range nx {
					if xx%256 == 0 {
						if e := ctx.Err(); e != nil {
							return fx.Frame{}, e
						}
					}
					i := (y*ys+yy)*b.Stride + (x*xs+xx)*channels
					for c := range channels {
						sum[c] += uint32(b.Pixels[i+c])
					}
				}
			}
			for c := range channels {
				out.Pixels[y*out.Stride+x*channels+c] = byte((sum[c] * multiplier) >> 24)
			}
		}
	}
	return out, ctx.Err()
}
