package kernels

import (
	fx "github.com/goliatone/go-imagefx"
	"math"
)

// Coordinates in lattice steps. The fixed sub-site offset avoids aligning
// stamp boundaries with every pixel center at integer pitches.
const fmX, fmY = fx.StampOffsetX, fx.StampOffsetY

type stampField struct {
	*screenSpace
	step, rx, ry float64
}

func (s *screenSpace) stamps() stampField {
	radius := fx.StampRadius(s.shape)
	f := stampField{s, float64(s.cell) / (2 * radius), radius, radius}
	if s.shape == fx.ScreenLine {
		f.rx *= 4
	}
	return f
}
func (f stampField) contains(x, y float64) bool {
	if f.shape == fx.ScreenLine {
		return math.Abs(x) <= f.rx && math.Abs(y) <= f.ry
	}
	return fx.ScreenDistance(f.shape, x, y) <= f.rx*f.rx
}

// Calibrate the union, not the number of stamps. A wrapped reference
// pixel first becomes marked at the minimum rank of its covering stamps.
func (f stampField) calibrate(g fx.ScreenGeometry, check func() error) ([256]int, error) {
	var lut [256]int
	hist := make([]int, 4096)
	for y := 0; y < 256; y++ {
		if e := check(); e != nil {
			return lut, e
		}
		v := (float64(y)+.5)/4 - fmY
		for x := 0; x < 256; x++ {
			u := (float64(x)+.5)/4 - fmX
			first := 4096
			for j := int(math.Ceil(v - f.ry)); float64(j) <= v+f.ry; j++ {
				for i := int(math.Ceil(u - f.rx)); float64(i) <= u+f.rx; i++ {
					if f.contains(u-float64(i), v-float64(j)) {
						first = min(first, f.sites.at(i, j))
					}
				}
			}
			if first == 4096 {
				return lut, fx.ErrInvalid
			}
			hist[first]++
		}
	}
	rank, area := 0, 0
	for tone := 1; tone < 255; tone++ {
		q := f.dose(float64(tone))
		if q == 1 || q > (1+g.LastTone)/2 {
			lut[tone] = 4096
			continue
		}
		target := min(q, g.LastTone) * 65536
		for rank < 4096 && float64(2*area+hist[rank]) < 2*target {
			area += hist[rank]
			rank++
		}
		lut[tone] = rank
	}
	lut[255] = 4096
	return lut, nil
}
func (s *screenSpace) fm(frame fx.Frame, g fx.ScreenGeometry, check func() error) error {
	f := s.stamps()
	lut, e := f.calibrate(g, check)
	if e != nil {
		return e
	}
	for y := 0; y < s.h; y++ {
		if err := check(); err != nil {
			return err
		}
		for x := 0; x < s.w; x++ {
			dst := y*int(frame.Stride) + x
			frame.Pixels[dst] = 0
			if len(frame.Support) > 0 && frame.Support[y*int(frame.SupportStride)+x] == 0 {
				continue
			}
			px, py := float64(x)+.5, float64(y)+.5
			u, v := (px*s.co+py*s.si)/f.step-fmX, (py*s.co-px*s.si)/f.step-fmY
			// A union of independently activated fixed footprints preserves
			// inclusion for every later demand with the same seed and geometry.
		stamps:
			for j := int(math.Ceil(v - f.ry)); float64(j) <= v+f.ry; j++ {
				for i := int(math.Ceil(u - f.rx)); float64(i) <= u+f.rx; i++ {
					if !f.contains(u-float64(i), v-float64(j)) {
						continue
					}
					tone := s.sample((float64(i)+fmX)*f.step, (float64(j)+fmY)*f.step)
					if s.sites.at(i, j) < lut[half(tone)] {
						frame.Pixels[dst] = 255
						break stamps
					}
				}
			}
		}
	}
	return nil
}
