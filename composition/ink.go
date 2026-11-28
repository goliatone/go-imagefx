package composition

import fx "github.com/goliatone/go-imagefx"

// InkSettings is resolved pixel geometry. Counts reports black, fill and saved
// pixels; physical units and presentation rounding belong to the caller.
type InkSettings struct {
	EdgeRadius, FillRadius, Step, LineWidth int
	Crosshatch, Mirror                      bool
}

func (w *work) mirror(b fx.Frame) fx.Frame {
	out := w.newFrame(b.Width, b.Height, fx.Gray8)
	if w.err != nil {
		return fx.Frame{}
	}
	for y := uint32(0); y < b.Height; y++ {
		for x := uint32(0); x < b.Width; x++ {
			if !w.check(int(x)) {
				return fx.Frame{}
			}
			out.Pixels[y*out.Stride+x] = b.Pixels[y*b.Stride+b.Width-1-x]
		}
	}
	return out
}
func (w *work) square(b fx.Frame, r int, expand bool) fx.Frame {
	if r >= max(int(b.Width), int(b.Height)) && !expand {
		return w.newFrame(b.Width, b.Height, fx.Gray8)
	}
	out := w.morph(b, r, expand)
	if w.err != nil {
		return fx.Frame{}
	}
	if !expand {
		for y := 0; y < int(b.Height); y++ {
			for x := 0; x < int(b.Width); x++ {
				if !w.check(x) {
					return fx.Frame{}
				}
				if x < r || x >= int(b.Width)-r || y < r || y >= int(b.Height)-r {
					out.Pixels[y*int(out.Stride)+x] = 0
				}
			}
		}
	}
	return out
}
func (w *work) inkGuide(r Request) (fx.Frame, fx.Frame, []uint64) {
	k := r.Ink
	if k == nil || k.EdgeRadius < 1 || k.EdgeRadius > 32768 || k.FillRadius < 1 || k.FillRadius > 32768 || k.Step < 1 || k.Step > 1000000 || k.LineWidth < 1 || k.LineWidth > 32768 {
		w.err = fx.ErrInvalid
		return fx.Frame{}, fx.Frame{}, nil
	}
	if !w.input(r.Image, fx.Gray8) || !w.plane(r.Other, r.Image.Width, r.Image.Height, fx.Gray8, true) || !w.reserve(24) {
		return fx.Frame{}, fx.Frame{}, nil
	}
	original := r.Image
	if k.Mirror {
		original = w.mirror(original)
	}
	black := w.newFrame(r.Image.Width, r.Image.Height, fx.Gray8)
	if w.err != nil {
		return fx.Frame{}, fx.Frame{}, nil
	}
	counts := make([]uint64, 3)
	for y := uint32(0); y < original.Height; y++ {
		for x := uint32(0); x < original.Width; x++ {
			if !w.check(int(x)) {
				return fx.Frame{}, fx.Frame{}, nil
			}
			if original.Pixels[y*original.Stride+x] == 0 {
				counts[0]++
				v := byte(255)
				if len(r.Other.Pixels) > 0 {
					v = r.Other.Pixels[y*r.Other.Stride+x]
				}
				black.Pixels[y*black.Stride+x] = v
			}
		}
	}
	core := w.square(black, k.EdgeRadius, false)
	mask := w.square(core, k.FillRadius, false)
	mask = w.square(mask, k.FillRadius, true)
	if w.err != nil {
		return fx.Frame{}, fx.Frame{}, nil
	}
	for i, v := range core.Pixels {
		if !w.check(i) {
			return fx.Frame{}, fx.Frame{}, nil
		}
		mask.Pixels[i] = min(v, mask.Pixels[i])
	}
	pattern := w.newFrame(original.Width, original.Height, fx.Gray8)
	if w.err != nil {
		return fx.Frame{}, fx.Frame{}, nil
	}
	for i := range pattern.Pixels {
		if !w.check(i) {
			return fx.Frame{}, fx.Frame{}, nil
		}
		pattern.Pixels[i] = 255
	}
	w.painting, w.ink = true, 0
	defer func() { w.painting = false }()
	width, height := int(original.Width), int(original.Height)
	for offset := 0; offset < width+height+k.Step; offset += k.Step {
		w.line(pattern, offset, 0, offset-height, height, k.LineWidth)
	}
	if k.Crosshatch {
		for offset := -height; offset < width+k.Step; offset += k.Step {
			w.line(pattern, offset, 0, offset+height, height, k.LineWidth)
		}
	}
	out := w.newFrame(original.Width, original.Height, fx.Gray8)
	if w.err != nil {
		return fx.Frame{}, fx.Frame{}, nil
	}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if !w.check(x) {
				return fx.Frame{}, fx.Frame{}, nil
			}
			i := y*width + x
			v := original.Pixels[y*int(original.Stride)+x]
			old := v
			if mask.Pixels[i] == 255 {
				counts[1]++
				v = pattern.Pixels[i]
			}
			out.Pixels[i] = v
			if int(v)-int(old) == 255 {
				counts[2]++
			}
		}
	}
	if k.Mirror {
		out, mask = w.mirror(out), w.mirror(mask)
	}
	return out, mask, counts
}
