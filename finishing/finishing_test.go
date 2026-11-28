package finishing_test

import (
	"context"
	"errors"
	fx "github.com/goliatone/go-imagefx"
	f "github.com/goliatone/go-imagefx/finishing"
	"math"
	"reflect"
	"testing"
)

type counted struct {
	context.Context
	n int
}

func (c *counted) Err() error {
	c.n--
	if c.n <= 0 {
		return context.Canceled
	}
	return nil
}
func TestBudgetCancellationAndOwnership(t *testing.T) {
	b := fx.Frame{Format: fx.Gray8, Width: 7, Height: 9, Stride: 10, Pixels: make([]byte, 90)}
	for i := range b.Pixels {
		b.Pixels[i] = byte(i * 23)
	}
	rs := []f.Request{{Operation: "finish", Image: b, Coverage: b, Clip: b, Mirror: true, Positive: true}, {Operation: "over", Image: b, Other: b, Coverage: b}, {Operation: "cover", Image: b, Cover: true, Box: [4]int{1, 2, 3, 4}}, {Operation: "dose", Films: []fx.Frame{b, b}, Durations: []float64{1, 2}, Width: 3, Height: 4, Box: [4]int{-1, -2, 4, 5}}, {Operation: "color", Films: []fx.Frame{b, b}, Tints: [][3]byte{{3, 20, 91}, {1, 255, 70}}, Width: 3, Height: 4, Box: [4]int{-1, -2, 4, 5}}}
	empty := fx.Frame{Format: fx.Gray8, Width: b.Width, Height: b.Height, Stride: b.Stride, Pixels: make([]byte, len(b.Pixels))}
	rs = append(rs,
		f.Request{Operation: "fill", Width: b.Width, Height: b.Height, Value: 255},
		f.Request{Operation: "prepare", Image: b, Coverage: b, Clip: b},
		f.Request{Operation: "regions", Image: b, Coverage: b, RegionID: 2},
		f.Request{Operation: "select", Image: b, Other: b, Coverage: b, RegionID: 2},
		f.Request{Operation: "mix", Image: b, Other: empty, Coverage: b},
		f.Request{Operation: "occupy", Image: empty, Coverage: b},
		f.Request{Operation: "safe", Image: b, Coverage: b},
		f.Request{Operation: "clear", Image: b, Coverage: b},
		f.Request{Operation: "max", Image: b, Other: empty},
	)
	rgba := fx.Frame{Format: fx.RGBA8, Width: b.Width, Height: b.Height, Stride: b.Width*4 + 3, Pixels: make([]byte, (b.Width*4+3)*b.Height)}
	for i := range rgba.Pixels {
		rgba.Pixels[i] = byte(i * 31)
	}
	large := fx.Frame{Format: fx.Gray8, Width: 31, Height: 29, Stride: 35, Pixels: make([]byte, 35*29)}
	for i := range large.Pixels {
		large.Pixels[i] = byte(i * 17)
	}
	rs = append(rs,
		f.Request{Operation: "inspect", Image: rgba, Coverage: b, Selection: true, Width: 4, Height: 3, Box: [4]int{-2, -3, 10, 11}},
		f.Request{Operation: "film-preview", Image: b, Width: 4, Height: 3, Box: [4]int{-2, -3, 10, 11}},
		f.Request{Operation: "overlay", Image: b, Width: 13, Height: 15},
		f.Request{Operation: "overlay", Image: b, Width: 13, Height: 15, Fill: true},
		f.Request{Operation: "thumbnail", Image: rgba, Value: 3},
		f.Request{Operation: "thumbnail", Image: large, Value: 3},
	)
	before := append([]byte{}, b.Pixels...)
	for _, r := range rs {
		t.Run(r.Operation, func(t *testing.T) {
			ctx := &counted{context.Background(), 100000}
			want, e := f.Render(ctx, r, fx.DefaultLimits())
			if e != nil {
				t.Fatal(e)
			}
			for n := 1; n <= 100000-ctx.n; n++ {
				got, e := f.Render(&counted{context.Background(), n}, r, fx.DefaultLimits())
				if !errors.Is(e, context.Canceled) || !reflect.DeepEqual(got, f.Result{}) {
					t.Fatal("cancellation", n, e)
				}
			}
			l := fx.DefaultLimits()
			l.MaxWorkingBytes = want.WorkingBytes - 1
			if allocations := testing.AllocsPerRun(3, func() {
				got, e := f.Render(context.Background(), r, l)
				if !errors.Is(e, fx.ErrBudget) || len(got.Image.Pixels) > 0 {
					panic("budget")
				}
			}); allocations != 0 {
				t.Fatal("budget allocated", allocations)
			}
			l.MaxWorkingBytes++
			got, e := f.Render(context.Background(), r, l)
			if e != nil || !reflect.DeepEqual(want, got) {
				t.Fatal("exact budget", e)
			}
			got.Image.Pixels[0] ^= 255
			if !reflect.DeepEqual(b.Pixels, before) {
				t.Fatal("input mutated")
			}
		})
	}
}
func TestInvalidSimulation(t *testing.T) {
	b := fx.Frame{Format: fx.Gray8, Width: 1, Height: 1, Stride: 1, Pixels: []byte{1}}
	for _, v := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		_, e := f.Render(context.Background(), f.Request{Operation: "dose", Films: []fx.Frame{b}, Durations: []float64{v}, Width: 1, Height: 1, Box: [4]int{0, 0, 1, 1}}, fx.DefaultLimits())
		if !errors.Is(e, fx.ErrInvalid) {
			t.Fatal(v, e)
		}
	}
}

