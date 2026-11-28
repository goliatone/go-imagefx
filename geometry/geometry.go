// Package geometry implements deterministic, CGO-free Gray8/RGBA8 resampling
// and inverse affine placement. It contains no Studio or transport policy.
package geometry

import (
	"context"
	"math"

	imagefx "github.com/goliatone/go-imagefx"
)

type Filter uint8

const (
	Nearest Filter = iota
	Lanczos
	Bilinear
	Bicubic
	Box
	Hamming
)

type Operation uint8

const (
	ResizeOp Operation = iota
	ResizeBoxOp
	AffineOp
	// ResizeReducedOp applies the native integer pre-reduction with gap 2.
	ResizeReducedOp
)

// Request uses inverse destination-to-source coordinates for Matrix and source
// pixel-edge coordinates for Box. RGBA input/output is straight alpha.
type Request struct {
	Operation     Operation
	Width, Height uint32
	Filter        Filter
	Box           [4]float64
	Matrix        [6]float64
}

// MemoryPlan is a conservative sum of input, output and all backing-array storage
// allocated by this invocation, including coefficient scratch. It excludes the
// Go runtime, caller capacity beyond slice lengths and fixed-size stack metadata.
// Callers must also budget concurrent invocations and WASM/runtime overhead.
type MemoryPlan struct{ InputBytes, OutputBytes, WorkingBytes uint64 }

