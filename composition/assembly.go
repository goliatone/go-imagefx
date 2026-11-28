package composition

import fx "github.com/goliatone/go-imagefx"

func (w *work) plane(b fx.Frame, x, y uint32, format fx.Format, optional bool) bool {
	if optional && len(b.Pixels) == 0 {
		if b.Width != 0 || b.Height != 0 || b.Stride != 0 || b.Format != 0 || len(b.Support) != 0 || b.SupportStride != 0 {
			w.err = fx.ErrInvalid
			return false
		}
		return true
	}
	if b.Width != x || b.Height != y {
		w.err = fx.ErrInvalid
		return false
	}
	return w.input(b, format)
}
func (w *work) validateAssembly(r Request) bool {
	if !w.shape(r.Width, r.Height, 4) {
		return false
	}
	if !validBorder(r.Border) || len(r.Parts) > 32 {
		w.err = fx.ErrInvalid
		return false
	}
	base := len(r.Base.Values.Pixels) > 0
	if !base && (len(r.Base.Coverage.Pixels) > 0 || len(r.Base.Support.Pixels) > 0 || len(r.Base.Original.Pixels) > 0) {
		w.err = fx.ErrInvalid
		return false
	}
	if !w.plane(r.Base.Values, r.Width, r.Height, fx.Gray8, !base) || !w.plane(r.Base.Coverage, r.Width, r.Height, fx.Gray8, !base) || !w.plane(r.Base.Support, r.Width, r.Height, fx.Gray8, true) || !w.plane(r.Base.Original, r.Width, r.Height, fx.RGBA8, !base || !r.RetainOriginal) {
		return false
	}
	for _, p := range r.Parts {
		if !w.plane(p.Layer.Values, r.Width, r.Height, fx.Gray8, false) || !w.plane(p.Layer.Coverage, r.Width, r.Height, fx.Gray8, false) || !w.plane(p.Layer.Original, r.Width, r.Height, fx.RGBA8, !r.RetainOriginal) || !w.plane(p.Clip, r.Width, r.Height, fx.Gray8, true) {
			return false
		}
	}
	for _, b := range []fx.Frame{r.Labels, r.PageClip, r.CoverageClip} {
		if !w.plane(b, r.Width, r.Height, fx.Gray8, true) {
			return false
		}
	}
	return w.reserve(uint64(len(r.Parts)) * 64)
}
func (w *work) assemble(r Request) Page {
	out := Page{}
	if len(r.Base.Values.Pixels) > 0 {
		out.Values = w.copy(r.Base.Values)
		out.Coverage = w.copy(r.Base.Coverage)
		if r.RetainOriginal {
			out.Original = w.copy(r.Base.Original)
		}
	} else {
		out.Values = w.newFrame(r.Width, r.Height, fx.Gray8)
		out.Coverage = w.newFrame(r.Width, r.Height, fx.Gray8)
		if r.RetainOriginal {
			out.Original = w.newFrame(r.Width, r.Height, fx.RGBA8)
		}
	}
	for _, p := range r.Parts {
		dose := p.Layer.Values
		if !p.Weighted {
			dose = w.multiply(dose, p.Layer.Coverage)
		}
		alpha := p.Layer.Coverage
		if len(p.Clip.Pixels) > 0 {
			dose = w.multiply(dose, p.Clip)
			alpha = w.multiply(alpha, p.Clip)
		}
		if w.err != nil {
			return Page{}
		}
		for y := uint32(0); y < r.Height; y++ {
			for x := uint32(0); x < r.Width; x++ {
				if !w.check(int(x)) {
					return Page{}
				}
				n := y*out.Values.Stride + x
				a := alpha.Pixels[y*alpha.Stride+x]
				if r.RejectOverlap && min(out.Coverage.Pixels[n], a) > 0 {
					w.err = ErrOverlap
					return Page{}
				}
				inverse := int(255 - a)
				out.Values.Pixels[n] = byte(min(255, int(dose.Pixels[y*dose.Stride+x])+int(out.Values.Pixels[n])*inverse/255))
				out.Coverage.Pixels[n] = byte(min(255, int(a)+int(out.Coverage.Pixels[n])*inverse/255))
			}
		}
		if r.RetainOriginal {
			out.Original = w.alpha(out.Original, p.Layer.Original)
		}
	}
	if r.Border != (Border{}) {
		edge := w.protection(r.Width, r.Height, r.Border)
		out.Values = w.multiply(out.Values, edge)
		out.Coverage = w.multiply(out.Coverage, edge)
	}
	if len(r.Labels.Pixels) > 0 {
		var lettering fx.Frame
		if r.RetainOriginal {
			lettering = w.newFrame(r.Width, r.Height, fx.RGBA8)
		}
		if w.err != nil {
			return Page{}
		}
		for y := uint32(0); y < r.Height; y++ {
			for x := uint32(0); x < r.Width; x++ {
				if !w.check(int(x)) {
					return Page{}
				}
				n := y*out.Values.Stride + x
				v := r.Labels.Pixels[y*r.Labels.Stride+x]
				out.Values.Pixels[n] = max(out.Values.Pixels[n], v)
				out.Coverage.Pixels[n] = max(out.Coverage.Pixels[n], v)
				if r.RetainOriginal {
					lettering.Pixels[y*lettering.Stride+x*4+3] = v
				}
			}
		}
		if r.RetainOriginal {
			out.Original = w.alpha(out.Original, lettering)
		}
	}
	out.Support = w.support(out.Coverage)
	if len(r.PageClip.Pixels) > 0 {
		out.Values = w.multiply(out.Values, r.PageClip)
		out.Coverage = w.multiply(out.Coverage, r.PageClip)
		out.Support = w.multiply(out.Support, r.PageClip)
	}
	// Coverage-only clipping deliberately follows support derivation, matching the
	// application's photo opening policy (target/support retain their own aperture).
	if len(r.CoverageClip.Pixels) > 0 {
		out.Coverage = w.multiply(out.Coverage, r.CoverageClip)
	}
	return out
}
