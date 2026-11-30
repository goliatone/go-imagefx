package imagefx_test

import (
	"bytes"
	"context"
	"fmt"
	fx "github.com/goliatone/go-imagefx"
	"github.com/goliatone/go-imagefx/kernels"
	"testing"
)

func TestQualityCandidateNativeGuestParity(t *testing.T) {
	_, guest := runner(t)
	cases := []struct {
		id, version uint32
		format      fx.Format
		params      []float64
	}{
		{fx.Posterize, 3, fx.Gray8, []float64{2}},
		{fx.Woodcut, 3, fx.RGBA8, []float64{.7, 0, 4, 32, .2}},
		{fx.Stipple, 2, fx.Transmission8, []float64{100, .2, 0, 1, .6}},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("operation-%d", tc.id), func(t *testing.T) {
			pixels := make([]byte, 32*32*tc.format.Channels())
			for i := range pixels {
				pixels[i] = byte((i*37 + 91) % 256)
			}
			if tc.format == fx.RGBA8 {
				for i := 3; i < len(pixels); i += 4 {
					pixels[i] = 255
				}
			}
			req := fx.Request{Operation: fx.Operation{ID: tc.id, Version: tc.version, Parameters: tc.params}, Frame: fx.Frame{Format: tc.format, Width: 32, Height: 32, Stride: uint32(32 * tc.format.Channels()), Pixels: pixels}, Context: fx.Context{DPI: 300, WidthMM: 2.7, HeightMM: 2.7}}
			native, e := (kernels.Executor{Limits: fx.DefaultLimits()}).Execute(context.Background(), req)
			if e != nil {
				t.Fatal(e)
			}
			wasm, e := guest.Execute(context.Background(), req)
			if e != nil {
				t.Fatal(e)
			}
			if !bytes.Equal(native.Pixels, wasm.Pixels) {
				for i := range native.Pixels {
					if native.Pixels[i] != wasm.Pixels[i] {
						t.Fatalf("mismatch id %d at %d native %d guest %d", tc.id, i, native.Pixels[i], wasm.Pixels[i])
					}
				}
			}
		})
	}
}

func TestStippleV2NativeGuestAndStripeParity(t *testing.T) {
	_, guest := runner(t)
	for _, dpi := range []float64{300, 600, 9600} {
		for _, origin := range []int64{-11, 0, 17} {
			for _, density := range []float64{0, 37, 100} {
				n := uint32(64)
				pixels := make([]byte, n*n)
				for i := range pixels {
					pixels[i] = byte((i*17 + 19) % 256)
				}
				req := fx.Request{Operation: fx.Operation{ID: fx.Stipple, Version: 2, Parameters: []float64{density, .2, 0, 42, .6}}, Frame: fx.Frame{Format: fx.Transmission8, Width: n, Height: n, Stride: n, Pixels: pixels}, Context: fx.Context{DPI: dpi, WidthMM: float64(n) * 25.4 / dpi, HeightMM: float64(n) * 25.4 / dpi, OriginX: origin, OriginY: origin}}
				want, e := (kernels.Executor{Limits: fx.DefaultLimits()}).Execute(context.Background(), req)
				if e != nil {
					t.Fatal(e)
				}
				got, e := guest.Execute(context.Background(), req)
				if e != nil || !bytes.Equal(want.Pixels, got.Pixels) {
					t.Fatalf("guest mismatch dpi %.0f origin %d density %.0f: %v", dpi, origin, density, e)
				}
				striped, e := (fx.Striped{Executor: guest, MaxBytes: 2048, Limits: fx.DefaultLimits()}).Execute(context.Background(), req)
				if e != nil || !bytes.Equal(want.Pixels, striped.Pixels) {
					t.Fatalf("stripe mismatch dpi %.0f origin %d density %.0f: %v", dpi, origin, density, e)
				}
			}
		}
	}
}

type countExecutor struct {
	fx.Executor
	calls int
}

