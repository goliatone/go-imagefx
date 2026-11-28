// Package composition provides portable, bounded page-raster composition.
// It accepts normalized pixels and pixel-space geometry, never Studio documents,
// source files, effect recipes, treatment schedules or transport policy.
package composition

import (
	"context"
	"errors"
	fx "github.com/goliatone/go-imagefx"
	g "github.com/goliatone/go-imagefx/geometry"
	"math"
)

type Placement struct {
	X, Y          float64
	Width, Height uint32
	Rotation      float64
}
type Tone struct{ Contrast, Gamma float64 }

// Border distances and fade are in pixels. Fractional distances round outward.
type Border struct{ Left, Top, Right, Bottom, Fade float64 }
type Stroke struct {
	Points   [][2]float64
	Diameter int
	Softness float64
	Keep     bool
}

// Mask accepts decoded Gray8 imports and page-space strokes. Expand is a signed
// radius; MorphWidth/Height optionally select the established reduced mask grid.
// Feather is a Gaussian radius in page pixels, independent of image-edge fading.
type Mask struct {
	Shape                   string
	Placement               Placement
	Image                   fx.Frame
	Strokes                 []Stroke
	Expand                  int
	MorphWidth, MorphHeight uint32
	Feather                 float64
}

// Input is a normalized source layer. Clip applies only to the page operation,
// after coverage weighting and before compositing; it does not alter Original.
type Input struct {
	Image         fx.Frame
	Placement     Placement
	Fit           string
	Tones         []Tone
	Channel       string
	Invert        bool
	NegativeLUT   []byte `json:",omitempty"`
	Mask          Mask
	EdgeFade      float64
	Clip          fx.Frame
	Effects       []fx.Operation
	EffectContext fx.Context
}

// ValidNegativeLUT reports whether the optional table can be used for inversion.
func (i Input) ValidNegativeLUT() bool {
	return len(i.NegativeLUT) == 0 || i.Invert && len(i.NegativeLUT) == 256
}

// Layer.Values is unweighted; Page.Values includes coverage. Original retains
// source alpha independently of selection masks, matching inspection semantics.
type Layer struct{ Values, Coverage, Original fx.Frame }
type Page struct{ Values, Coverage, Support, Original fx.Frame }

// Part accepts page-sized layer planes. Weighted distinguishes page dose from
// unweighted layer exposure; Clip is applied separately to dose and coverage.
type Part struct {
	Layer    Layer
	Clip     fx.Frame
	Weighted bool
}

// Request operations: rotate, place, tone, gray, protection, mask, multiply,
// support, alpha, blur, morphology, layer, page, assemble, paint, quarter, ink.
// Unused fields are ignored.
type Request struct {
	Operation                      string
	Image, Other                   fx.Frame
	Width, Height                  uint32
	Rotation                       float64
	Expand                         bool
	Filter                         g.Filter
	Placement                      Placement
	Tone                           Tone
	Channel                        string
	Border                         Border
	Mask                           Mask
	Radius                         float64
	Dilate                         bool
	Layer                          Input
	Layers                         []Input
	RetainOriginal                 bool
	RejectOverlap                  bool
	Base                           Page
	Parts                          []Part
	Labels, PageClip, CoverageClip fx.Frame
	Ink                            *InkSettings
	Marks                          []Mark
	Background                     byte
}
type Result struct {
	Detail       fx.Frame
	Counts       []uint64 `json:",omitempty"`
	Image        fx.Frame
	Layer        Layer
	Page         Page
	WorkingBytes uint64
}

var ErrOverlap = errors.New("composition: overlapping coverage")

