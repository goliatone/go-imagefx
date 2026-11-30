package imagefx_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	fx "github.com/goliatone/go-imagefx"
	"github.com/goliatone/go-imagefx/kernels"
	"testing"
)

// The aggregate digest was captured from the v0.1.6 WASM guest. It covers
// two-pixel geometry, chunk boundaries, origins, densities, supports and inversion.
func TestStippleV5TwoPixelPublishedParity(t *testing.T) {
	_, wasm := runner(t)
	h := sha256.New()
	for _, width := range []uint32{1, 7, 511, 512, 513, 1030} {
		for _, origin := range []int64{-1031, -1, 0, 13} {
			for _, density := range []float64{0, 1, 37, 99, 100} {
				for _, invert := range []float64{0, 1} {
					const height = uint32(4)
					px := make([]byte, int(width*height))
					support := make([]byte, len(px))
					for i := range px {
						px[i] = byte((i*73 + int(width)*11 + int(origin)) & 255)
						if i%11 != 0 {
							support[i] = 255
						}
					}
					req := fx.Request{Operation: fx.Operation{ID: fx.Stipple, Version: 5, Parameters: []float64{density, .2, invert, 4294967295, .6}}, Frame: fx.Frame{Format: fx.Transmission8, Width: width, Height: height, Stride: width, Pixels: px, Support: support, SupportStride: width}, Context: fx.Context{DPI: 300, WidthMM: float64(width) * 25.4 / 300, HeightMM: 1, OriginX: origin, OriginY: origin}}
					native, err := (kernels.Executor{Limits: fx.DefaultLimits()}).Execute(context.Background(), req)
					if err != nil {
						t.Fatal(err)
					}
					got, err := wasm.Execute(context.Background(), req)
					if err != nil {
						t.Fatal(err)
					}
					if !bytes.Equal(native.Pixels, got.Pixels) || !bytes.Equal(native.Support, got.Support) {
						t.Fatalf("width=%d origin=%d density=%g invert=%g mismatched", width, origin, density, invert)
					}
					if width == 1030 {
						striped, err := (fx.Striped{Executor: wasm, MaxBytes: uint64(width) * 4, Limits: fx.DefaultLimits()}).Execute(context.Background(), req)
						if err != nil || !bytes.Equal(got.Pixels, striped.Pixels) || !bytes.Equal(got.Support, striped.Support) {
							t.Fatalf("stripe width=%d origin=%d density=%g invert=%g: %v", width, origin, density, invert, err)
						}
					}
					h.Write(got.Pixels)
					h.Write(got.Support)
				}
			}
		}
	}
	digest := fmt.Sprintf("%x", h.Sum(nil))
	const expected = "9699bdd0f0af6eea1f41e8f1034b0b09d08cd7669270eb4b2804e68063ffbf8f"
	if digest != expected {
		t.Fatalf("published output changed: %s", digest)
	}
}
