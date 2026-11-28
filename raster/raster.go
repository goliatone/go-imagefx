// Package raster supplies bounded, owned-buffer native resampling primitives.
// It deliberately contains no source, recipe, filesystem or transport policy.
package raster

/*
#cgo CFLAGS: -O2
#cgo LDFLAGS: -lm
#include "bridge.h"
*/
import "C"

import (
	"bytes"
	"context"
	"errors"
	"math"
	"unsafe"
)

type Filter int

const (
	Nearest  Filter = 0
	Lanczos  Filter = 1
	Bilinear Filter = 2
	Bicubic  Filter = 3
	Box      Filter = 4
	Hamming  Filter = 5
)

// Buffer is packed Gray8 (Channels=1) or straight-alpha RGBA8 (Channels=4).
// Operations never retain or mutate input and return independently owned pixels.
type Buffer struct {
	Width, Height, Channels int
	Pixels                  []byte
}

var ErrInvalid = errors.New("raster: invalid buffer, dimensions or transform")
var ErrNative = errors.New("raster: native allocation or operation failed")

func validSize(w, h int) bool {
	return w > 0 && h > 0 && w <= 32768 && h <= 32768 && int64(w)*int64(h) <= 40000000
}
func (b Buffer) Validate() error {
	if !validSize(b.Width, b.Height) || b.Channels != 1 && b.Channels != 4 || len(b.Pixels) != b.Width*b.Height*b.Channels {
		return ErrInvalid
	}
	return nil
}
func Resize(ctx context.Context, b Buffer, width, height int, filter Filter) (Buffer, error) {
	return run(ctx, b, width, height, 0, filter, [6]float64{})
}

// Affine maps destination coordinates to source coordinates. Outside pixels are
// transparent/zero. Interpolated RGBA operations use premultiplied alpha.
func Affine(ctx context.Context, b Buffer, width, height int, matrix [6]float64, filter Filter) (Buffer, error) {
	if filter != Nearest && filter != Bilinear && filter != Bicubic {
		return Buffer{}, ErrInvalid
	}
	return run(ctx, b, width, height, 1, filter, matrix)
}
func run(ctx context.Context, b Buffer, w, h, op int, f Filter, m [6]float64) (Buffer, error) {
	if e := ctx.Err(); e != nil {
		return Buffer{}, e
	}
	if b.Validate() != nil || !validSize(w, h) || f < Nearest || f > Hamming {
		return Buffer{}, ErrInvalid
	}
	for _, v := range m {
		if math.IsInf(v, 0) || math.IsNaN(v) {
			return Buffer{}, ErrInvalid
		}
	}
	if (op == 0 || op == 2) && w == b.Width && h == b.Height {
		return Buffer{w, h, b.Channels, bytes.Clone(b.Pixels)}, nil
	}
	out := Buffer{w, h, b.Channels, make([]byte, w*h*b.Channels)}
	ok := C.raster_run((*C.uchar)(unsafe.Pointer(&b.Pixels[0])), C.int(b.Width), C.int(b.Height), C.int(b.Channels), (*C.uchar)(unsafe.Pointer(&out.Pixels[0])), C.int(w), C.int(h), C.int(op), C.int(f), (*C.double)(unsafe.Pointer(&m[0])))
	if e := ctx.Err(); e != nil {
		return Buffer{}, e
	}
	if ok == 0 {
		return Buffer{}, ErrNative
	}
	return out, nil
}

// ResizeReduced performs an integer box reduction before resampling when the
// scale exceeds gap. The alpha conversion spans both operations.
func ResizeReduced(ctx context.Context, b Buffer, w, h int, filter Filter, gap float64) (Buffer, error) {
	if math.IsNaN(gap) || math.IsInf(gap, 0) || gap < 1 {
		return Buffer{}, ErrInvalid
	}
	if filter == Nearest {
		return Resize(ctx, b, w, h, filter)
	}
	return run(ctx, b, w, h, 2, filter, [6]float64{gap})
}

