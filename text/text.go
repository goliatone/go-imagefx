// Package text exposes bounded basic-layout font metrics and monochrome masks.
// Font bytes, labels, line layout and physical print policy belong to its caller.
package text

/*
#cgo pkg-config: freetype2
#include "native.h"
*/
import "C"
import (
	"bytes"
	"context"
	"errors"
	"math"
	"strings"
	"unicode/utf8"
	"unsafe"
)

var ErrInvalid = errors.New("text: invalid font, text, size or output")

// Executor replaces glyph generation for a request while preserving host layout policy.
// Implementations must treat the supplied font bytes as read-only.
type Executor interface {
	Glyph(context.Context, []byte, string, float64, int, float64, float64) (Mask, error)
}
type executorKey struct{}

func WithExecutor(ctx context.Context, e Executor) context.Context {
	return context.WithValue(ctx, executorKey{}, e)
}

type Font struct{ data []byte }
type Metrics struct {
	Left, Top, Right, Bottom int
	Advance                  float64
}
type Mask struct {
	Metrics       Metrics
	Width, Height int
	Pixels        []byte
}

func New(data []byte) (*Font, error) {
	if len(data) == 0 || len(data) > 16<<20 {
		return nil, ErrInvalid
	}
	f := &Font{data: bytes.Clone(data)}
	_, e := f.Measure(context.Background(), "A", 12)
	if e != nil {
		return nil, e
	}
	return f, nil
}
func (f *Font) Measure(ctx context.Context, value string, size float64) (Metrics, error) {
	m, e := f.run(ctx, value, size, 0, 0, 0)
	return m.Metrics, e
}
func (f *Font) Render(ctx context.Context, value string, size, startX, startY float64) (Mask, error) {
	return f.run(ctx, value, size, 1, startX, startY)
}
func (f *Font) run(ctx context.Context, value string, size float64, render int, x, y float64) (Mask, error) {
	if e := ctx.Err(); e != nil {
		return Mask{}, e
	}
	if f == nil || len(f.data) == 0 || !utf8.ValidString(value) || utf8.RuneCountInString(value) > 4096 || math.IsNaN(size) || math.IsInf(size, 0) || size <= 0 || size > 2048 || math.IsNaN(x) || math.IsNaN(y) || x <= -1 || y <= -1 || x >= 1 || y >= 1 {
		return Mask{}, ErrInvalid
	}
	if executor, ok := ctx.Value(executorKey{}).(Executor); ok {
		return executor.Glyph(ctx, f.data, value, size, render, x, y)
	}
	points := []rune(value)
	if len(points) == 0 {
		return Mask{}, nil
	}
	flag := render
	r := C.text_run((*C.uchar)(unsafe.Pointer(&f.data[0])), C.size_t(len(f.data)), (*C.uint32_t)(unsafe.Pointer(&points[0])), C.int(len(points)), C.double(size), C.int(flag), C.double(x), C.double(y))
	defer C.text_free(&r)
	if e := ctx.Err(); e != nil {
		return Mask{}, e
	}
	if r.error != 0 {
		return Mask{}, ErrInvalid
	}
	out := Mask{Metrics: Metrics{int(r.left), int(r.top), int(r.right), int(r.bottom), float64(r.advance)}, Width: int(r.width), Height: int(r.height)}
	if r.pixels != nil {
		out.Pixels = C.GoBytes(unsafe.Pointer(r.pixels), C.int(r.width*r.height))
	}
	return out, nil
}

// Line positions use the default left-ascender anchor. Layout is independent of
// the target bitmap; drawing callers choose clipping, color and pixel storage.
type Line struct {
	Text string
	X, Y float64
}
type Layout struct {
	Bounds [4]float64
	Lines  []Line
}

func (f *Font) Layout(ctx context.Context, value string, size, spacing float64, center bool) (Layout, error) {
	var out Layout
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > 4096 || math.IsNaN(spacing) || math.IsInf(spacing, 0) || spacing < 0 || spacing > 2048 {
		return out, ErrInvalid
	}
	lines := strings.Split(value, "\n")
	if len(lines) > 256 {
		return out, ErrInvalid
	}
	metrics := make([]Metrics, len(lines))
	maxWidth := 0.
	for i, line := range lines {
		m, e := f.Measure(ctx, line, size)
		if e != nil {
			return out, e
		}
		metrics[i] = m
		maxWidth = max(maxWidth, m.Advance)
	}
	capital, e := f.Measure(ctx, "A", size)
	if e != nil {
		return out, e
	}
	lineSpacing := float64(capital.Bottom) + spacing
	for i, line := range lines {
		x, y := 0., float64(i)*lineSpacing
		if center && len(lines) > 1 {
			x = (maxWidth - metrics[i].Advance) / 2
		}
		m := metrics[i]
		bounds := [4]float64{x + float64(m.Left), y + float64(m.Top), x + float64(m.Right), y + float64(m.Bottom)}
		if i == 0 {
			out.Bounds = bounds
		} else {
			out.Bounds = [4]float64{min(out.Bounds[0], bounds[0]), min(out.Bounds[1], bounds[1]), max(out.Bounds[2], bounds[2]), max(out.Bounds[3], bounds[3])}
		}
		out.Lines = append(out.Lines, Line{line, x, y})
	}
	return out, nil
}

// RenderGray returns an antialiased coverage mask using the same basic layout.
func (f *Font) RenderGray(ctx context.Context, value string, size, startX, startY float64) (Mask, error) {
	return f.run(ctx, value, size, 2, startX, startY)
}
