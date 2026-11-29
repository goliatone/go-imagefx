package imagefx_test

import (
	"bytes"
	"context"
	"testing"

	fx "github.com/goliatone/go-imagefx"
	"github.com/goliatone/go-imagefx/kernels"
)

func TestWoodcutVersionParity(t *testing.T) {
	_, guest := runner(t)
	native := kernels.Executor{Limits: fx.DefaultLimits()}
	pixels := []byte{0, 0, 0, 255, 64, 64, 64, 255, 128, 128, 128, 128, 255, 255, 255, 255, 30, 50, 70, 0}
	for _, version := range []uint32{1, 2} {
		req := fx.Request{Operation: fx.Operation{ID: fx.Woodcut, Version: version, Parameters: []float64{.7, 0, 2, 32, .2}}, Frame: fx.Frame{Format: fx.RGBA8, Width: 5, Height: 1, Stride: 20, Pixels: append([]byte(nil), pixels...)}, Context: fx.Context{DPI: 300, WidthMM: 5, HeightMM: 1}}
		want, err := native.Execute(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		got, err := guest.Execute(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(want.Pixels, got.Pixels) {
			t.Fatalf("v%d native/guest mismatch: %v != %v", version, want.Pixels, got.Pixels)
		}
	}
}

func TestWoodcutV2AllTonesNativeGuest(t *testing.T) {
	_, guest := runner(t)
	native := kernels.Executor{Limits: fx.DefaultLimits()}
	pixels := make([]byte, 256*4)
	for i := 0; i < 256; i++ {
		pixels[i*4], pixels[i*4+1], pixels[i*4+2], pixels[i*4+3] = byte(i), byte(i), byte(i), 255
	}
	for _, levels := range []float64{2, 4, 16} {
		req := fx.Request{Operation: fx.Operation{ID: fx.Woodcut, Version: 2, Parameters: []float64{0, 0, levels, 32, .2}}, Frame: fx.Frame{Format: fx.RGBA8, Width: 256, Height: 1, Stride: 1024, Pixels: pixels}, Context: fx.Context{DPI: 300, WidthMM: 256, HeightMM: 1}}
		want, err := native.Execute(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		got, err := guest.Execute(context.Background(), req)
		if err != nil || !bytes.Equal(want.Pixels, got.Pixels) {
			t.Fatalf("levels %v: parity: %v", levels, err)
		}
	}
}
