package finishing_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	fx "github.com/goliatone/go-imagefx"
	f "github.com/goliatone/go-imagefx/finishing"
)

func TestUnusedPlanesAreNotRead(t *testing.T) {
	good := fx.Frame{Format: fx.Gray8, Width: 3, Height: 2, Stride: 3, Pixels: []byte{1, 2, 3, 4, 5, 6}}
	malformed := []fx.Frame{
		{Format: fx.Gray8, Width: 3, Height: 2, Stride: 3},
		{Format: fx.Gray8, Width: 3, Height: 2, Stride: 3, Pixels: []byte{99}},
		{Format: fx.Gray8, Width: 3, Height: 2, Stride: ^uint32(0), Pixels: []byte{99}},
		{Format: fx.RGBA8, Width: 3, Height: 2, Stride: 12, SupportStride: 3, Support: []byte{99}},
	}
	for _, tc := range []struct {
		name string
		base f.Request
		set  func(*f.Request, fx.Frame)
	}{
		{"fill-image", f.Request{Operation: "fill", Width: 3, Height: 2, Value: 42}, func(r *f.Request, b fx.Frame) { r.Image = b }},
		{"fill-coverage", f.Request{Operation: "fill", Width: 3, Height: 2, Value: 42}, func(r *f.Request, b fx.Frame) { r.Coverage = b }},
		{"max-coverage", f.Request{Operation: "max", Image: good, Other: good}, func(r *f.Request, b fx.Frame) { r.Coverage = b }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want, e := f.Render(context.Background(), tc.base, fx.DefaultLimits())
			if e != nil {
				t.Fatal(e)
			}
			for _, b := range malformed {
				before := b.Clone()
				r := tc.base
				tc.set(&r, b)
				l := fx.DefaultLimits()
				l.MaxWorkingBytes = want.WorkingBytes
				plan, e := f.PlanRequest(r, l)
				if e != nil || plan.WorkingBytes != want.WorkingBytes {
					t.Fatal("unused plane changed plan", e)
				}
				got, e := f.Render(context.Background(), r, l)
				if e != nil || !reflect.DeepEqual(got, want) {
					t.Fatal("unused plane changed result", e)
				}
				if !reflect.DeepEqual(b, before) {
					t.Fatal("unused plane mutated")
				}
				l.MaxWorkingBytes--
				if v, e := f.Render(context.Background(), r, l); !errors.Is(e, fx.ErrBudget) || !reflect.DeepEqual(v, f.Result{}) {
					t.Fatal("budget returns partial output", e)
				}
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				if v, e := f.Render(ctx, r, fx.DefaultLimits()); !errors.Is(e, context.Canceled) || !reflect.DeepEqual(v, f.Result{}) {
					t.Fatal("cancelled result", e)
				}
			}
		})
	}
}

func TestRequiredMalformedPlanesReturnNoOutput(t *testing.T) {
	good := fx.Frame{Format: fx.Gray8, Width: 1, Height: 1, Stride: 1, Pixels: []byte{42}}
	bad := good
	bad.Pixels = nil
	for _, r := range []f.Request{{Operation: "max", Image: bad, Other: good}, {Operation: "max", Image: good, Other: bad}, {Operation: "mix", Image: good, Other: good, Coverage: bad}} {
		if _, e := f.PlanRequest(r, fx.DefaultLimits()); !errors.Is(e, fx.ErrInvalid) {
			t.Fatal("invalid plan accepted", e)
		}
		if v, e := f.Render(context.Background(), r, fx.DefaultLimits()); !errors.Is(e, fx.ErrInvalid) || !reflect.DeepEqual(v, f.Result{}) {
			t.Fatal("invalid result", e)
		}
	}
}
