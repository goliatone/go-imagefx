package imagefx

import "math"

func planCatalog(r Request, p *Plan) error {
	v := r.Operation.Parameters
	f, c := r.Frame, r.Context
	full := func() error {
		if c.OriginX != 0 || c.OriginY != 0 {
			return ErrInvalid
		}
		return nil
	}
	switch r.Operation.ID {
	case Posterize:
		if r.Operation.Version >= 3 {
			if e := full(); e != nil {
				return e
			}
		}
	case Levels:
		if v[0] >= v[2] {
			return ErrInvalid
		}
	case Curves:
		if v[2] > v[1] || v[1] > v[0] {
			return ErrInvalid
		}
	case ChannelMixer:
		if v[0]+v[1]+v[2] == 0 {
			return &ParameterError{"red", "Set at least one positive mixer weight."}
		}
	case Halftone, ColorScreen:
		if r.Operation.ID == Halftone && r.Operation.Version >= 2 && r.Operation.Version <= 6 {
			if e := full(); e != nil {
				return e
			}
			return planScreen(r, p)
		}
		continuous := r.Operation.ID == ColorScreen && v[2] == 0
		lpi := v[0]
		if r.Operation.ID == ColorScreen {
			lpi = v[1]
		}
		if !continuous {
			if c.DPI/lpi < 4 || c.DPI/lpi > 256 {
				return ErrInvalid
			}
			p.CellPx = uint32(math.RoundToEven(c.DPI / lpi))
		}
		if r.Operation.ID == Halftone && v[2] <= 0 {
			return ErrInvalid
		}
		p.ScratchBytes = (uint64(f.Stride)*uint64(f.Height))*3 + uint64(p.CellPx)*uint64(p.CellPx)*24
		if r.Operation.ID == ColorScreen && !continuous && v[0] != 0 {
			// Both expanded rotations can retain the first raster, screened raster and output.
			a := v[0] * math.Pi / 180
			w, h := float64(f.Width), float64(f.Height)
			sin, cos := math.Sincos(a)
			rw, rh := math.Ceil(math.Abs(w*cos)+math.Abs(h*sin))+2, math.Ceil(math.Abs(h*cos)+math.Abs(w*sin))+2
			ww, hh := math.Ceil(math.Abs(rw*cos)+math.Abs(rh*sin))+2, math.Ceil(math.Abs(rh*cos)+math.Abs(rw*sin))+2
			if rw*rh+ww*hh > 200_000_000 {
				return ErrBudget
			}
			p.ScratchBytes += uint64(2*rw*rh + ww*hh)
		}
	case AdaptiveThreshold, Photocopy:
		if e := full(); e != nil {
			return e
		}
		p.ScratchBytes = (uint64(f.Stride) * uint64(f.Height)) + uint64(f.Width)*32
	case Smoothing:
		p.ScratchBytes = (uint64(f.Stride) * uint64(f.Height))
	case SpeckleCleanup:
		if e := full(); e != nil {
			return e
		}
		p.ScratchBytes = (uint64(f.Stride) * uint64(f.Height)) + uint64(f.Width)*64
	case Contour, Woodcut:
		if e := full(); e != nil {
			return e
		}
		p.ScratchBytes = (uint64(f.Stride) * uint64(f.Height)) + uint64(f.Width)*uint64(f.Height) + uint64(f.Width)*96
	case Hatch:
		if v[4] > v[3]/2 {
			return ErrInvalid
		}
	case Stipple:
		if v[1] > v[4]/2 {
			return ErrInvalid
		}
	case Grain, Distress:
		size := v[1]
		if r.Operation.ID == Distress {
			size = v[2]
		}
		for _, scale := range []float64{size * float64(f.Width) / c.WidthMM, size * float64(f.Height) / c.HeightMM} {
			if !finite(scale) || scale > 36_000_000 {
				return ErrBudget
			}
		}
	}
	return nil
}
