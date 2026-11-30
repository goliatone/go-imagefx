package kernels

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	fx "github.com/goliatone/go-imagefx"
	"testing"
)

func TestPosterizeV3RejectsPartialOrigin(t *testing.T) {
	r := fx.Request{Operation: fx.Operation{ID: fx.Posterize, Version: 3, Parameters: []float64{2}}, Frame: fx.Frame{Format: fx.Gray8, Width: 2, Height: 1, Stride: 2, Pixels: []byte{80, 90}}, Context: fx.Context{DPI: 300, WidthMM: 1, HeightMM: 1, OriginX: 1}}
	if _, err := fx.PlanRequest(r, fx.DefaultLimits()); !errors.Is(err, fx.ErrInvalid) {
		t.Fatalf("partial histogram accepted: %v", err)
	}
	r.Operation.Version = 2
	if _, err := fx.PlanRequest(r, fx.DefaultLimits()); err != nil {
		t.Fatalf("point v2 rejected: %v", err)
	}
}
func TestStippleV2DotSizeAndNestedTones(t *testing.T) {
	for _, dpi := range []float64{300, 600, 1200} {
		t.Run(fmt.Sprintf("%g-dpi", dpi), func(t *testing.T) {
			pitch := half(.6 * dpi / 25.4)
			n := uint32(pitch)
			diameter := half(.2 * dpi / 25.4)
			var previous []byte
			for tone := 0; tone < 255; tone++ {
				p := bytes.Repeat([]byte{byte(tone)}, int(n*n))
				r := fx.Request{Operation: fx.Operation{ID: fx.Stipple, Version: 2, Parameters: []float64{100, .2, 0, 1, .6}}, Frame: fx.Frame{Format: fx.Transmission8, Width: n, Height: n, Stride: n, Pixels: p}, Context: fx.Context{DPI: dpi, WidthMM: .6, HeightMM: .6}}
				out, err := (Executor{Limits: fx.DefaultLimits()}).Execute(context.Background(), r)
				if err != nil {
					t.Fatal(err)
				}
				minX, maxX := int(n), -1
				for i, v := range out.Pixels {
					if previous != nil && previous[i] == 255 && v != 255 {
						t.Fatalf("tone %d dot shrank or moved at pixel %d", tone, i)
					}
					if v == 255 {
						x := i % int(n)
						minX = min(minX, x)
						maxX = max(maxX, x)
					}
				}
				if tone <= 192 && maxX >= 0 && maxX-minX+1 > diameter {
					t.Fatalf("tone %d diameter %d > %d", tone, maxX-minX+1, diameter)
				}
				previous = out.Pixels
			}
		})
	}
}
func TestStippleV2Cancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := fx.Request{Operation: fx.Operation{ID: fx.Stipple, Version: 2, Parameters: []float64{100, 2, 0, 1, 5}}, Frame: fx.Frame{Format: fx.Transmission8, Width: 1, Height: 1, Stride: 1, Pixels: []byte{128}}, Context: fx.Context{DPI: 9600, WidthMM: 1, HeightMM: 1}}
	if _, err := (Executor{Limits: fx.DefaultLimits()}).Execute(ctx, r); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
}
func TestStippleV2ChecksCancellationWithinLongRows(t *testing.T) {
	n := uint32(8193)
	r := fx.Request{Operation: fx.Operation{ID: fx.Stipple, Version: 2, Parameters: []float64{100, 2, 0, 1, 5}}, Frame: fx.Frame{Format: fx.Transmission8, Width: n, Height: 1, Stride: n, Pixels: bytes.Repeat([]byte{128}, int(n))}, Context: fx.Context{DPI: 9600, WidthMM: 25, HeightMM: 1}}
	plan, err := fx.PlanRequest(r, fx.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	err = Apply(r, plan, func() error {
		calls++
		if calls == 2 {
			return context.Canceled
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) || calls != 2 {
		t.Fatalf("long row cancellation: calls=%d err=%v", calls, err)
	}
}

func TestStippleV2HighlightsApproachWhite(t *testing.T) {
	for _, density := range []float64{0, 37, 100} {
		for _, dpi := range []float64{300, 600} {
			const n = uint32(120)
			previous := []byte(nil)
			for _, tone := range []byte{192, 208, 224, 240, 254, 255} {
				f := fx.Frame{Format: fx.Transmission8, Width: n, Height: n, Stride: n, Pixels: bytes.Repeat([]byte{tone}, int(n*n))}
				r := fx.Request{Operation: fx.Operation{ID: fx.Stipple, Version: 2, Parameters: []float64{density, .2, 0, 42, .6}}, Frame: f, Context: fx.Context{DPI: dpi, WidthMM: 10, HeightMM: 10}}
				out, err := (Executor{Limits: fx.DefaultLimits()}).Execute(context.Background(), r)
				if err != nil {
					t.Fatal(err)
				}
				for i, v := range out.Pixels {
					if previous != nil && previous[i] == 255 && v != 255 {
						t.Fatalf("density %g dpi %g tone %d not nested at %d", density, dpi, tone, i)
					}
				}
				if tone == 254 && bytes.Count(out.Pixels, []byte{255}) < int(n*n)*95/100 {
					t.Fatalf("density %g dpi %g: highlights remain dark", density, dpi)
				}
				if tone == 255 && bytes.Count(out.Pixels, []byte{255}) != int(n*n) {
					t.Fatal("white must remain clear")
				}
				previous = out.Pixels
			}
		}
	}
}
