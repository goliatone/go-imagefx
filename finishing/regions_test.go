package finishing_test

import (
	"context"
	"errors"
	fx "github.com/goliatone/go-imagefx"
	f "github.com/goliatone/go-imagefx/finishing"
	"reflect"
	"testing"
)

func TestRegionReplacementAndOverlap(t *testing.T) {
	gray := func(p ...byte) fx.Frame {
		return fx.Frame{Format: fx.Gray8, Width: uint32(len(p)), Height: 1, Stride: uint32(len(p)), Pixels: p}
	}
	r := f.Request{Operation: "regions", Image: gray(0, 1, 2, 255, 255, 2), Coverage: gray(1, 127, 127, 254, 255, 0), RegionID: 1}
	got, e := f.Render(context.Background(), r, fx.DefaultLimits())
	if e != nil || !reflect.DeepEqual(got.Image.Pixels, []byte{1, 1, 255, 255, 1, 2}) {
		t.Fatal("region transition", got, e)
	}
	if got.Detail.Pixels[0] != 0 || got.Detail.Pixels[1] != 255 || got.Detail.Pixels[2] != 255 || got.Detail.Pixels[255] != 255 {
		t.Fatal("presence", got.Detail.Pixels)
	}
	// A fully opaque later layer replaces mixed coverage and removes stale presence.
	r.Image, r.Coverage = got.Image, gray(255, 255, 255, 255, 255, 255)
	got, e = f.Render(context.Background(), r, fx.DefaultLimits())
	if e != nil || got.Detail.Pixels[255] != 0 || got.Detail.Pixels[2] != 0 {
		t.Fatal("stale presence", e)
	}
	for _, id := range []uint32{0, 255, 256, ^uint32(0)} {
		r.RegionID = id
		out, e := f.Render(context.Background(), r, fx.DefaultLimits())
		if !errors.Is(e, fx.ErrInvalid) || !reflect.DeepEqual(out, f.Result{}) {
			t.Fatal("reserved ID", id, e)
		}
	}
	r = f.Request{Operation: "occupy", Image: gray(0, 0, 1), Coverage: gray(1, 255, 1)}
	out, e := f.Render(context.Background(), r, fx.DefaultLimits())
	if !errors.Is(e, f.ErrOverlap) || !reflect.DeepEqual(out, f.Result{}) {
		t.Fatal("late overlap publishes pixels", e)
	}
	r.Coverage = gray(1, 255, 0)
	if _, e = f.Render(context.Background(), r, fx.DefaultLimits()); e != nil {
		t.Fatal("recovery", e)
	}
	invalid := []f.Request{
		{Operation: "fill", Width: 3, Height: 4, Value: 256},
		{Operation: "fill", Width: 0, Height: 4},
		{Operation: "select", Image: gray(1, 2), Other: gray(3), Coverage: gray(1, 2), RegionID: 1},
		{Operation: "prepare", Image: gray(1, 2), Coverage: gray(1, 2)},
	}
	for _, request := range invalid {
		out, e := f.Render(context.Background(), request, fx.DefaultLimits())
		if !errors.Is(e, fx.ErrInvalid) || !reflect.DeepEqual(out, f.Result{}) {
			t.Fatal("invalid request", request.Operation, e)
		}
	}
	r.Coverage.Pixels = nil
	if _, e = f.Render(context.Background(), r, fx.DefaultLimits()); !errors.Is(e, fx.ErrInvalid) {
		t.Fatal("malformed coverage", e)
	}
}
