package composition_test

import (
	"bytes"
	"context"
	"errors"
	fx "github.com/goliatone/go-imagefx"
	c "github.com/goliatone/go-imagefx/composition"
	g "github.com/goliatone/go-imagefx/geometry"
	"reflect"
	"sync"
	"testing"
	"time"
)

func rgba(w, h uint32) fx.Frame {
	b := fx.Frame{Format: fx.RGBA8, Width: w, Height: h, Stride: w * 4, Pixels: make([]byte, w*h*4)}
	for i := range b.Pixels {
		b.Pixels[i] = byte(i*37 + i/7)
	}
	return b
}
func gray(w, h uint32) fx.Frame {
	b := fx.Frame{Format: fx.Gray8, Width: w, Height: h, Stride: w, Pixels: make([]byte, w*h)}
	for i := range b.Pixels {
		b.Pixels[i] = byte(i*37 + i/7)
	}
	return b
}
func layer(b fx.Frame) c.Input {
	return c.Input{Image: b, Placement: c.Placement{X: 5.5, Y: 6.7, Width: 7, Height: 9, Rotation: 17}, Fit: "crop", Tones: []c.Tone{{Gamma: .7, Contrast: 1.3}}, Invert: true, Mask: c.Mask{Shape: "ellipse", Placement: c.Placement{X: 5.5, Y: 6.7, Width: 7, Height: 9, Rotation: -13}, Feather: .3, Expand: 1, Strokes: []c.Stroke{{Diameter: 3, Softness: .7, Points: [][2]float64{{2, 3}, {6, 7}}}}}, EdgeFade: .5}
}
func requests() []c.Request {
	a, b := rgba(9, 11), gray(9, 11)
	in := layer(a)
	out := []c.Request{
		{Operation: "rotate", Image: a, Rotation: 17, Expand: true, Filter: g.Bicubic},
		{Operation: "rotate", Image: a, Rotation: 90, Expand: true, Filter: g.Bicubic},
		{Operation: "place", Image: a, Width: 13, Height: 15, Placement: c.Placement{X: 5, Y: 6, Width: 9, Height: 11}},
		{Operation: "tone", Image: b, Tone: c.Tone{Gamma: .7, Contrast: 1.3}},
		{Operation: "mask", Width: 13, Height: 15, Mask: in.Mask},
		{Operation: "mask", Width: 13, Height: 15, Mask: c.Mask{Shape: "image", Image: b, Placement: in.Placement}},
		{Operation: "protection", Width: 13, Height: 15, Border: c.Border{Left: 1.1, Right: 2.3, Top: 2, Bottom: 1, Fade: 2.5}},
		{Operation: "morphology", Image: b, Radius: 4, Dilate: true},
		{Operation: "blur", Image: b, Radius: 2.7},
		{Operation: "alpha", Image: a, Other: a},
		{Operation: "layer", Width: 13, Height: 15, Layer: in, RetainOriginal: true},
		{Operation: "page", Width: 13, Height: 15, Layers: []c.Input{in, in}, RetainOriginal: true, Border: c.Border{Left: 1.2, Fade: 3}},
	}
	effected := in
	effected.Effects = []fx.Operation{{ID: fx.Levels, Version: 1, Parameters: []float64{7, 1.2, 240}}, {ID: fx.Posterize, Version: 1, Parameters: []float64{4}}, {ID: fx.Solarize, Version: 1, Parameters: []float64{.3, 113}}}
	effected.EffectContext = fx.Context{DPI: 80, WidthMM: 7, HeightMM: 9}
	out = append(out, c.Request{Operation: "layer", Width: 13, Height: 15, Layer: effected})
	gray := gray(13, 15)
	original := rgba(13, 15)
	part := c.Part{Layer: c.Layer{Values: gray, Coverage: gray, Original: original}, Clip: gray}
	out = append(out, c.Request{Operation: "assemble", Width: 13, Height: 15, Parts: []c.Part{part, part}, RetainOriginal: true, Border: c.Border{Left: 1.2, Fade: 3}, Labels: gray, PageClip: gray, CoverageClip: gray})
	out = append(out,
		c.Request{Operation: "paint", Width: 9, Height: 11, Image: b, Marks: []c.Mark{
			{Kind: "rectangle", Coordinates: [4]float64{-1, 1, 5, 4}, Ink: 129},
			{Kind: "ellipse", Coordinates: [4]float64{0, 0, 7, 8}, Ink: 25},
			{Kind: "line", Coordinates: [4]float64{-2, 0, 9, 11}, Width: 3, Ink: 3},
			{Kind: "polygon", Points: [][2]int{{1, 1}, {8, 2}, {4, 9}}, Ink: 255},
			{Kind: "box", Coordinates: [4]float64{1, 2, 5, 6}, Ink: 15},
			{Kind: "stencil", Image: b, Coordinates: [4]float64{-3, 1}, Ink: 127},
			{Kind: "paste", Image: b, Coordinates: [4]float64{4, -2}},
		}},
		c.Request{Operation: "quarter", Image: b},
		c.Request{Operation: "ink", Image: fx.Frame{Format: fx.Gray8, Width: 9, Height: 11, Stride: 9, Pixels: make([]byte, 99)}, Ink: &c.InkSettings{EdgeRadius: 1, FillRadius: 1, Step: 4, LineWidth: 2, Crosshatch: true, Mirror: true}},
	)
	return out

}

