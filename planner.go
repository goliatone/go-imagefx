package imagefx

import (
	"fmt"
	"math"
)

// Channel/Pass are opaque consumer tags. Physical dimensions and coordinates are
// explicit; seed is carried even when a deterministic operation does not use it.
type Context struct {
	DPI, WidthMM, HeightMM float64
	OriginX, OriginY       int64
	Seed                   uint64
	Channel, Pass          uint32
}
type Request struct {
	Operation Operation
	Frame     Frame
	Context   Context
}
type Plan struct {
	Screen                              ScreenGeometry
	Descriptor                          Descriptor
	CellPx                              uint32
	EffectiveGrainMM                    float64
	WireBytes, GuestBytes, WorkingBytes uint64
	ScratchBytes                        uint64
}

const HeaderBytes = 112
const MaxParameters = 32

// WireHeader selects the extended header only when signed 32-bit origins are insufficient.
func WireHeader(c Context) uint64 {
	if c.OriginX < -2147483648 || c.OriginX > 2147483647 || c.OriginY < -2147483648 || c.OriginY > 2147483647 {
		return 128
	}
	return HeaderBytes
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func PlanRequest(r Request, l Limits) (Plan, error) {
	if e := r.Frame.Validate(l); e != nil {
		return Plan{}, e
	}
	return planRequest(r, l)
}

// PlanGeometry validates a tightly packed raster before allocation. Support is
// a separate optional byte plane. No pixel values are inspected by this method.
func PlanGeometry(op Operation, format Format, width, height uint32, support bool, c Context, l Limits) (Plan, error) {
	if e := l.Validate(); e != nil {
		return Plan{}, e
	}
	if width == 0 || height == 0 || format.Channels() == 0 || uint64(width)*uint64(format.Channels()) > math.MaxUint32 {
		return Plan{}, ErrInvalid
	}
	pixels := uint64(width) * uint64(height)
	size := pixels * uint64(format.Channels())
	if pixels > l.MaxPixels || size > l.MaxBufferBytes || support && size+pixels > l.MaxBufferBytes {
		return Plan{}, ErrBudget
	}
	f := Frame{Format: format, Width: width, Height: height, Stride: width * format.Channels()}
	if support {
		f.SupportStride = width
	}
	return planRequest(Request{Operation: op, Frame: f, Context: c}, l)
}
func planRequest(r Request, l Limits) (Plan, error) {
	d, e := Describe(r.Operation.ID, r.Operation.Version)
	if e != nil {
		return Plan{}, e
	}
	if r.Frame.Format != d.Input {
		return Plan{}, fmt.Errorf("%w: operation input format", ErrInvalid)
	}
	if len(r.Operation.Parameters) != len(d.Parameters) {
		return Plan{}, fmt.Errorf("%w: explicit parameters required", ErrInvalid)
	}
	for i, p := range d.Parameters {
		v := r.Operation.Parameters[i]
		if !finite(v) || v < p.Min || v > p.Max || (p.Integer && v != math.Trunc(v)) {
			return Plan{}, &ParameterError{p.Name, "value outside descriptor bounds"}
		}
	}
	c := r.Context
	if c.OriginX < -9007199254740991 || c.OriginX > 9007199254740991 || c.OriginY < -9007199254740991 || c.OriginY > 9007199254740991 {
		return Plan{}, ErrBudget
	}
	if !finite(c.DPI) || c.DPI <= 0 || c.DPI > 9600 || !finite(c.WidthMM) || c.WidthMM <= 0 || !finite(c.HeightMM) || c.HeightMM <= 0 {
		return Plan{}, fmt.Errorf("%w: physical context", ErrInvalid)
	}
	plan := Plan{Descriptor: d, CellPx: 1}
	if e := planCatalog(r, &plan); e != nil {
		return Plan{}, e
	}
	if d.Locality == Scanline {
		if c.OriginX != 0 || c.OriginY != 0 {
			return Plan{}, fmt.Errorf("%w: diffusion requires the full frame at origin zero", ErrInvalid)
		}
		cell := math.Max(1, math.Floor(r.Operation.Parameters[0]*c.DPI/25.4+.5))
		plan.CellPx = uint32(cell)
		plan.EffectiveGrainMM = cell * 25.4 / c.DPI
	}
	plan.WireBytes = WireHeader(r.Context) + uint64(len(r.Operation.Parameters))*8 + uint64(r.Frame.Stride)*uint64(r.Frame.Height) + uint64(r.Frame.SupportStride)*uint64(r.Frame.Height)
	scratch := uint64(0)
	if d.Locality == Scanline {
		scratch = uint64((r.Frame.Width+plan.CellPx-1)/plan.CellPx) * 36
	}
	// Conservative live-buffer accounting for the current byte runtime: caller,
	// envelope, admission copy, guest memory, owned result and decoded views.
	// Seven envelopes remain a conservative allowance for engine growth/rounding.
	scratch += plan.ScratchBytes
	plan.GuestBytes = plan.WireBytes + scratch + (1 << 20)
	plan.WorkingBytes = 7*plan.WireBytes + scratch + (1 << 20)
	if plan.WorkingBytes > l.MaxWorkingBytes {
		return Plan{}, ErrBudget
	}
	return plan, nil
}
