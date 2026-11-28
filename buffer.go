// Package imagefx defines portable raster contracts without application workflows.
package imagefx

import (
	"bytes"
	"errors"
	"fmt"
)

var ErrInvalid = errors.New("invalid image contract")
var ErrUnsupported = errors.New("unsupported image operation")
var ErrBudget = errors.New("image budget exceeded")

type Format uint32

const (
	RGBA8         Format = 1
	Gray8         Format = 2
	Transmission8 Format = 3
	Transmission1 Format = 4
)

func (f Format) Channels() uint32 {
	if f == RGBA8 {
		return 4
	}
	if f >= Gray8 && f <= Transmission1 {
		return 1
	}
	return 0
}

// RGBA8 is straight-alpha sRGB, never premultiplied. Transmission1 uses one
// unpacked byte per pixel (0 or 255). Support is separate exclusion data: zero is inactive, any nonzero byte
// is active. Its magnitude is never an exposure weight. Consumers may impose a
// binary-only support contract before this reusable boundary.
type Frame struct {
	Format                Format
	Width, Height, Stride uint32
	Pixels                []byte
	SupportStride         uint32
	Support               []byte
}
type Limits struct {
	MaxPixels, MaxBufferBytes, MaxWorkingBytes uint64
	MaxSteps                                   uint32
}

func DefaultLimits() Limits { return Limits{40_000_000, 256 << 20, 2 << 30, 32} }
func (l Limits) Validate() error {
	if l.MaxPixels == 0 || l.MaxPixels > 40_000_000 || l.MaxBufferBytes == 0 || l.MaxBufferBytes > 256<<20 || l.MaxWorkingBytes == 0 || l.MaxSteps == 0 || l.MaxSteps > 32 {
		return fmt.Errorf("%w: limits", ErrInvalid)
	}
	return nil
}
func (f Frame) Validate(l Limits) error {
	if e := l.Validate(); e != nil {
		return e
	}
	n := uint64(f.Width) * uint64(f.Height)
	row := uint64(f.Width) * uint64(f.Format.Channels())
	if f.Width == 0 || f.Height == 0 || f.Format.Channels() == 0 || row > uint64(f.Stride) {
		return fmt.Errorf("%w: raster shape", ErrInvalid)
	}
	if n > l.MaxPixels {
		return ErrBudget
	}
	size := uint64(f.Stride) * uint64(f.Height)
	if size > l.MaxBufferBytes || size+uint64(len(f.Support)) > l.MaxBufferBytes {
		return ErrBudget
	}
	if uint64(len(f.Pixels)) != size {
		return fmt.Errorf("%w: raster length", ErrInvalid)
	}
	if len(f.Support) == 0 {
		if f.SupportStride != 0 {
			return fmt.Errorf("%w: absent support stride", ErrInvalid)
		}
	} else {
		if f.SupportStride < f.Width || uint64(len(f.Support)) != uint64(f.SupportStride)*uint64(f.Height) {
			return fmt.Errorf("%w: support shape", ErrInvalid)
		}
	}
	if f.Format == Transmission1 {
		for y := uint32(0); y < f.Height; y++ {
			for x := uint32(0); x < f.Width; x++ {
				v := f.Pixels[y*f.Stride+x]
				if v != 0 && v != 255 {
					return fmt.Errorf("%w: binary transmission", ErrInvalid)
				}
			}
		}
	}
	return nil
}
func (f Frame) Clone() Frame {
	f.Pixels = bytes.Clone(f.Pixels)
	f.Support = bytes.Clone(f.Support)
	return f
}

// ValidateOutput enforces format/shape, support, row padding and source-alpha invariants.
func ValidateOutput(input, output Frame, format Format, l Limits) error {
	if e := input.Validate(l); e != nil {
		return e
	}
	if e := output.Validate(l); e != nil {
		return e
	}
	if output.Format != format || input.Width != output.Width || input.Height != output.Height || input.Stride != output.Stride || input.SupportStride != output.SupportStride || !bytes.Equal(input.Support, output.Support) {
		return fmt.Errorf("%w: output shape/support", ErrInvalid)
	}
	rowBytes := input.Width * max(input.Format.Channels(), output.Format.Channels())
	if rowBytes < input.Stride {
		for y := uint32(0); y < input.Height; y++ {
			start, end := y*input.Stride+rowBytes, (y+1)*input.Stride
			if !bytes.Equal(input.Pixels[start:end], output.Pixels[start:end]) {
				return fmt.Errorf("%w: pixel row padding changed", ErrInvalid)
			}
		}
	}
	if input.Format == RGBA8 {
		if output.Format != RGBA8 {
			return ErrInvalid
		}
		for y := uint32(0); y < input.Height; y++ {
			for x := uint32(0); x < input.Width; x++ {
				i := y*input.Stride + 4*x + 3
				if input.Pixels[i] != output.Pixels[i] {
					return fmt.Errorf("%w: source alpha changed", ErrInvalid)
				}
			}
		}
	}
	return nil
}
