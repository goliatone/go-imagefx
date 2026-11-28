package imagefx_test

import (
	"errors"
	fx "github.com/goliatone/go-imagefx"
	"github.com/goliatone/go-imagefx/wasm/abi"
	"reflect"
	"testing"
)

func TestGeometryPlannerMatchesRealFrames(t *testing.T) {
	for _, v := range vectors(t) {
		t.Run(v.Name, func(t *testing.T) {
			r, _, e := abi.Decode(fixture(t, v.Request, v.RequestSHA256), false, fx.DefaultLimits())
			if e != nil {
				t.Fatal(e)
			}
			// Geometry describes tight buffers. Preserve metadata and repack padded rows.
			r.Frame.Stride = r.Frame.Width * r.Frame.Format.Channels()
			r.Frame.Pixels = make([]byte, int(r.Frame.Stride)*int(r.Frame.Height))
			support := len(r.Frame.Support) > 0
			if support {
				r.Frame.SupportStride = r.Frame.Width
				r.Frame.Support = make([]byte, int(r.Frame.Width)*int(r.Frame.Height))
			}
			got, e := fx.PlanGeometry(r.Operation, r.Frame.Format, r.Frame.Width, r.Frame.Height, support, r.Context, fx.DefaultLimits())
			if e != nil {
				t.Fatal(e)
			}
			want, e := fx.PlanRequest(r, fx.DefaultLimits())
			if e != nil {
				t.Fatal(e)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatal("allocation-free plan differs")
			}
		})
	}
}
func TestGeometryPlannerRejectsInvalidAndExcessiveFrames(t *testing.T) {
	op := fx.Operation{ID: fx.Posterize, Version: 1, Parameters: []float64{4}}
	c := fx.Context{DPI: 300, WidthMM: 10, HeightMM: 10}
	for _, size := range [][2]uint32{{0, 1}, {1, 0}, {^uint32(0), ^uint32(0)}} {
		if _, e := fx.PlanGeometry(op, fx.Gray8, size[0], size[1], true, c, fx.DefaultLimits()); e == nil {
			t.Fatal("accepted invalid dimensions", size)
		}
	}
	l := fx.DefaultLimits()
	l.MaxWorkingBytes = 1
	if _, e := fx.PlanGeometry(op, fx.Gray8, 20, 20, false, c, l); !errors.Is(e, fx.ErrBudget) && !errors.Is(e, fx.ErrInvalid) {
		t.Fatal(e)
	}
}
