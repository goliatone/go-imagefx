package kernels

import (
	"bytes"
	"context"
	fx "github.com/goliatone/go-imagefx"
	"testing"
)

func TestQualityCandidateHistogramUsesSupport(t *testing.T) {
	pixels := []byte{10, 20, 180, 200, 255, 255}
	frame := fx.Frame{Format: fx.Gray8, Width: 6, Height: 1, Stride: 6, Pixels: pixels, Support: []byte{1, 1, 1, 1, 0, 0}, SupportStride: 6}
	r := fx.Request{Operation: fx.Operation{ID: fx.Posterize, Version: 3, Parameters: []float64{2}}, Frame: frame, Context: fx.Context{DPI: 300, WidthMM: 6, HeightMM: 1}}
	out, err := (Executor{Limits: fx.DefaultLimits()}).Execute(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Pixels[:4], []byte{0, 0, 255, 255}) {
		t.Fatalf("unexpected histogram result %v", out.Pixels)
	}
	if !bytes.Equal(out.Support, frame.Support) {
		t.Fatal("support changed")
	}
}
func TestStippleCandidateDeterministicAndRespondsToDiameter(t *testing.T) {
	pixels := bytes.Repeat([]byte{128}, 256*256)
	run := func(d float64) []byte {
		f := fx.Frame{Format: fx.Transmission8, Width: 256, Height: 256, Stride: 256, Pixels: pixels}
		r := fx.Request{Operation: fx.Operation{ID: fx.Stipple, Version: 2, Parameters: []float64{100, d, 0, 1, 1.2}}, Frame: f, Context: fx.Context{DPI: 300, WidthMM: 21.7, HeightMM: 21.7}}
		out, err := (Executor{Limits: fx.DefaultLimits()}).Execute(context.Background(), r)
		if err != nil {
			t.Fatal(err)
		}
		return out.Pixels
	}
	a, b, c := run(.2), run(.2), run(.4)
	if !bytes.Equal(a, b) || bytes.Equal(a, c) {
		t.Fatal("repeatability or diameter behavior failed")
	}
}
