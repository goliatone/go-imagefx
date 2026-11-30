package imagefx

import (
	"context"
	"fmt"
	"math"
)

// Striped bounds the wire buffers for the explicitly qualified
// operations below. Grain/distress retain the full frame's quantized cell size
// and source origin; the other selected operations are coordinate-independent. Every stripe still executes through Executor. Other kernels
// retain their full-frame semantics; Locality alone never enables tiling.
// Configure before concurrent use. MaxBytes bounds pixel+support bytes per call;
// a single row larger than MaxBytes is rejected. Inputs remain immutable.
type Striped struct {
	Executor Executor
	MaxBytes uint64
	Limits   Limits
}

func (s Striped) Execute(ctx context.Context, r Request) (Frame, error) {
	if e := ctx.Err(); e != nil {
		return Frame{}, e
	}
	p, e := PlanRequest(r, s.Limits)
	if e != nil {
		return Frame{}, e
	}
	if s.Executor == nil || s.MaxBytes == 0 {
		return Frame{}, ErrInvalid
	}
	qualified := r.Operation.Version == 1 || r.Operation.ID == Posterize && r.Operation.Version == 2 || r.Operation.ID == Stipple && (r.Operation.Version == 2 || r.Operation.Version == 3)
	switch r.Operation.ID {
	case Posterize, Levels, Curves, Solarize, Threshold, Photographic, Palette, Grain, Distress:
	case Stipple:
		qualified = r.Operation.Version == 2 || r.Operation.Version == 3
	default:
		qualified = false
	}
	texture := r.Operation.ID == Grain || r.Operation.ID == Distress
	coordinateAware := texture || r.Operation.ID == Stipple
	if coordinateAware && r.Context.OriginY+int64(r.Frame.Height)-1 > 9007199254740991 {
		qualified = false
	}
	if !qualified || uint64(len(r.Frame.Pixels)+len(r.Frame.Support)) <= s.MaxBytes {
		return s.Executor.Execute(ctx, r)
	}
	row := uint64(r.Frame.Stride) + uint64(r.Frame.SupportStride)
	rows := s.MaxBytes / row
	if rows == 0 {
		return Frame{}, ErrBudget
	}
	var textureSize, textureCell float64
	if texture {
		textureSize = r.Operation.Parameters[1]
		if r.Operation.ID == Distress {
			textureSize = r.Operation.Parameters[2]
		}
		textureCell = math.Max(1, math.Floor(textureSize*float64(r.Frame.Height)/r.Context.HeightMM+.5))
	}
	out := r.Frame.Clone()
	out.Format = p.Descriptor.Output
	for y := uint32(0); y < r.Frame.Height; {
		if e := ctx.Err(); e != nil {
			return Frame{}, e
		}
		n := uint32(min(rows, uint64(r.Frame.Height-y)))
		part := r
		part.Frame.Height = n
		if texture {
			scaledHeight := textureSize * float64(n)
			height := scaledHeight / textureCell
			// Keep the reconstructed scale on or below the admitted cell when
			// division rounds up. This also preserves the cell at the scale ceiling.
			if scaledHeight/height > textureCell {
				height = math.Nextafter(height, math.Inf(1))
			}
			part.Context.HeightMM = height
		}
		if coordinateAware {
			part.Context.OriginY += int64(y)
		}
		lo, hi := uint64(y)*uint64(r.Frame.Stride), uint64(y+n)*uint64(r.Frame.Stride)
		part.Frame.Pixels = r.Frame.Pixels[lo:hi]
		if r.Frame.SupportStride != 0 {
			part.Frame.Support = r.Frame.Support[uint64(y)*uint64(r.Frame.SupportStride) : uint64(y+n)*uint64(r.Frame.SupportStride)]
		}
		got, e := s.Executor.Execute(ctx, part)
		if e != nil {
			return Frame{}, e
		}
		if e = ValidateOutput(part.Frame, got, p.Descriptor.Output, s.Limits); e != nil {
			return Frame{}, fmt.Errorf("stripe: %w", e)
		}
		copy(out.Pixels[lo:hi], got.Pixels)
		y += n
	}
	return out, ctx.Err()
}