type counted struct {
	context.Context
	remaining int
}

func (x *counted) Err() error {
	x.remaining--
	if x.remaining <= 0 {
		return context.Canceled
	}
	return nil
}
func TestEveryCancellationCheckpointAndBudget(t *testing.T) {
	for _, r := range requests() {
		t.Run(r.Operation, func(t *testing.T) {
			original := append([]byte{}, r.Image.Pixels...)
			ctx := &counted{context.Background(), 1 << 26}
			want, e := c.Render(ctx, r, fx.DefaultLimits())
			if e != nil {
				t.Fatal(e)
			}
			count := (1 << 26) - ctx.remaining
			for n := 1; n <= count; n++ {
				got, e := c.Render(&counted{context.Background(), n}, r, fx.DefaultLimits())
				if !errors.Is(e, context.Canceled) || !reflect.DeepEqual(got, c.Result{}) {
					t.Fatalf("checkpoint %d/%d: %v; leaked result", n, count, e)
				}
			}
			l := fx.DefaultLimits()
			l.MaxWorkingBytes = want.WorkingBytes - 1
			got, e := c.Render(context.Background(), r, l)
			if !errors.Is(e, fx.ErrBudget) || !reflect.DeepEqual(got, c.Result{}) {
				t.Fatal("working budget failure published output", e)
			}
			l.MaxWorkingBytes = want.WorkingBytes
			got, e = c.Render(context.Background(), r, l)
			if e != nil || !reflect.DeepEqual(got, want) {
				t.Fatal("exact budget or recovery failed", e)
			}
			if !bytes.Equal(original, r.Image.Pixels) {
				t.Fatal("input changed")
			}
		})
	}
}
func TestInvalidInputsAndOverlap(t *testing.T) {
	rs := requests()
	r := rs[11]
	r.RejectOverlap = true
	if _, e := c.Render(context.Background(), r, fx.DefaultLimits()); !errors.Is(e, c.ErrOverlap) {
		t.Fatal("overlap not rejected", e)
	}
	r = rs[11]
	r.Layers = append([]c.Input{}, r.Layers...)
	r.Layers[1].Tones = []c.Tone{{Gamma: 0, Contrast: 1}}
	if out, e := c.Render(context.Background(), r, fx.DefaultLimits()); !errors.Is(e, fx.ErrInvalid) || !reflect.DeepEqual(out, c.Result{}) {
		t.Fatal("late invalid layer", e)
	}
	r = c.Request{Operation: "alpha", Image: rgba(3, 4), Other: rgba(4, 3)}
	if _, e := c.Render(context.Background(), r, fx.DefaultLimits()); !errors.Is(e, fx.ErrInvalid) {
		t.Fatal("shape mismatch", e)
	}
	r = c.Request{Operation: "protection", Width: 30000, Height: 30000}
	if _, e := c.Render(context.Background(), r, fx.DefaultLimits()); !errors.Is(e, fx.ErrBudget) {
		t.Fatal("oversize", e)
	}
}
func TestAdmissionBeforeAllocation(t *testing.T) {
	r := c.Request{Operation: "protection", Width: 4000, Height: 4000}
	l := fx.DefaultLimits()
	l.MaxWorkingBytes = 1
	if n := testing.AllocsPerRun(10, func() {
		out, e := c.Render(context.Background(), r, l)
		if !errors.Is(e, fx.ErrBudget) || out.WorkingBytes != 0 || len(out.Image.Pixels) != 0 {
			panic("budget")
		}
	}); n != 0 {
		t.Fatalf("admission allocated %v", n)
	}
}
func TestConcurrentOwnedOutputs(t *testing.T) {
	r := requests()[11]
	before := bytes.Clone(r.Layers[0].Image.Pixels)
	want, e := c.Render(context.Background(), r, fx.DefaultLimits())
	if e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	for n := 0; n < 12; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, e := c.Render(context.Background(), r, fx.DefaultLimits())
			if e != nil || !reflect.DeepEqual(want, got) {
				t.Error("concurrent output", e)
				return
			}
			got.Page.Values.Pixels[0] ^= 255
			got.Page.Original.Pixels[0] ^= 255
		}()
	}
	wg.Wait()
	if !bytes.Equal(before, r.Layers[0].Image.Pixels) {
		t.Fatal("aliased input")
	}
}