type work struct {
	ctx      context.Context
	l        fx.Limits
	used     uint64
	err      error
	painting bool
	ink      byte
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func (w *work) check(n int) bool {
	if w.err != nil {
		return false
	}
	if n%256 == 0 {
		w.err = w.ctx.Err()
	}
	return w.err == nil
}
func (w *work) reserve(n uint64) bool {
	if w.err != nil {
		return false
	}
	if n > w.l.MaxWorkingBytes || w.used > w.l.MaxWorkingBytes-n || w.used+n > math.MaxInt32 {
		w.err = fx.ErrBudget
		return false
	}
	w.used += n
	return true
}
func (w *work) shape(x, y uint32, c uint32) bool {
	if x == 0 || y == 0 || x > 32768 || y > 32768 {
		w.err = fx.ErrInvalid
		return false
	}
	if uint64(x)*uint64(y) > w.l.MaxPixels || uint64(x)*uint64(y)*uint64(c) > w.l.MaxBufferBytes {
		w.err = fx.ErrBudget
		return false
	}
	return true
}
func (w *work) newFrame(x, y uint32, f fx.Format) fx.Frame {
	if !w.check(0) || !w.shape(x, y, f.Channels()) || !w.reserve(uint64(x)*uint64(y)*uint64(f.Channels())) {
		return fx.Frame{}
	}
	return fx.Frame{Format: f, Width: x, Height: y, Stride: x * f.Channels(), Pixels: make([]byte, int(x)*int(y)*int(f.Channels()))}
}
func (w *work) input(b fx.Frame, format fx.Format) bool {
	if w.err != nil {
		return false
	}
	if b.Format != format || len(b.Support) != 0 || b.SupportStride != 0 {
		w.err = fx.ErrInvalid
		return false
	}
	if e := b.Validate(w.l); e != nil {
		w.err = e
		return false
	}
	if !w.shape(b.Width, b.Height, b.Format.Channels()) {
		return false
	}
	return w.reserve(uint64(len(b.Pixels)))
}
func (w *work) copy(b fx.Frame) fx.Frame {
	out := w.newFrame(b.Width, b.Height, b.Format)
	if w.err != nil {
		return fx.Frame{}
	}
	for y := uint32(0); y < b.Height; y++ {
		if !w.check(0) {
			return fx.Frame{}
		}
		copy(out.Pixels[y*out.Stride:(y+1)*out.Stride], b.Pixels[y*b.Stride:y*b.Stride+out.Stride])
	}
	return out
}
func (w *work) geometry(b fx.Frame, r g.Request) fx.Frame {
	if !w.check(0) {
		return fx.Frame{}
	}
	p, e := g.Plan(b, r, w.l)
	if e != nil {
		w.err = e
		return fx.Frame{}
	}
	if !w.reserve(p.WorkingBytes - p.InputBytes) {
		return fx.Frame{}
	}
	out, e := g.Render(w.ctx, b, r, w.l)
	w.err = e
	return out
}
func (w *work) resize(b fx.Frame, x, y uint32, f g.Filter) fx.Frame {
	return w.geometry(b, g.Request{Width: x, Height: y, Filter: f})
}
func validPlacement(p Placement) bool {
	return finite(p.X) && finite(p.Y) && math.Abs(p.X) <= 1e6 && math.Abs(p.Y) <= 1e6 && finite(p.Rotation) && p.Width > 0 && p.Height > 0 && p.Width <= 32768 && p.Height <= 32768
}
func validTone(t Tone) bool {
	return finite(t.Contrast) && finite(t.Gamma) && t.Contrast >= 0 && t.Contrast <= 100 && t.Gamma > 0 && t.Gamma <= 100
}
func validBorder(b Border) bool {
	for _, v := range []float64{b.Left, b.Top, b.Right, b.Bottom, b.Fade} {
		if !finite(v) || v < 0 || v > 1e6 {
			return false
		}
	}
	return true
}
func (w *work) validateMask(m Mask) bool {
	if m.Shape != "all" && m.Shape != "rectangle" && m.Shape != "ellipse" && m.Shape != "image" {
		w.err = fx.ErrInvalid
		return false
	}
	if m.Shape != "all" && !validPlacement(m.Placement) || !finite(m.Feather) || m.Feather < 0 || m.Feather > 32768 || m.Expand < -32768 || m.Expand > 32768 || len(m.Strokes) > 1000 {
		w.err = fx.ErrInvalid
		return false
	}
	if (m.MorphWidth == 0) != (m.MorphHeight == 0) {
		w.err = fx.ErrInvalid
		return false
	}
	if m.MorphWidth != 0 && !w.shape(m.MorphWidth, m.MorphHeight, 1) {
		return false
	}
	if m.Shape == "image" && !w.input(m.Image, fx.Gray8) {
		return false
	}
	points := 0
	for _, s := range m.Strokes {
		points += len(s.Points)
		if s.Diameter < 1 || s.Diameter > 32768 || !finite(s.Softness) || s.Softness < 0 || s.Softness > 1 || points > 100000 {
			w.err = fx.ErrInvalid
			return false
		}
		for j, p := range s.Points {
			if !w.check(j) {
				return false
			}
			if !finite(p[0]) || !finite(p[1]) || math.Abs(p[0]) > 32768 || math.Abs(p[1]) > 32768 {
				w.err = fx.ErrInvalid
				return false
			}
		}
	}
	return w.reserve(uint64(points)*16 + uint64(len(m.Strokes))*64)
}
func (w *work) validateLayer(i Input, x, y uint32) bool {
	if !i.ValidNegativeLUT() {
		w.err = fx.ErrInvalid
		return false
	}
	if !w.reserve(uint64(len(i.NegativeLUT))) {
		return false
	}
	if !validPlacement(i.Placement) || (i.Fit != "crop" && i.Fit != "contain" && i.Fit != "stretch") || !finite(i.EdgeFade) || i.EdgeFade < 0 || i.EdgeFade > 32768 || len(i.Tones) > 32 || (i.Channel != "" && i.Channel != "R" && i.Channel != "G" && i.Channel != "B" && i.Channel != "A") {
		w.err = fx.ErrInvalid
		return false
	}
	for _, t := range i.Tones {
		if !validTone(t) {
			w.err = fx.ErrInvalid
			return false
		}
	}
	if len(i.Effects) > int(w.l.MaxSteps) {
		w.err = fx.ErrInvalid
		return false
	}
	_, sw, sh, e := Dimensions(i)
	if e != nil {
		w.err = e
		return false
	}
	for _, op := range i.Effects {
		plan, e := fx.PlanGeometry(op, fx.Gray8, sw, sh, false, i.EffectContext, w.l)
		if e != nil {
			w.err = e
			return false
		}
		if plan.Descriptor.Output != fx.Gray8 {
			w.err = fx.ErrInvalid
			return false
		}
		if !w.reserve(uint64(len(op.Parameters))*8 + 64) {
			return false
		}
	}
	if !w.input(i.Image, fx.RGBA8) || !w.validateMask(i.Mask) {
		return false
	}
	if len(i.Clip.Pixels) > 0 {
		if !w.input(i.Clip, fx.Gray8) {
			return false
		}
		if i.Clip.Width != x || i.Clip.Height != y {
			w.err = fx.ErrInvalid
			return false
		}
	}
	return w.reserve(uint64(len(i.Tones)) * 16)
}

// PlanImage validates the inputs and returns the packed output shape for a
// single-image composition operation without rendering it.
func PlanImage(r Request, l fx.Limits) (fx.Frame, error) {
	if err := l.Validate(); err != nil {
		return fx.Frame{}, err
	}
	w := work{ctx: context.Background(), l: l}
	return w.planImage(r)
}

func (w *work) planImage(r Request) (fx.Frame, error) {
	width, height, format := r.Width, r.Height, fx.Gray8
	switch r.Operation {
	case "paint":
		if !w.validatePaint(r) {
			return fx.Frame{}, w.err
		}
	case "protection":
		if !validBorder(r.Border) {
			return fx.Frame{}, fx.ErrInvalid
		}
	case "mask":
		if !w.shape(width, height, 1) || !w.validateMask(r.Mask) {
			return fx.Frame{}, w.err
		}
	default:
		input := fx.Gray8
		switch r.Operation {
		case "place", "rotate":
			input, format = r.Image.Format, r.Image.Format
			if input != fx.Gray8 && input != fx.RGBA8 {
				return fx.Frame{}, fx.ErrInvalid
			}
		case "alpha":
			input, format = fx.RGBA8, fx.RGBA8
		case "gray":
			input = fx.RGBA8
		case "quarter", "tone", "support", "multiply", "blur", "morphology":
		default:
			return fx.Frame{}, fx.ErrUnsupported
		}
		if !w.input(r.Image, input) {
			return fx.Frame{}, w.err
		}
		width, height = r.Image.Width, r.Image.Height
		switch r.Operation {
		case "quarter":
			width, height = height, width
		case "place":
			if !validPlacement(r.Placement) {
				return fx.Frame{}, fx.ErrInvalid
			}
			width, height = r.Width, r.Height
		case "rotate":
			if r.Filter != g.Nearest && r.Filter != g.Bilinear && r.Filter != g.Bicubic {
				return fx.Frame{}, fx.ErrInvalid
			}
			width, height = RotationSize(width, height, r.Rotation, r.Expand)
		case "tone":
			if !validTone(r.Tone) {
				return fx.Frame{}, fx.ErrInvalid
			}
		case "gray":
			if r.Channel != "" && r.Channel != "R" && r.Channel != "G" && r.Channel != "B" && r.Channel != "A" {
				return fx.Frame{}, fx.ErrInvalid
			}
		case "multiply", "alpha":
			if !w.input(r.Other, input) {
				return fx.Frame{}, w.err
			}
			if r.Other.Width != width || r.Other.Height != height {
				return fx.Frame{}, fx.ErrInvalid
			}
		case "blur", "morphology":
			if !finite(r.Radius) || r.Radius < 0 || r.Radius > 32768 || r.Operation == "morphology" && r.Radius != math.Trunc(r.Radius) {
				return fx.Frame{}, fx.ErrInvalid
			}
		}
	}
	channels := format.Channels()
	if !w.shape(width, height, channels) {
		return fx.Frame{}, w.err
	}
	return fx.Frame{Width: width, Height: height, Format: format, Stride: width * channels}, nil
}

func (w *work) renderImage(r Request) fx.Frame {
	shape, err := w.planImage(r)
	if err != nil {
		w.err = err
		return fx.Frame{}
	}
	switch r.Operation {
	case "quarter":
		return w.rotate(r.Image, 90, true, g.Nearest)
	case "paint":
		return w.paint(r)
	case "protection":
		return w.protection(shape.Width, shape.Height, r.Border)
	case "mask":
		return w.mask(r.Mask, shape.Width, shape.Height)
	case "rotate":
		return w.rotate(r.Image, r.Rotation, r.Expand, r.Filter)
	case "place":
		return w.place(r.Image, r.Placement, shape.Width, shape.Height)
	case "tone":
		return w.tone(r.Image, r.Tone)
	case "gray":
		return w.gray(r.Image, r.Channel)
	case "support":
		return w.support(r.Image)
	case "multiply":
		return w.multiply(r.Image, r.Other)
	case "alpha":
		return w.alpha(r.Image, r.Other)
	case "blur":
		return w.blur(r.Image, r.Radius)
	case "morphology":
		return w.morph(r.Image, int(r.Radius), r.Dilate)
	default:
		w.err = fx.ErrUnsupported
		return fx.Frame{}
	}
}

// Render charges input and every intermediate allocation to one invocation
// budget. It validates all layer inputs before work; each allocation is admitted
// before it occurs. Failure/cancellation discards the entire result.
func Render(ctx context.Context, r Request, l fx.Limits) (Result, error) {
	w := work{ctx: ctx, l: l}
	if !w.check(0) {
		return Result{}, w.err
	}
	if e := l.Validate(); e != nil {
		return Result{}, e
	}
	out := Result{}
	switch r.Operation {
	case "ink":
		out.Image, out.Detail, out.Counts = w.inkGuide(r)
	case "assemble":
		if w.validateAssembly(r) {
			out.Page = w.assemble(r)
		}
	case "page", "layer":
		if !w.shape(r.Width, r.Height, 4) || !validBorder(r.Border) {
			if w.err == nil {
				w.err = fx.ErrInvalid
			}
			break
		}
		if r.Operation == "layer" {
			if w.validateLayer(r.Layer, r.Width, r.Height) {
				out.Layer = w.layer(r.Layer, r.Width, r.Height, r.RetainOriginal)
				if w.err == nil {
					out.Layer.Coverage = w.multiply(out.Layer.Coverage, w.protection(r.Width, r.Height, r.Border))
				}
			}
		} else {
			if len(r.Layers) > 32 {
				w.err = fx.ErrInvalid
				break
			}
			for _, i := range r.Layers {
				if !w.validateLayer(i, r.Width, r.Height) {
					break
				}
			}
			if w.err == nil {
				out.Page = w.page(r)
			}
		}
	default:
		out.Image = w.renderImage(r)
	}
	if w.err != nil {
		return Result{}, w.err
	}
	if e := ctx.Err(); e != nil {
		return Result{}, e
	}
	out.WorkingBytes = w.used
	return out, nil
}
