package imagefx_test

import (
	"bytes"
	"context"
	"testing"

	fx "github.com/goliatone/go-imagefx"
	"github.com/goliatone/go-imagefx/kernels"
)

func TestPosterizeVersionParity(t *testing.T) {
	_, guest := runner(t)
	native := kernels.Executor{Limits: fx.DefaultLimits()}
	pixels := make([]byte, 256)
	for i := range pixels {
		pixels[i] = byte(i)
	}
	for _, levels := range []float64{2, 3, 16} {
		var old, newer []byte
		for _, version := range []uint32{1, 2} {
			req := fx.Request{Operation: fx.Operation{ID: fx.Posterize, Version: version, Parameters: []float64{levels}}, Frame: fx.Frame{Format: fx.Gray8, Width: 16, Height: 16, Stride: 16, Pixels: pixels}, Context: fx.Context{DPI: 300, WidthMM: 25.4, HeightMM: 25.4}}
			a, err := native.Execute(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			b, err := guest.Execute(context.Background(), req)
			if err != nil || !bytes.Equal(a.Pixels, b.Pixels) {
				t.Fatalf("levels %v version %d parity: %v", levels, version, err)
			}
			if version == 1 {
				old = a.Pixels
			} else {
				newer = a.Pixels
			}
			striped, err := (fx.Striped{Executor: guest, MaxBytes: 64, Limits: fx.DefaultLimits()}).Execute(context.Background(), req)
			if err != nil || !bytes.Equal(a.Pixels, striped.Pixels) {
				t.Fatalf("levels %v version %d striped parity: %v", levels, version, err)
			}
		}
		if levels == 2 && (old[110] != 0 || newer[110] != 255) {
			t.Fatal("v2 failed to lift shadows")
		}
		if levels != 2 && !bytes.Equal(old, newer) {
			t.Fatalf("%v levels changed", levels)
		}
		if newer[0] != 0 || newer[255] != 255 {
			t.Fatal("endpoints changed")
		}
	}
}
