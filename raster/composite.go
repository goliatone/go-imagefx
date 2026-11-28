package raster

import "context"

// AlphaComposite returns owned RGBA pixels with source over destination. Inputs
// are straight-alpha, read-only, and may alias. Integer coefficients reproduce
// the Pillow 13 seven-bit rounding contract (see LICENSE.pillow).
func AlphaComposite(ctx context.Context, dst, src Buffer) (Buffer, error) {
	if e := ctx.Err(); e != nil {
		return Buffer{}, e
	}
	if dst.Validate() != nil || src.Validate() != nil || dst.Channels != 4 || src.Channels != 4 || dst.Width != src.Width || dst.Height != src.Height {
		return Buffer{}, ErrInvalid
	}
	out := dst
	out.Pixels = make([]byte, len(dst.Pixels))
	div255 := func(v uint32) uint32 { return ((v >> 8) + v) >> 8 }
	for y := 0; y < dst.Height; y++ {
		if e := ctx.Err(); e != nil {
			return Buffer{}, e
		}
		for x := 0; x < dst.Width; x++ {
			i := (y*dst.Width + x) * 4
			a, b := dst.Pixels[i:i+4], src.Pixels[i:i+4]
			if b[3] == 0 {
				copy(out.Pixels[i:i+4], a)
				continue
			}
			blend := uint32(a[3]) * uint32(255-b[3])
			outa := uint32(b[3])*255 + blend
			c1 := uint32(b[3]) * 255 * 255 * 128 / outa
			c2 := 255*128 - c1
			for c := 0; c < 3; c++ {
				v := uint32(b[c])*c1 + uint32(a[c])*c2
				out.Pixels[i+c] = byte(div255(v+(128<<7)) >> 7)
			}
			out.Pixels[i+3] = byte(div255(outa + 128))
		}
	}
	return out, nil
}