func (e *countExecutor) Execute(ctx context.Context, r fx.Request) (fx.Frame, error) {
	e.calls++
	return e.Executor.Execute(ctx, r)
}
func TestStippleV2ReallyStripes(t *testing.T) {
	counter := &countExecutor{Executor: kernels.Executor{Limits: fx.DefaultLimits()}}
	f := fx.Frame{Format: fx.Transmission8, Width: 64, Height: 64, Stride: 64, Pixels: bytes.Repeat([]byte{100}, 64*64)}
	req := fx.Request{Operation: fx.Operation{ID: fx.Stipple, Version: 2, Parameters: []float64{100, .3, 0, 3, .6}}, Frame: f, Context: fx.Context{DPI: 300, WidthMM: 5.42, HeightMM: 5.42, OriginX: 7, OriginY: 4}}
	expected, err := counter.Executor.Execute(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := (fx.Striped{Executor: counter, MaxBytes: 512, Limits: fx.DefaultLimits()}).Execute(context.Background(), req)
	if err != nil || counter.calls < 2 || !bytes.Equal(expected.Pixels, actual.Pixels) {
		t.Fatalf("stripe calls %d err %v", counter.calls, err)
	}
}

func TestStippleV2HighlightGuestAndStripeParity(t *testing.T) {
	_, guest := runner(t)
	for _, tone := range []byte{192, 193, 224, 240, 254, 255} {
		for _, invert := range []float64{0, 1} {
			const n = uint32(96)
			req := fx.Request{Operation: fx.Operation{ID: fx.Stipple, Version: 2, Parameters: []float64{100, .2, invert, 61, .6}}, Frame: fx.Frame{Format: fx.Transmission8, Width: n, Height: n, Stride: n, Pixels: bytes.Repeat([]byte{tone}, int(n*n))}, Context: fx.Context{DPI: 300, WidthMM: 8, HeightMM: 8, OriginX: -7, OriginY: 13}}
			native, err := (kernels.Executor{Limits: fx.DefaultLimits()}).Execute(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			for _, executor := range []fx.Executor{guest, fx.Striped{Executor: guest, MaxBytes: 1024, Limits: fx.DefaultLimits()}} {
				got, err := executor.Execute(context.Background(), req)
				if err != nil || !bytes.Equal(native.Pixels, got.Pixels) {
					t.Fatalf("tone %d invert %.0f: %T: %v", tone, invert, executor, err)
				}
			}
		}
	}
}

func TestStippleV3HighlightGuestAndStripeParity(t *testing.T) {
	_, guest := runner(t)
	for _, tone := range []byte{192, 193, 224, 240, 254, 255} {
		for _, invert := range []float64{0, 1} {
			const n = uint32(96)
			req := fx.Request{Operation: fx.Operation{ID: fx.Stipple, Version: 3, Parameters: []float64{100, .2, invert, 61, .6}}, Frame: fx.Frame{Format: fx.Transmission8, Width: n, Height: n, Stride: n, Pixels: bytes.Repeat([]byte{tone}, int(n*n))}, Context: fx.Context{DPI: 300, WidthMM: 8, HeightMM: 8, OriginX: -7, OriginY: 13}}
			native, err := (kernels.Executor{Limits: fx.DefaultLimits()}).Execute(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			for _, executor := range []fx.Executor{guest, fx.Striped{Executor: guest, MaxBytes: 1024, Limits: fx.DefaultLimits()}} {
				got, err := executor.Execute(context.Background(), req)
				if err != nil || !bytes.Equal(native.Pixels, got.Pixels) {
					t.Fatalf("tone %d invert %.0f: %T: %v", tone, invert, executor, err)
				}
			}
		}
	}
}

func TestStippleV4HighlightGuestAndStripeParity(t *testing.T) {
	_, guest := runner(t)
	for _, tone := range []byte{128, 192, 193, 224, 240, 248, 254, 255} {
		for _, invert := range []float64{0, 1} {
			const n = uint32(96)
			req := fx.Request{Operation: fx.Operation{ID: fx.Stipple, Version: 4, Parameters: []float64{100, .2, invert, 61, .6}}, Frame: fx.Frame{Format: fx.Transmission8, Width: n, Height: n, Stride: n, Pixels: bytes.Repeat([]byte{tone}, int(n*n))}, Context: fx.Context{DPI: 300, WidthMM: 8, HeightMM: 8, OriginX: -7, OriginY: 13}}
			native, err := (kernels.Executor{Limits: fx.DefaultLimits()}).Execute(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			for _, executor := range []fx.Executor{guest, fx.Striped{Executor: guest, MaxBytes: 1024, Limits: fx.DefaultLimits()}} {
				got, err := executor.Execute(context.Background(), req)
				if err != nil || !bytes.Equal(native.Pixels, got.Pixels) {
					t.Fatalf("tone %d invert %.0f: %T: %v", tone, invert, executor, err)
				}
			}
		}
	}
}

func TestStippleV5HighlightGuestAndStripeParity(t *testing.T) {
	_, guest := runner(t)
	for _, density := range []float64{0, 37, 100} {
		for _, tone := range []byte{128, 192, 193, 200, 208, 224, 240, 248, 254, 255} {
			for _, invert := range []float64{0, 1} {
				const n = uint32(96)
				req := fx.Request{Operation: fx.Operation{ID: fx.Stipple, Version: 5, Parameters: []float64{density, .2, invert, 61, .6}}, Frame: fx.Frame{Format: fx.Transmission8, Width: n, Height: n, Stride: n, Pixels: bytes.Repeat([]byte{tone}, int(n*n))}, Context: fx.Context{DPI: 300, WidthMM: 8, HeightMM: 8, OriginX: -7, OriginY: 13}}
				native, err := (kernels.Executor{Limits: fx.DefaultLimits()}).Execute(context.Background(), req)
				if err != nil {
					t.Fatal(err)
				}
				for _, executor := range []fx.Executor{guest, fx.Striped{Executor: guest, MaxBytes: 1024, Limits: fx.DefaultLimits()}} {
					got, err := executor.Execute(context.Background(), req)
					if err != nil || !bytes.Equal(native.Pixels, got.Pixels) {
						t.Fatalf("density %.0f tone %d invert %.0f: %T: %v", density, tone, invert, executor, err)
					}
				}
			}
		}
	}
}
