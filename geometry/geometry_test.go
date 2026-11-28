package geometry_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"testing"
	"time"

	imagefx "github.com/goliatone/go-imagefx"
	g "github.com/goliatone/go-imagefx/geometry"
)

type vector struct {
	Name                            string
	Width, Height, Channels, OW, OH int
	Input, Output                   []byte
	Filter                          g.Filter
	Matrix                          []float64
	Box                             []float64
}

func (v vector) frame() imagefx.Frame {
	f := imagefx.Gray8
	if v.Channels == 4 {
		f = imagefx.RGBA8
	}
	return imagefx.Frame{Format: f, Width: uint32(v.Width), Height: uint32(v.Height), Stride: uint32(v.Width * v.Channels), Pixels: v.Input}
}
func (v vector) request() g.Request {
	r := g.Request{Width: uint32(v.OW), Height: uint32(v.OH), Filter: v.Filter}
	if len(v.Matrix) > 0 {
		r.Operation = g.AffineOp
		r.Matrix = [6]float64(v.Matrix)
	}
	if len(v.Box) > 0 {
		r.Operation = g.ResizeBoxOp
		r.Box = [4]float64(v.Box)
	}
	return r
}
func TestFrozenPixels(t *testing.T) {
	raw, e := os.ReadFile("../raster/testdata/vectors.json")
	if e != nil {
		t.Fatal(e)
	}
	var cases []vector
	if e = json.Unmarshal(raw, &cases); e != nil {
		t.Fatal(e)
	}
	for _, v := range cases {
		t.Run(v.Name, func(t *testing.T) {
			before := bytes.Clone(v.Input)
			out, e := g.Render(context.Background(), v.frame(), v.request(), imagefx.DefaultLimits())
			if e != nil {
				t.Fatal(e)
			}
			if !bytes.Equal(out.Pixels, v.Output) {
				for i, p := range out.Pixels {
					if p != v.Output[i] {
						t.Fatalf("byte %d: got %d want %d", i, p, v.Output[i])
					}
				}
				t.Fatal("length mismatch")
			}
			if !bytes.Equal(before, v.Input) {
				t.Fatal("mutated input")
			}
		})
	}
}
func testFrame(w, h uint32) imagefx.Frame {
	b := imagefx.Frame{Format: imagefx.RGBA8, Width: w, Height: h, Stride: w * 4, Pixels: make([]byte, int(w*h*4))}
	for i := range b.Pixels {
		b.Pixels[i] = byte(i*29 + i/7)
	}
	return b
}
func TestLimitsAndOwnership(t *testing.T) {
	b := testFrame(37, 91)
	before := bytes.Clone(b.Pixels)
	for _, r := range []g.Request{
		{Width: 37, Height: 91, Filter: g.Lanczos},
		{Width: 73, Height: 17, Filter: g.Lanczos},
		{Width: 13, Height: 133, Filter: g.Bicubic},
		{Operation: g.ResizeBoxOp, Width: 11, Height: 23, Filter: g.Lanczos, Box: [4]float64{.3, .7, 34.1, 87.8}},
		{Operation: g.AffineOp, Width: 62, Height: 81, Filter: g.Bicubic, Matrix: [6]float64{.9, .2, -4, -.2, .9, 8}},
	} {
		l := imagefx.DefaultLimits()
		p, e := g.Plan(b, r, l)
		if e != nil {
			t.Fatal(e)
		}
		l.MaxWorkingBytes = p.WorkingBytes - 1
		out, e := g.Render(context.Background(), b, r, l)
		if !errors.Is(e, imagefx.ErrBudget) || len(out.Pixels) != 0 {
			t.Fatalf("budget rejected too late: %v", e)
		}
		l.MaxWorkingBytes = p.WorkingBytes
		out, e = g.Render(context.Background(), b, r, l)
		if e != nil {
			t.Fatal(e)
		}
		out.Pixels[0] ^= 255
		if !bytes.Equal(b.Pixels, before) {
			t.Fatal("output aliases source")
		}
		l = imagefx.DefaultLimits()
		l.MaxBufferBytes = p.OutputBytes - 1
		if _, e = g.Render(context.Background(), b, r, l); !errors.Is(e, imagefx.ErrBudget) {
			t.Fatalf("output limit: %v", e)
		}
	}
	l := imagefx.DefaultLimits()
	l.MaxPixels = 4000
	if _, e := g.Resize(context.Background(), b, 100, 100, g.Box, l); !errors.Is(e, imagefx.ErrBudget) {
		t.Fatal(e)
	}
}

