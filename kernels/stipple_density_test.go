package kernels

import (
	"bytes"
	"context"
	fx "github.com/goliatone/go-imagefx"
	"testing"
)

func TestStippleV5DensityModulatesHighlights(t *testing.T) {
	const n = uint32(128)
	for _, dpi := range []float64{300, 600} {
		for _, seed := range []uint32{1, 61} {
			priorDensity := map[byte][]byte{}
			for _, density := range []float64{0, 1, 37, 99, 100} {
				var priorTone []byte
				for _, tone := range []byte{0, 128, 192, 193, 200, 208, 224, 240, 254, 255} {
					frame := fx.Frame{Format: fx.Transmission8, Width: n, Height: n, Stride: n, Pixels: bytes.Repeat([]byte{tone}, int(n*n))}
					req := fx.Request{Operation: fx.Operation{ID: fx.Stipple, Version: 5, Parameters: []float64{density, .3, 0, float64(seed), .6}}, Frame: frame, Context: fx.Context{DPI: dpi, WidthMM: 10.8, HeightMM: 10.8, OriginX: -11, OriginY: 17}}
					got, err := (Executor{Limits: fx.DefaultLimits()}).Execute(context.Background(), req)
					if err != nil {
						t.Fatal(err)
					}
					for i, v := range got.Pixels {
						if priorTone != nil && priorTone[i] == 255 && v != 255 {
							t.Fatalf("dpi=%g seed=%d density=%g tone=%d not nested", dpi, seed, density, tone)
						}
					}
					if density == 0 && tone < 255 && bytes.Count(got.Pixels, []byte{255}) != 0 {
						t.Fatalf("zero density activates nonwhite tone %d", tone)
					}
					if previous := priorDensity[tone]; previous != nil {
						for i, v := range got.Pixels {
							if previous[i] == 255 && v != 255 {
								t.Fatalf("density %g removed mark at tone %d pixel %d", density, tone, i)
							}
						}
					}
					priorDensity[tone] = got.Pixels
					if tone == 255 && bytes.Count(got.Pixels, []byte{255}) != int(n*n) {
						t.Fatalf("density %g white not clear", density)
					}
					priorTone = got.Pixels
				}
			}
		}
	}
}