type layout struct {
	MemoryPlan
	box                                                          [4]float64
	horizontal, vertical, horizontalFirst, identity, premultiply bool
	kx, ky                                                       int
	xscale, yscale                                               uint32
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func support(f Filter) float64 {
	switch f {
	case Lanczos:
		return 3
	case Bicubic:
		return 2
	case Box:
		return .5
	default:
		return 1
	}
}
func kernelSize(lo, hi float64, n uint32, f Filter) int {
	scale := float64(float32(hi)-float32(lo)) / float64(n)
	return int(math.Ceil(support(f)*math.Max(1, scale)))*2 + 1
}

// Plan validates the complete contract and rejects an over-budget operation
// before any image/coefficient allocation. Support masks are deliberately not
// resampled implicitly: supply a separate Gray8 frame with an explicit filter.
func Plan(input imagefx.Frame, r Request, limits imagefx.Limits) (MemoryPlan, error) {
	p, e := plan(input, r, limits)
	return p.MemoryPlan, e
}
func plan(b imagefx.Frame, r Request, l imagefx.Limits) (layout, error) {
	p := layout{}
	if b.Format != imagefx.Gray8 && b.Format != imagefx.RGBA8 || len(b.Support) != 0 || b.SupportStride != 0 {
		return p, imagefx.ErrUnsupported
	}
	if e := b.Validate(l); e != nil {
		return p, e
	}
	if b.Width > 32768 || b.Height > 32768 || r.Width == 0 || r.Height == 0 || r.Width > 32768 || r.Height > 32768 || r.Operation > ResizeReducedOp || r.Filter > Hamming {
		return p, imagefx.ErrInvalid
	}
	if uint64(r.Width)*uint64(r.Height) > l.MaxPixels {
		return p, imagefx.ErrBudget
	}
	p.InputBytes = uint64(len(b.Pixels))
	p.OutputBytes = uint64(r.Width) * uint64(r.Height) * uint64(b.Format.Channels())
	if p.OutputBytes > l.MaxBufferBytes {
		return p, imagefx.ErrBudget
	}
	p.WorkingBytes = p.InputBytes + p.OutputBytes
	p.identity = (r.Operation == ResizeOp || r.Operation == ResizeReducedOp) && r.Width == b.Width && r.Height == b.Height
	p.premultiply = b.Format == imagefx.RGBA8 && r.Filter != Nearest && !p.identity
	if p.premultiply {
		p.WorkingBytes += uint64(b.Width) * uint64(b.Height) * 4
	}
	if r.Operation == ResizeReducedOp {
		if r.Filter == Nearest {
			return p, imagefx.ErrUnsupported
		}
		p.xscale = max(1, b.Width/r.Width/2)
		p.yscale = max(1, b.Height/r.Height/2)
		// Keep the native 8-bit reciprocal divisor within signed 32-bit range.
		if uint64(p.xscale)*uint64(p.yscale) >= 1<<23 {
			return p, imagefx.ErrBudget
		}
		r.Box = [4]float64{0, 0, float64(b.Width) / float64(p.xscale), float64(b.Height) / float64(p.yscale)}
		if p.xscale > 1 || p.yscale > 1 {
			b.Width, b.Height = (b.Width-1)/p.xscale+1, (b.Height-1)/p.yscale+1
			p.WorkingBytes += uint64(b.Width) * uint64(b.Height) * uint64(b.Format.Channels())
		}
	}
	if r.Operation == AffineOp {
		if r.Filter != Nearest && r.Filter != Bilinear && r.Filter != Bicubic {
			return p, imagefx.ErrUnsupported
		}
		for _, v := range r.Matrix {
			if !finite(v) {
				return p, imagefx.ErrInvalid
			}
		}
	} else if r.Operation == ResizeBoxOp && r.Filter == Nearest {
		return p, imagefx.ErrUnsupported
	}
	if r.Operation != AffineOp && r.Filter != Nearest && !p.identity {
		box := r.Box
		if r.Operation == ResizeOp {
			box = [4]float64{0, 0, float64(b.Width), float64(b.Height)}
		}
		for _, v := range box {
			if !finite(v) {
				return p, imagefx.ErrInvalid
			}
		}
		if box[0] < 0 || box[1] < 0 || box[2] > float64(b.Width) || box[3] > float64(b.Height) || box[0] >= box[2] || box[1] >= box[3] {
			return p, imagefx.ErrInvalid
		}
		for i, v := range box {
			p.box[i] = float64(float32(v))
		}
		p.horizontal = r.Width != b.Width || p.box[0] != 0 || p.box[2] != float64(r.Width)
		p.vertical = r.Height != b.Height || p.box[1] != 0 || p.box[3] != float64(r.Height)
		p.horizontalFirst = !(int(b.Height)-int(r.Height) > 0 && int(b.Height)-int(r.Height) > 2*(int(b.Width)-int(r.Width)))
		if p.horizontal {
			p.kx = kernelSize(p.box[0], p.box[2], r.Width, r.Filter)
			p.WorkingBytes += uint64(r.Width) * uint64(8+4*p.kx)
		}
		if p.vertical {
			p.ky = kernelSize(p.box[1], p.box[3], r.Height, r.Filter)
			p.WorkingBytes += uint64(r.Height) * uint64(8+4*p.ky)
		}
		p.WorkingBytes += uint64(max(p.kx, p.ky)) * 8
		if p.horizontal && p.vertical {
			intermediate := uint64(b.Width) * uint64(r.Height) * uint64(b.Format.Channels())
			if p.horizontalFirst {
				intermediate = uint64(r.Width) * uint64(b.Height) * uint64(b.Format.Channels())
			}
			if intermediate > l.MaxBufferBytes {
				return p, imagefx.ErrBudget
			}
			p.WorkingBytes += intermediate
		}
	}
	if p.WorkingBytes > l.MaxWorkingBytes || p.WorkingBytes > math.MaxInt32 {
		return p, imagefx.ErrBudget
	}
	return p, nil
}
func Resize(ctx context.Context, b imagefx.Frame, w, h uint32, f Filter, l imagefx.Limits) (imagefx.Frame, error) {
	return Render(ctx, b, Request{Operation: ResizeOp, Width: w, Height: h, Filter: f}, l)
}
func ResizeBox(ctx context.Context, b imagefx.Frame, w, h uint32, box [4]float64, f Filter, l imagefx.Limits) (imagefx.Frame, error) {
	return Render(ctx, b, Request{Operation: ResizeBoxOp, Width: w, Height: h, Filter: f, Box: box}, l)
}
func Affine(ctx context.Context, b imagefx.Frame, w, h uint32, m [6]float64, f Filter, l imagefx.Limits) (imagefx.Frame, error) {
	return Render(ctx, b, Request{Operation: AffineOp, Width: w, Height: h, Filter: f, Matrix: m}, l)
}
func frame(b imagefx.Frame, w, h uint32) imagefx.Frame {
	return imagefx.Frame{Format: b.Format, Width: w, Height: h, Stride: w * b.Format.Channels(), Pixels: make([]byte, int(w)*int(h)*int(b.Format.Channels()))}
}

// Render never mutates or retains input, and never returns a partial frame.
func Render(ctx context.Context, b imagefx.Frame, r Request, l imagefx.Limits) (imagefx.Frame, error) {
	if e := ctx.Err(); e != nil {
		return imagefx.Frame{}, e
	}
	p, e := plan(b, r, l)
	if e != nil {
		return imagefx.Frame{}, e
	}
	if p.identity {
		out := frame(b, r.Width, r.Height)
		for y := uint32(0); y < b.Height; y++ {
			if e = ctx.Err(); e != nil {
				return imagefx.Frame{}, e
			}
			copy(out.Pixels[y*out.Stride:(y+1)*out.Stride], b.Pixels[y*b.Stride:y*b.Stride+out.Stride])
		}
		if e = ctx.Err(); e != nil {
			return imagefx.Frame{}, e
		}
		return out, nil
	}
	if r.Operation == ResizeReducedOp && p.premultiply {
		opaque := true
		for y := uint32(0); y < b.Height; y++ {
			if e = ctx.Err(); e != nil {
				return imagefx.Frame{}, e
			}
			for x := uint32(0); x < b.Width; x++ {
				if b.Pixels[y*b.Stride+x*4+3] != 255 {
					opaque = false
					break
				}
			}
			if !opaque {
				break
			}
		}
		p.premultiply = !opaque
	}
	if p.premultiply {
		out := frame(b, b.Width, b.Height)
		for y := uint32(0); y < b.Height; y++ {
			for x := uint32(0); x < b.Width; x++ {
				if x%256 == 0 {
					if e = ctx.Err(); e != nil {
						return imagefx.Frame{}, e
					}
				}
				src := b.Pixels[y*b.Stride+x*4:]
				dst := out.Pixels[y*out.Stride+x*4:]
				a := uint32(src[3])
				dst[3] = src[3]
				for c := 0; c < 3; c++ {
					v := uint32(src[c])*a + 128
					dst[c] = byte(((v >> 8) + v) >> 8)
				}
			}
		}
		b = out
	}
	var out imagefx.Frame
	if r.Operation == ResizeReducedOp && (p.xscale > 1 || p.yscale > 1) {
		b, e = reduce(ctx, b, p.xscale, p.yscale)
		if e != nil {
			return imagefx.Frame{}, e
		}
	}
	if r.Operation == AffineOp || r.Filter == Nearest {
		out, e = affine(ctx, b, r)
	} else {
		out, e = resample(ctx, b, r, p)
	}
	if e != nil {
		return imagefx.Frame{}, e
	}
	if p.premultiply {
		for i := 0; i < len(out.Pixels); i += 4 {
			if i%1024 == 0 {
				if e = ctx.Err(); e != nil {
					return imagefx.Frame{}, e
				}
			}
			a := int(out.Pixels[i+3])
			if a != 0 && a != 255 {
				for c := 0; c < 3; c++ {
					out.Pixels[i+c] = byte(min(255, 255*int(out.Pixels[i+c])/a))
				}
			}
		}
	}
	if e = ctx.Err(); e != nil {
		return imagefx.Frame{}, e
	}
	return out, nil
}