// A deterministic context cancels after work has begun, without timing races.
// Err is observed at bounded work checkpoints by both native Go and WASM.
type countingContext struct {
	context.Context
	remaining int
}

func (c *countingContext) Err() error {
	c.remaining--
	if c.remaining <= 0 {
		return context.Canceled
	}
	return nil
}
func TestCancellation(t *testing.T) {
	b := testFrame(41, 73)
	before := bytes.Clone(b.Pixels)
	rs := []g.Request{{Width: 41, Height: 73, Filter: g.Lanczos}, {Width: 17, Height: 113, Filter: g.Lanczos}, {Width: 101, Height: 23, Filter: g.Hamming}, {Operation: g.AffineOp, Width: 91, Height: 81, Filter: g.Bicubic, Matrix: [6]float64{1, .2, 0, -.2, 1, 9}}}
	for _, r := range rs {
		for _, after := range []int{1, 5, 80, 150} {
			ctx := &countingContext{context.Background(), after}
			out, e := g.Render(ctx, b, r, imagefx.DefaultLimits())
			if ctx.remaining <= 0 && (!errors.Is(e, context.Canceled) || len(out.Pixels) != 0) {
				t.Fatalf("partial/cancelled output at %d: %v", after, e)
			}
			if !bytes.Equal(b.Pixels, before) {
				t.Fatal("cancel mutated source")
			}
		}
	}
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	if _, e := g.Resize(ctx, b, 20, 30, g.Lanczos, imagefx.DefaultLimits()); !errors.Is(e, context.DeadlineExceeded) {
		t.Fatal(e)
	}
}
func TestInvalidContracts(t *testing.T) {
	b := testFrame(4, 5)
	l := imagefx.DefaultLimits()
	for _, r := range []g.Request{{Width: 0, Height: 5}, {Width: 32769, Height: 5}, {Width: 3, Height: 3, Filter: 99}, {Operation: 99, Width: 3, Height: 3}, {Operation: g.AffineOp, Width: 3, Height: 3, Filter: g.Bicubic, Matrix: [6]float64{math.NaN()}}, {Operation: g.ResizeBoxOp, Width: 3, Height: 3, Filter: g.Lanczos, Box: [4]float64{0, 0, 5, 5}}, {Operation: g.AffineOp, Width: 3, Height: 3, Filter: g.Lanczos}} {
		out, e := g.Render(context.Background(), b, r, l)
		if e == nil || len(out.Pixels) != 0 {
			t.Fatalf("accepted %+v", r)
		}
	}
	b.Support = make([]byte, 20)
	b.SupportStride = 4
	if _, e := g.Resize(context.Background(), b, 3, 3, g.Box, l); !errors.Is(e, imagefx.ErrUnsupported) {
		t.Fatal(e)
	}
}

func TestCancellationAtEveryCheckpoint(t *testing.T) {
	b := testFrame(3, 5)
	before := bytes.Clone(b.Pixels)
	for _, r := range []g.Request{
		{Width: 3, Height: 5, Filter: g.Lanczos},
		{Width: 7, Height: 2, Filter: g.Lanczos},
		{Width: 2, Height: 7, Filter: g.Bicubic},
		{Operation: g.ResizeBoxOp, Width: 3, Height: 5, Filter: g.Box, Box: [4]float64{0, 0, 3, 5}},
		{Operation: g.AffineOp, Width: 7, Height: 9, Filter: g.Bilinear, Matrix: [6]float64{1, .2, 0, -.2, 1, 1}},
	} {
		baseline := &countingContext{context.Background(), 1 << 20}
		want, e := g.Render(baseline, b, r, imagefx.DefaultLimits())
		if e != nil {
			t.Fatal(e)
		}
		checks := (1 << 20) - baseline.remaining
		for at := 1; at <= checks; at++ {
			ctx := &countingContext{context.Background(), at}
			out, e := g.Render(ctx, b, r, imagefx.DefaultLimits())
			if !errors.Is(e, context.Canceled) || len(out.Pixels) != 0 {
				t.Fatalf("request %+v checkpoint %d/%d: %v, %d output bytes", r, at, checks, e, len(out.Pixels))
			}
			if !bytes.Equal(b.Pixels, before) {
				t.Fatal("cancelled operation mutated input")
			}
		}
		got, e := g.Render(context.Background(), b, r, imagefx.DefaultLimits())
		if e != nil || !bytes.Equal(got.Pixels, want.Pixels) {
			t.Fatal("cancellation poisoned subsequent work", e)
		}
	}
}