// Point and Stroke describe hard, round-capped mask strokes in pixel coordinates.
// Strokes are applied in order; later values replace earlier values.
type Point struct{ X, Y int }
type Stroke struct {
	Points []Point
	Radius int
	Value  byte
}

func DrawStrokes(ctx context.Context, w, h int, strokes []Stroke) (Buffer, error) {
	if e := ctx.Err(); e != nil {
		return Buffer{}, e
	}
	if !validSize(w, h) || len(strokes) > 128 {
		return Buffer{}, ErrInvalid
	}
	out := Buffer{w, h, 1, make([]byte, w*h)}
	if len(strokes) == 0 {
		return out, nil
	}
	points := []C.int{}
	offsets := []C.int{0}
	radii := []C.int{}
	values := []byte{}
	work := int64(0)
	for _, s := range strokes {
		if s.Radius < 1 || s.Radius > 256 || len(s.Points) < 1 || len(s.Points) > 1024 {
			return Buffer{}, ErrInvalid
		}
		for _, p := range s.Points {
			if p.X < -32768 || p.X > 32768 || p.Y < -32768 || p.Y > 32768 {
				return Buffer{}, ErrInvalid
			}
			points = append(points, C.int(p.X), C.int(p.Y))
		}
		if len(points)/2 > 8192 {
			return Buffer{}, ErrInvalid
		}
		for i := 0; i < max(1, len(s.Points)-1); i++ {
			a, b := s.Points[i], s.Points[min(i+1, len(s.Points)-1)]
			left, right := max(0, min(a.X, b.X)-s.Radius), min(w, max(a.X, b.X)+s.Radius+1)
			top, bottom := max(0, min(a.Y, b.Y)-s.Radius), min(h, max(a.Y, b.Y)+s.Radius+1)
			work += int64(max(0, right-left)) * int64(max(0, bottom-top))
			if work > 80000000 {
				return Buffer{}, ErrInvalid
			}
		}
		offsets = append(offsets, C.int(len(points)/2))
		radii = append(radii, C.int(s.Radius))
		values = append(values, s.Value)
	}
	ok := C.raster_strokes((*C.uchar)(unsafe.Pointer(&out.Pixels[0])), C.int(w), C.int(h), C.int(len(strokes)), &points[0], &offsets[0], &radii[0], (*C.uchar)(unsafe.Pointer(&values[0])))
	if e := ctx.Err(); e != nil {
		return Buffer{}, e
	}
	if ok == 0 {
		return Buffer{}, ErrNative
	}
	return out, nil
}

// ResizeBox resamples a floating-point source rectangle without an intermediate
// crop. This preserves subpixel center-crop geometry for photographic fitting.
func ResizeBox(ctx context.Context, b Buffer, w, h int, box [4]float64, filter Filter) (Buffer, error) {
	if filter == Nearest {
		return Buffer{}, ErrInvalid
	}
	for _, v := range box {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return Buffer{}, ErrInvalid
		}
	}
	if box[0] < 0 || box[1] < 0 || box[2] > float64(b.Width) || box[3] > float64(b.Height) || box[0] >= box[2] || box[1] >= box[3] {
		return Buffer{}, ErrInvalid
	}
	return run(ctx, b, w, h, 3, filter, [6]float64{box[0], box[1], box[2], box[3]})
}

// GaussianBlur applies the qualified three-pass extended-box blur to Gray8.
func GaussianBlur(ctx context.Context, b Buffer, radius float64) (Buffer, error) {
	if e := ctx.Err(); e != nil {
		return Buffer{}, e
	}
	if b.Validate() != nil || b.Channels != 1 || math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 || radius > 32768 {
		return Buffer{}, ErrInvalid
	}
	out := Buffer{Width: b.Width, Height: b.Height, Channels: 1, Pixels: make([]byte, len(b.Pixels))}
	ok := C.raster_blur((*C.uchar)(unsafe.Pointer(&b.Pixels[0])), (*C.uchar)(unsafe.Pointer(&out.Pixels[0])), C.int(b.Width), C.int(b.Height), C.double(radius))
	if e := ctx.Err(); e != nil {
		return Buffer{}, e
	}
	if ok == 0 {
		return Buffer{}, ErrNative
	}
	return out, nil
}

