package kernels

import (
	"context"
	"testing"

	fx "github.com/goliatone/go-imagefx"
)

func TestWoodcutV2LiftsShadowsAndPreservesLegacy(t *testing.T) {
	pixels := []byte{0, 0, 0, 255, 64, 64, 64, 255, 255, 255, 255, 255, 60, 80, 100, 0}
	run := func(version uint32) fx.Frame {
		t.Helper()
		f := fx.Frame{Format: fx.RGBA8, Width: 4, Height: 1, Stride: 16, Pixels: append([]byte(nil), pixels...)}
		req := fx.Request{Operation: fx.Operation{ID: fx.Woodcut, Version: version, Parameters: []float64{0, 0, 2, 32, .2}}, Frame: f, Context: fx.Context{DPI: 300, WidthMM: 4, HeightMM: 1}}
		result, err := (Executor{Limits: fx.DefaultLimits()}).Execute(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	old, next := run(1), run(2)
	if old.Pixels[4] != 0 || next.Pixels[4] != 255 {
		t.Fatalf("shadow old/new: %d/%d", old.Pixels[4], next.Pixels[4])
	}
	for _, idx := range []int{0, 8, 12, 13, 14, 15} {
		if old.Pixels[idx] != next.Pixels[idx] || next.Pixels[idx] != pixels[idx] {
			t.Fatalf("endpoint/hidden pixel %d changed: %d/%d", idx, old.Pixels[idx], next.Pixels[idx])
		}
	}
	if _, err := fx.Describe(fx.Woodcut, 3); err == nil {
		t.Fatal("unsupported version accepted")
	}
}