func TestBudgetRejectsBeforeAllocation(t *testing.T) {
	b := testFrame(16, 16)
	l := imagefx.DefaultLimits()
	l.MaxWorkingBytes = 1
	allocations := testing.AllocsPerRun(10, func() {
		out, e := g.Resize(context.Background(), b, 3000, 3000, g.Lanczos, l)
		if !errors.Is(e, imagefx.ErrBudget) || len(out.Pixels) != 0 {
			panic("budget not rejected")
		}
	})
	if allocations != 0 {
		t.Fatalf("budget rejection allocated: %v", allocations)
	}
}

func TestPaddedStride(t *testing.T) {
	b := testFrame(9, 7)
	padded := b
	padded.Stride += 11
	padded.Pixels = bytes.Repeat([]byte{173}, int(padded.Stride*padded.Height))
	for y := uint32(0); y < b.Height; y++ {
		copy(padded.Pixels[y*padded.Stride:y*padded.Stride+b.Stride], b.Pixels[y*b.Stride:(y+1)*b.Stride])
	}
	before := bytes.Clone(padded.Pixels)
	for _, f := range []g.Filter{g.Nearest, g.Lanczos, g.Bicubic} {
		a, e := g.Resize(context.Background(), b, 13, 4, f, imagefx.DefaultLimits())
		if e != nil {
			t.Fatal(e)
		}
		c, e := g.Resize(context.Background(), padded, 13, 4, f, imagefx.DefaultLimits())
		if e != nil || !bytes.Equal(a.Pixels, c.Pixels) {
			t.Fatal("stride changed resize", e)
		}
	}
	if !bytes.Equal(before, padded.Pixels) {
		t.Fatal("padding mutated")
	}
}

func TestReducedResizeResources(t *testing.T) {
	b := testFrame(31, 29)
	r := g.Request{Operation: g.ResizeReducedOp, Width: 3, Height: 4, Filter: g.Lanczos}
	before := bytes.Clone(b.Pixels)
	for _, opaque := range []bool{false, true} {
		if opaque {
			for i := 3; i < len(b.Pixels); i += 4 {
				b.Pixels[i] = 255
			}
			before = bytes.Clone(b.Pixels)
		}
		baseline := &countingContext{context.Background(), 1 << 20}
		want, e := g.Render(baseline, b, r, imagefx.DefaultLimits())
		if e != nil {
			t.Fatal(e)
		}
		for at := 1; at <= (1<<20)-baseline.remaining; at++ {
			out, e := g.Render(&countingContext{context.Background(), at}, b, r, imagefx.DefaultLimits())
			if !errors.Is(e, context.Canceled) || len(out.Pixels) > 0 {
				t.Fatal("reduction cancellation", at, e)
			}
		}
		l := imagefx.DefaultLimits()
		p, e := g.Plan(b, r, l)
		if e != nil {
			t.Fatal(e)
		}
		l.MaxWorkingBytes = p.WorkingBytes - 1
		if n := testing.AllocsPerRun(3, func() {
			out, e := g.Render(context.Background(), b, r, l)
			if !errors.Is(e, imagefx.ErrBudget) || len(out.Pixels) > 0 {
				panic("budget")
			}
		}); n != 0 {
			t.Fatal("admission allocated", n)
		}
		l.MaxWorkingBytes++
		got, e := g.Render(context.Background(), b, r, l)
		if e != nil || !bytes.Equal(got.Pixels, want.Pixels) || !bytes.Equal(b.Pixels, before) {
			t.Fatal("budget/ownership", e)
		}
	}
}
