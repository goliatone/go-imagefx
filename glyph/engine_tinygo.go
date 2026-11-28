//go:build tinygo

package glyph

/*
#cgo CFLAGS: -Ithird_party/freetype/include -I. -Ilibc -DFT2_BUILD_LIBRARY
#include "config.h"
#include "engine.h"
*/
import "C"
import (
	"context"
	fx "github.com/goliatone/go-imagefx"
	"unsafe"
)

// Each guest is single-threaded and fresh per request. No state crosses instances.
var active struct {
	ctx  context.Context
	l    fx.Limits
	used uint64
	err  error
	keep [][]byte
}

//export glyph_check
func glyphCheck() int32 {
	if active.err == nil {
		active.err = active.ctx.Err()
	}
	if active.err != nil {
		return 0
	}
	return 1
}

//export glyph_alloc
func glyphAlloc(n uint32) uint32 {
	if glyphCheck() == 0 {
		return 0
	}
	if n == 0 || uint64(n) > active.l.MaxBufferBytes || uint64(n)+128 > active.l.MaxWorkingBytes || active.used > active.l.MaxWorkingBytes-uint64(n)-128 {
		active.err = fx.ErrBudget
		return 0
	}
	active.used += uint64(n) + 128
	b := make([]byte, n)
	active.keep = append(active.keep, b)
	return uint32(uintptr(unsafe.Pointer(&b[0])))
}

//export glyph_output
func glyphOutput(w, h int32) int32 {
	if w < 0 || h < 0 || w > 32768 || h > 32768 || uint64(w)*uint64(h) > active.l.MaxPixels || uint64(w)*uint64(h) > active.l.MaxBufferBytes {
		active.err = fx.ErrBudget
		return 0
	}
	return glyphCheck()
}
func Render(ctx context.Context, r Request, l fx.Limits) (Result, error) {
	if e := ctx.Err(); e != nil {
		return Result{}, e
	}
	l = bounded(l)
	n, e := validate(r, l)
	if e != nil {
		return Result{}, e
	}
	if r.Text == "" {
		return Result{WorkingBytes: n}, nil
	}
	active.ctx, active.l, active.used, active.err = ctx, l, n, nil
	active.keep = nil
	defer func() { active.keep = nil; active.ctx = nil }()
	points := []rune(r.Text)
	v := C.glyph_run((*C.uchar)(unsafe.Pointer(&r.Font[0])), C.size_t(len(r.Font)), (*C.uint32_t)(unsafe.Pointer(&points[0])), C.int(len(points)), C.double(r.Size), C.int(r.Mode), C.double(r.X), C.double(r.Y))
	if active.err != nil {
		return Result{}, active.err
	}
	if v.error != 0 {
		return Result{}, fx.ErrInvalid
	}
	out := Result{Metrics: Metrics{int(v.left), int(v.top), int(v.right), int(v.bottom), float64(v.advance)}, Width: int(v.width), Height: int(v.height)}
	count := out.Width * out.Height
	if count > 0 {
		ptr := glyphAlloc(uint32(count))
		if ptr == 0 {
			return Result{}, active.err
		}
		out.Pixels = unsafe.Slice((*byte)(unsafe.Pointer(uintptr(ptr))), count)
		src := unsafe.Slice((*byte)(unsafe.Pointer(v.pixels)), count)
		for i := range src {
			if i%256 == 0 && glyphCheck() == 0 {
				return Result{}, active.err
			}
			out.Pixels[i] = src[i]
		}
	}
	out.WorkingBytes = active.used
	if e = ValidateResult(r, out, l); e != nil {
		return Result{}, e
	}
	if e = ctx.Err(); e != nil {
		return Result{}, e
	}
	return out, nil
}