// Mark describes an inclusive rectangle, ellipse or line. Coordinates truncate
// toward zero at rasterization, preserving the native integer drawing contract.
type MarkKind int

const (
	Rectangle MarkKind = iota
	Ellipse
	Line
)

type Mark struct {
	Kind        MarkKind
	Coordinates [4]float64
	Ink         byte
	Width       int
}

// PaintPolygon returns an owned Gray8 buffer with an inclusive, filled polygon.
func PaintPolygon(ctx context.Context, b Buffer, points [][2]int, ink byte) (Buffer, error) {
	if e := ctx.Err(); e != nil {
		return Buffer{}, e
	}
	if b.Validate() != nil || b.Channels != 1 || len(points) < 3 || len(points) > 8192 {
		return Buffer{}, ErrInvalid
	}
	data := make([]C.int, 0, len(points)*2)
	for _, p := range points {
		for _, v := range p {
			if v < -1000000 || v > 1000000 {
				return Buffer{}, ErrInvalid
			}
			data = append(data, C.int(v))
		}
	}
	b.Pixels = bytes.Clone(b.Pixels)
	ok := C.raster_polygon((*C.uchar)(unsafe.Pointer(&b.Pixels[0])), C.int(b.Width), C.int(b.Height), C.int(len(points)), &data[0], C.int(ink))
	if e := ctx.Err(); e != nil {
		return Buffer{}, e
	}
	if ok == 0 {
		return Buffer{}, ErrNative
	}
	return b, nil
}

func DrawGray(ctx context.Context, w, h int, marks []Mark) (Buffer, error) {
	if !validSize(w, h) {
		return Buffer{}, ErrInvalid
	}
	return drawMarks(ctx, Buffer{Width: w, Height: h, Channels: 1, Pixels: make([]byte, w*h)}, marks)
}

// PaintGray returns an independently owned Gray8 raster with marks applied.
func PaintGray(ctx context.Context, b Buffer, marks []Mark) (Buffer, error) {
	if b.Validate() != nil || b.Channels != 1 {
		return Buffer{}, ErrInvalid
	}
	b.Pixels = bytes.Clone(b.Pixels)
	return drawMarks(ctx, b, marks)
}
func drawMarks(ctx context.Context, out Buffer, marks []Mark) (Buffer, error) {
	if e := ctx.Err(); e != nil {
		return Buffer{}, e
	}
	if len(marks) > 16384 {
		return Buffer{}, ErrInvalid
	}
	if len(marks) == 0 {
		return out, nil
	}
	w, h := out.Width, out.Height
	data := make([]C.double, 0, len(marks)*7)
	for _, m := range marks {
		if m.Kind < Rectangle || m.Kind > Line || m.Width < 0 || m.Width > 32768 {
			return Buffer{}, ErrInvalid
		}
		for _, v := range m.Coordinates {
			if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1000000 {
				return Buffer{}, ErrInvalid
			}
		}
		if m.Kind != Line && (m.Coordinates[0] > m.Coordinates[2] || m.Coordinates[1] > m.Coordinates[3]) {
			return Buffer{}, ErrInvalid
		}
		data = append(data, C.double(m.Kind))
		for _, v := range m.Coordinates {
			data = append(data, C.double(v))
		}
		data = append(data, C.double(m.Ink), C.double(m.Width))
	}
	ok := C.raster_draw((*C.uchar)(unsafe.Pointer(&out.Pixels[0])), C.int(w), C.int(h), C.int(len(marks)), &data[0])
	if e := ctx.Err(); e != nil {
		return Buffer{}, e
	}
	if ok == 0 {
		return Buffer{}, ErrNative
	}
	return out, nil
}