type gated struct {
	context.Context
	left    int
	entered chan struct{}
}

func (g *gated) Err() error {
	g.left--
	if g.left == 0 {
		close(g.entered)
		<-g.Done()
	}
	return g.Context.Err()
}
func TestInFlightCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	gate := &gated{ctx, 100, make(chan struct{})}
	done := make(chan error, 1)
	r := requests()[11]
	go func() {
		out, e := c.Render(gate, r, fx.DefaultLimits())
		if !reflect.DeepEqual(out, c.Result{}) {
			done <- errors.New("partial output")
		} else {
			done <- e
		}
	}()
	select {
	case <-gate.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("no checkpoint")
	}
	cancel()
	select {
	case e := <-done:
		if !errors.Is(e, context.Canceled) {
			t.Fatal(e)
		}
	case <-time.After(time.Second):
		t.Fatal("cancellation timeout")
	}
}

func TestPaddedInputs(t *testing.T) {
	pad := func(b fx.Frame) fx.Frame {
		if len(b.Pixels) == 0 {
			return b
		}
		out := b
		out.Stride += 7
		out.Pixels = bytes.Repeat([]byte{0xed}, int(out.Stride*out.Height))
		for y := uint32(0); y < b.Height; y++ {
			copy(out.Pixels[y*out.Stride:][:b.Stride], b.Pixels[y*b.Stride:][:b.Stride])
		}
		return out
	}
	for _, r := range requests() {
		t.Run(r.Operation, func(t *testing.T) {
			want, err := c.Render(context.Background(), r, fx.DefaultLimits())
			if err != nil {
				t.Fatal(err)
			}
			r.Image, r.Other, r.Mask.Image = pad(r.Image), pad(r.Other), pad(r.Mask.Image)
			r.Layer.Image, r.Layer.Mask.Image = pad(r.Layer.Image), pad(r.Layer.Mask.Image)
			r.Base.Values, r.Base.Coverage, r.Base.Support, r.Base.Original = pad(r.Base.Values), pad(r.Base.Coverage), pad(r.Base.Support), pad(r.Base.Original)
			for i := range r.Marks {
				r.Marks[i].Image = pad(r.Marks[i].Image)
			}
			r.Labels, r.PageClip, r.CoverageClip = pad(r.Labels), pad(r.PageClip), pad(r.CoverageClip)
			for n := range r.Parts {
				r.Parts[n].Layer.Values = pad(r.Parts[n].Layer.Values)
				r.Parts[n].Layer.Coverage = pad(r.Parts[n].Layer.Coverage)
				r.Parts[n].Layer.Original = pad(r.Parts[n].Layer.Original)
				r.Parts[n].Clip = pad(r.Parts[n].Clip)
			}
			for n := range r.Layers {
				r.Layers[n].Image = pad(r.Layers[n].Image)
				r.Layers[n].Mask.Image = pad(r.Layers[n].Mask.Image)
			}
			got, err := c.Render(context.Background(), r, fx.DefaultLimits())
			if err != nil {
				t.Fatal(err)
			}
			// Padding is charged as input storage; pixel results remain identical.
			got.WorkingBytes, want.WorkingBytes = 0, 0
			if !reflect.DeepEqual(got, want) {
				t.Fatal("padding affected output")
			}
		})
	}
}

