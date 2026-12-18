package imagefx

import "math"

// PrepareScreen returns a tight unweighted exposure plane. Coverage may be
// fractional in Studio. For raw kernel requests it is binary support.
func PrepareScreen(f Frame, midtone, detail float64, fractional bool, check func() error) ([]byte, error) {
	if f.Format != Transmission8 || !(midtone >= .5 && midtone <= 2.5 && detail >= 0 && detail <= 1) || check == nil {
		return nil, ErrInvalid
	}
	if e := f.Validate(DefaultLimits()); e != nil {
		return nil, e
	}
	var lut [256]float64
	for i := range lut {
		q := float64(i) / 255
		if midtone == 1 {
			lut[i] = float64(i)
			continue
		}
		a, b := math.Pow(q, midtone), math.Pow(1-q, midtone)
		lut[i] = 255 * a / (a + b)
	}
	w, h := int(f.Width), int(f.Height)
	out := make([]byte, w*h)
	for y := 0; y < h; y++ {
		if e := check(); e != nil {
			return nil, e
		}
		for x := 0; x < w; x++ {
			if len(f.Support) > 0 && f.Support[y*int(f.SupportStride)+x] == 0 {
				continue
			}
			q := lut[f.Pixels[y*int(f.Stride)+x]]
			if detail > 0 {
				var sum, weight float64
				for yy := max(0, y-1); yy <= min(h-1, y+1); yy++ {
					for xx := max(0, x-1); xx <= min(w-1, x+1); xx++ {
						a := 1.
						if len(f.Support) > 0 {
							a = float64(f.Support[yy*int(f.SupportStride)+xx])
							if !fractional && a > 0 {
								a = 1
							}
						}
						sum += a * lut[f.Pixels[yy*int(f.Stride)+xx]]
						weight += a
					}
				}
				// Restrict sharpening to narrow peaks and troughs. Boosting
				// both sides of a step cancels when the cell is averaged.
				delta := q - sum/weight
				if delta != 0 {
					for _, dir := range [4][2]int{{2, 0}, {0, 2}, {2, 2}, {2, -2}} {
						dx, dy := dir[0], dir[1]
						if x < dx || x+dx >= w || y < max(dy, -dy) || y+max(dy, -dy) >= h {
							continue
						}
						if len(f.Support) > 0 && (f.Support[(y-dy)*int(f.SupportStride)+x-dx] == 0 || f.Support[(y+dy)*int(f.SupportStride)+x+dx] == 0) {
							continue
						}
						a, b := lut[f.Pixels[(y-dy)*int(f.Stride)+x-dx]], lut[f.Pixels[(y+dy)*int(f.Stride)+x+dx]]
						if (q-a)*delta > 0 && (q-b)*delta > 0 {
							q += detail * delta
							break
						}
					}
				}
			}
			out[y*w+x] = byte(min(255., max(0., q+.5)))
		}
	}
	return out, nil
}
