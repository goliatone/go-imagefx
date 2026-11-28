package composition

import (
	fx "github.com/goliatone/go-imagefx"
	g "github.com/goliatone/go-imagefx/geometry"
	"github.com/goliatone/go-imagefx/kernels"
	"math"
)

func workingSize(x, y uint32) (uint32, uint32) {
	if uint64(x)*uint64(y) <= 36000000 {
		return x, y
	}
	s := math.Sqrt(36000000 / (float64(x) * float64(y)))
	return max(1, uint32(float64(x)*s)), max(1, uint32(float64(y)*s))
}

// Dimensions resolves fit and the bounded working grid without allocating pixels.
func Dimensions(i Input) (Placement, uint32, uint32, error) {
	if !validPlacement(i.Placement) || i.Image.Width == 0 || i.Image.Height == 0 || i.Image.Width > 32768 || i.Image.Height > 32768 || (i.Fit != "crop" && i.Fit != "contain" && i.Fit != "stretch") {
		return Placement{}, 0, 0, fx.ErrInvalid
	}
	p := i.Placement
	if i.Fit == "contain" {
		if float64(i.Image.Width)/float64(i.Image.Height) > float64(p.Width)/float64(p.Height) {
			p.Height = max(1, uint32(math.RoundToEven(float64(i.Image.Height)/float64(i.Image.Width)*float64(p.Width))))
		} else {
			p.Width = max(1, uint32(math.RoundToEven(float64(i.Image.Width)/float64(i.Image.Height)*float64(p.Height))))
		}
	}
	sw, sh := workingSize(p.Width, p.Height)
	return p, sw, sh, nil
}
func (w *work) layer(i Input, x, y uint32, original bool) Layer {
	if !w.check(0) {
		return Layer{}
	}
	p, sw, sh, e := Dimensions(i)
	if e != nil {
		w.err = e
		return Layer{}
	}
	image := fx.Frame{}
	if i.Fit == "crop" {
		cw, ch := float64(i.Image.Width), float64(i.Image.Height)
		if cw/ch >= float64(sw)/float64(sh) {
			cw = ch * (float64(sw) / float64(sh))
		} else {
			ch = cw / (float64(sw) / float64(sh))
		}
		left, top := (float64(i.Image.Width)-cw)/2, (float64(i.Image.Height)-ch)/2
		image = w.geometry(i.Image, g.Request{Operation: g.ResizeBoxOp, Width: sw, Height: sh, Filter: g.Lanczos, Box: [4]float64{left, top, left + cw, top + ch}})
	} else {
		image = w.resize(i.Image, sw, sh, g.Lanczos)
	}
	if w.err != nil {
		return Layer{}
	}
	out := Layer{}
	if original {
		out.Original = w.place(image, p, x, y)
	}
	positive := w.gray(image, i.Channel)
	for _, t := range i.Tones {
		positive = w.tone(positive, t)
	}
	if w.err != nil {
		return Layer{}
	}
	for _, op := range i.Effects {
		if !w.check(0) {
			return Layer{}
		}
		request := fx.Request{Operation: op, Frame: positive, Context: i.EffectContext}
		plan, e := fx.PlanRequest(request, w.l)
		if e != nil {
			w.err = e
			return Layer{}
		}
		// The owned gray plane is mutated in place. Charge the complete kernel
		// plan conservatively, including its transport/runtime allowance.
		if !w.reserve(plan.WorkingBytes) {
			return Layer{}
		}
		if e = kernels.Apply(request, plan, func() error { return w.ctx.Err() }); e != nil {
			w.err = e
			return Layer{}
		}
	}
	if i.Invert {
		for n := range positive.Pixels {
			if !w.check(n) {
				return Layer{}
			}
			negative := 255 - positive.Pixels[n]
			if len(i.NegativeLUT) > 0 {
				negative = i.NegativeLUT[negative]
			}
			positive.Pixels[n] = negative
		}
	}
	out.Values = w.place(positive, p, x, y)
	alpha := w.gray(image, "A")
	if i.EdgeFade > 0 {
		edge := w.protection(image.Width, image.Height, Border{Fade: i.EdgeFade * float64(image.Width) / float64(p.Width)})
		alpha = w.multiply(alpha, edge)
	}
	placed := w.place(alpha, p, x, y)
	if i.Mask.Shape == "all" && len(i.Mask.Strokes) == 0 && i.Mask.Expand == 0 && i.Mask.Feather == 0 {
		out.Coverage = placed
	} else {
		out.Coverage = w.multiply(w.mask(i.Mask, x, y), placed)
	}
	return out
}
func (w *work) page(r Request) Page {
	out := Page{Values: w.newFrame(r.Width, r.Height, fx.Gray8), Coverage: w.newFrame(r.Width, r.Height, fx.Gray8)}
	if r.RetainOriginal {
		out.Original = w.newFrame(r.Width, r.Height, fx.RGBA8)
	}
	for _, i := range r.Layers {
		layer := w.layer(i, r.Width, r.Height, r.RetainOriginal)
		dose := w.multiply(layer.Values, layer.Coverage)
		alpha := layer.Coverage
		if len(i.Clip.Pixels) > 0 {
			dose = w.multiply(dose, i.Clip)
			alpha = w.multiply(alpha, i.Clip)
		}
		if w.err != nil {
			return Page{}
		}
		for n, a := range alpha.Pixels {
			if !w.check(n) {
				return Page{}
			}
			if r.RejectOverlap && min(out.Coverage.Pixels[n], a) > 0 {
				w.err = ErrOverlap
				return Page{}
			}
			inverse := int(255 - a)
			out.Values.Pixels[n] = byte(min(255, int(dose.Pixels[n])+int(out.Values.Pixels[n])*inverse/255))
			out.Coverage.Pixels[n] = byte(min(255, int(a)+int(out.Coverage.Pixels[n])*inverse/255))
		}
		if r.RetainOriginal {
			out.Original = w.alpha(out.Original, layer.Original)
		}
	}
	edge := w.protection(r.Width, r.Height, r.Border)
	out.Values = w.multiply(out.Values, edge)
	out.Coverage = w.multiply(out.Coverage, edge)
	out.Support = w.support(out.Coverage)
	return out
}