func TestAssemblyOverlapAndInvalidLateEffect(t *testing.T) {
	r := requests()[13]
	r.RejectOverlap = true
	if out, e := c.Render(context.Background(), r, fx.DefaultLimits()); !errors.Is(e, c.ErrOverlap) || !reflect.DeepEqual(out, c.Result{}) {
		t.Fatal("overlap", e)
	}
	r = requests()[12]
	r.Layer.Effects = append(r.Layer.Effects, fx.Operation{ID: 999, Version: 1})
	if out, e := c.Render(context.Background(), r, fx.DefaultLimits()); e == nil || !reflect.DeepEqual(out, c.Result{}) {
		t.Fatal("invalid late effect", e)
	}
}

func TestIncrementalAssemblyMatchesBatch(t *testing.T) {
	r := requests()[13]
	want, e := c.Render(context.Background(), r, fx.DefaultLimits())
	if e != nil {
		t.Fatal(e)
	}
	base := c.Page{}
	for _, part := range r.Parts {
		step := c.Request{Operation: "assemble", Width: r.Width, Height: r.Height, RetainOriginal: true, Base: base, Parts: []c.Part{part}}
		out, e := c.Render(context.Background(), step, fx.DefaultLimits())
		if e != nil {
			t.Fatal(e)
		}
		base = out.Page
	}
	r.Parts = nil
	r.Base = base
	got, e := c.Render(context.Background(), r, fx.DefaultLimits())
	if e != nil || !reflect.DeepEqual(got.Page, want.Page) {
		t.Fatal("incremental page", e)
	}
	r.Base.Values = fx.Frame{}
	if out, e := c.Render(context.Background(), r, fx.DefaultLimits()); !errors.Is(e, fx.ErrInvalid) || !reflect.DeepEqual(out, c.Result{}) {
		t.Fatal("orphan base planes", e)
	}
}

func TestDecorationLateValidationAndInkBudgets(t *testing.T) {
	r := requests()[14]
	r.Marks = []c.Mark{{Kind: "polygon", Points: [][2]int{{-int(^uint(0)>>1) - 1, 0}, {1, 1}, {2, 2}}}}
	if out, e := c.Render(context.Background(), r, fx.DefaultLimits()); !errors.Is(e, fx.ErrInvalid) || !reflect.DeepEqual(out, c.Result{}) {
		t.Fatal("overflowing polygon point", e)
	}
	r = requests()[14]
	r.Marks = append(r.Marks, c.Mark{Kind: "unknown"})
	if out, e := c.Render(context.Background(), r, fx.DefaultLimits()); !errors.Is(e, fx.ErrInvalid) || !reflect.DeepEqual(out, c.Result{}) {
		t.Fatal("late mark", e)
	}
	r = requests()[16]
	r.Ink.EdgeRadius = 32768
	want, e := c.Render(context.Background(), r, fx.DefaultLimits())
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range want.Detail.Pixels {
		if v != 0 {
			t.Fatal("large erosion must empty")
		}
	}
	r.Ink.Step = 0
	if out, e := c.Render(context.Background(), r, fx.DefaultLimits()); !errors.Is(e, fx.ErrInvalid) || !reflect.DeepEqual(out, c.Result{}) {
		t.Fatal("invalid ink geometry", e)
	}
	r = c.Request{Operation: "paint", Width: 1000, Height: 1000, Marks: []c.Mark{{Kind: "box", Coordinates: [4]float64{0, 0, 1000, 1000}, Ink: 255}}}
	limits := fx.DefaultLimits()
	limits.MaxWorkingBytes = 1
	if n := testing.AllocsPerRun(3, func() {
		out, e := c.Render(context.Background(), r, limits)
		if !errors.Is(e, fx.ErrBudget) || out.WorkingBytes != 0 || len(out.Image.Pixels) != 0 {
			panic("budget")
		}
	}); n != 0 {
		t.Fatal("paint admission allocated", n)
	}
}