func TestAnnotationAndMatThresholds(t *testing.T) {
	image := fx.Frame{Format: fx.Gray8, Width: 4, Height: 1, Stride: 5, Pixels: []byte{12, 43, 87, 129, 222}}
	coverage := fx.Frame{Format: fx.Gray8, Width: 4, Height: 1, Stride: 5, Pixels: []byte{0, 1, 254, 255, 222}}
	for _, tc := range []struct {
		op   string
		want []byte
	}{
		{"safe", []byte{0, 0, 0, 129}},
		{"clear", []byte{255, 43, 87, 129}},
	} {
		out, err := f.Render(context.Background(), f.Request{Operation: tc.op, Image: image, Coverage: coverage}, fx.DefaultLimits())
		if err != nil || !reflect.DeepEqual(out.Image.Pixels, tc.want) {
			t.Fatal(tc.op, out.Image.Pixels, err)
		}
	}
}

func TestPresentationAdmissionAndMalformedInput(t *testing.T) {
	b := fx.Frame{Format: fx.RGBA8, Width: 7, Height: 9, Stride: 28, Pixels: make([]byte, 252)}
	for _, r := range []f.Request{
		{Operation: "inspect", Image: b, Selection: true, Width: 3, Height: 4, Box: [4]int{0, 0, 2, 2}},
		{Operation: "inspect", Image: b, Width: 3, Height: 4, Box: [4]int{0, 0, 0, 2}},
		{Operation: "film-preview", Image: b, Width: 3, Height: 4, Box: [4]int{0, 0, 2, 2}},
		{Operation: "overlay", Image: b, Width: 3, Height: 4},
		{Operation: "thumbnail", Image: b, Value: 0},
		{Operation: "thumbnail", Image: b, Value: 32769},
	} {
		out, e := f.Render(context.Background(), r, fx.DefaultLimits())
		if e == nil || !reflect.DeepEqual(out, f.Result{}) {
			t.Fatal(r.Operation, "malformed result", e)
		}
	}
	r := f.Request{Operation: "inspect", Image: b, Width: 30000, Height: 30000, Box: [4]int{0, 0, 2, 2}}
	l := fx.DefaultLimits()
	l.MaxWorkingBytes = 1024
	if n := testing.AllocsPerRun(3, func() {
		out, e := f.Render(context.Background(), r, l)
		if !errors.Is(e, fx.ErrBudget) || len(out.Image.Pixels) > 0 || out.WorkingBytes != 0 {
			panic("admission")
		}
	}); n != 0 {
		t.Fatal("allocated before admission", n)
	}
	// Entirely outside detail crops are transparent/zero, including RGBA alpha.
	r = f.Request{Operation: "inspect", Image: b, Width: 3, Height: 4, Box: [4]int{20, 20, 23, 24}}
	out, e := f.Render(context.Background(), r, fx.DefaultLimits())
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range out.Detail.Pixels {
		if v != 0 {
			t.Fatal("outside detail crop")
		}
	}
}
