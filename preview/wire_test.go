package preview_test

import (
	"context"
	"encoding/json"
	"errors"
	fx "github.com/goliatone/go-imagefx"
	c "github.com/goliatone/go-imagefx/composition"
	f "github.com/goliatone/go-imagefx/finishing"
	g "github.com/goliatone/go-imagefx/geometry"
	p "github.com/goliatone/go-imagefx/preview"
	"testing"
)

func TestWireRejectsMalformedAndStaleOutput(t *testing.T) {
	r := p.Request{Version: 1, Finishing: &f.Request{Operation: "finish", Image: fx.Frame{Format: fx.Gray8, Width: 2, Height: 1, Stride: 2, Pixels: []byte{0, 255}}}}
	b, e := p.Encode(r)
	if e != nil {
		t.Fatal(e)
	}
	raw := p.Process(context.Background(), b)
	out, e := p.Validate(raw, r, p.Identity(b))
	if e != nil {
		t.Fatal(e)
	}
	for _, mutate := range []func(*p.Response){func(v *p.Response) { v.Identity = "stale" }, func(v *p.Response) { v.Finishing.Image.Width++ }, func(v *p.Response) { v.Finishing.Image.Pixels = v.Finishing.Image.Pixels[:1] }, func(v *p.Response) { v.Finishing.Image.Support = []byte{1} }, func(v *p.Response) { v.Composition.Page.Coverage = v.Finishing.Image }} {
		var v p.Response
		json.Unmarshal(raw, &v)
		mutate(&v)
		bad, _ := json.Marshal(v)
		if _, e := p.Validate(bad, r, p.Identity(b)); !errors.Is(e, fx.ErrInvalid) {
			t.Fatal("malformed accepted", e)
		}
	}
	if _, e = p.Validate(raw, r, "wrong"); !errors.Is(e, fx.ErrInvalid) {
		t.Fatal("wrong identity", e)
	}
	out.Error = fx.ErrBudget.Error()
	out.Finishing = f.Result{}
	budget, _ := json.Marshal(out)
	if _, e = p.Validate(budget, r, p.Identity(b)); !errors.Is(e, fx.ErrBudget) {
		t.Fatal("budget fallback", e)
	}
	if _, e = p.Decode(append(b, []byte("{}")...)); !errors.Is(e, fx.ErrInvalid) {
		t.Fatal("trailing JSON", e)
	}
	r.Finishing.Image.Pixels = make([]byte, p.MaxWire)
	if _, e = p.Encode(r); !errors.Is(e, fx.ErrBudget) {
		t.Fatal("wire budget", e)
	}
}

func TestAssemblyResponseShapeAndUnusedPlanes(t *testing.T) {
	b := fx.Frame{Format: fx.Gray8, Width: 2, Height: 2, Stride: 2, Pixels: []byte{0, 64, 128, 255}}
	r := p.Request{Version: 1, Composition: &c.Request{Operation: "assemble", Width: 2, Height: 2, Parts: []c.Part{{Layer: c.Layer{Values: b, Coverage: b}}}}}
	input, e := p.Encode(r)
	if e != nil {
		t.Fatal(e)
	}
	raw := p.Process(context.Background(), input)
	if _, e = p.Validate(raw, r, p.Identity(input)); e != nil {
		t.Fatal(e)
	}
	for _, mutate := range []func(*p.Response){func(v *p.Response) { v.Composition.Page.Support.Pixels = nil }, func(v *p.Response) { v.Composition.Page.Coverage.Stride++ }, func(v *p.Response) { v.Composition.Layer.Values = b }, func(v *p.Response) { v.Composition.Page.Original = b }} {
		var v p.Response
		json.Unmarshal(raw, &v)
		mutate(&v)
		bad, _ := json.Marshal(v)
		if _, e = p.Validate(bad, r, p.Identity(input)); !errors.Is(e, fx.ErrInvalid) {
			t.Fatal("invalid assembly accepted", e)
		}
	}
	r.Composition.Layer.Effects = make([]fx.Operation, 33)
	if _, e = p.Encode(r); !errors.Is(e, fx.ErrInvalid) {
		t.Fatal("unbounded operation metadata", e)
	}
}

func TestRegionAndProtectionResponseValidation(t *testing.T) {
	b := fx.Frame{Format: fx.Gray8, Width: 2, Height: 1, Stride: 2, Pixels: []byte{1, 255}}
	for _, r := range []p.Request{
		{Version: 1, Finishing: &f.Request{Operation: "regions", Image: b, Coverage: b, RegionID: 2}},
		{Version: 1, Finishing: &f.Request{Operation: "prepare", Image: b, Coverage: b, Clip: b}},
		{Version: 1, Composition: &c.Request{Operation: "protection", Width: 2, Height: 1}},
	} {
		input, e := p.Encode(r)
		if e != nil {
			t.Fatal(e)
		}
		raw := p.Process(context.Background(), input)
		out, e := p.Validate(raw, r, p.Identity(input))
		if e != nil {
			t.Fatal(e)
		}
		if r.Finishing != nil {
			out.Finishing.Detail.Pixels = nil
		} else {
			out.Composition.Image.Stride++
		}
		bad, _ := json.Marshal(out)
		if _, e = p.Validate(bad, r, p.Identity(input)); !errors.Is(e, fx.ErrInvalid) {
			t.Fatal("malformed regions/protection", e)
		}
	}
	r := p.Request{Version: 1, Finishing: &f.Request{Operation: "occupy", Image: b, Coverage: b}}
	input, e := p.Encode(r)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = p.Validate(p.Process(context.Background(), input), r, p.Identity(input)); !errors.Is(e, f.ErrOverlap) {
		t.Fatal("overlap identity", e)
	}
}

func TestDecorationResponseAndMetadataBounds(t *testing.T) {
	b := fx.Frame{Format: fx.Gray8, Width: 9, Height: 11, Stride: 9, Pixels: make([]byte, 99)}
	for _, request := range []c.Request{
		{Operation: "paint", Width: 9, Height: 11, Image: b, Marks: []c.Mark{{Kind: "box", Coordinates: [4]float64{1, 1, 5, 5}, Ink: 255}}},
		{Operation: "quarter", Image: b},
		{Operation: "ink", Image: b, Ink: &c.InkSettings{EdgeRadius: 1, FillRadius: 1, Step: 4, LineWidth: 1}},
	} {
		r := p.Request{Version: 1, Composition: &request}
		input, e := p.Encode(r)
		if e != nil {
			t.Fatal(e)
		}
		raw := p.Process(context.Background(), input)
		out, e := p.Validate(raw, r, p.Identity(input))
		if e != nil {
			t.Fatal(request.Operation, e)
		}
		if request.Operation == "ink" {
			out.Composition.Counts[2] = 1000
		} else {
			out.Composition.Detail = b
		}
		bad, _ := json.Marshal(out)
		if _, e = p.Validate(bad, r, p.Identity(input)); !errors.Is(e, fx.ErrInvalid) {
			t.Fatal("malformed decoration", e)
		}
	}
	r := p.Request{Version: 1, Composition: &c.Request{Operation: "paint", Width: 9, Height: 11, Marks: make([]c.Mark, 16385)}}
	if _, e := p.Encode(r); !errors.Is(e, fx.ErrInvalid) {
		t.Fatal("unbounded marks", e)
	}
}

func TestPresentationResponseValidation(t *testing.T) {
	rgba := fx.Frame{Format: fx.RGBA8, Width: 7, Height: 9, Stride: 28, Pixels: make([]byte, 252)}
	gray := fx.Frame{Format: fx.Gray8, Width: 7, Height: 9, Stride: 7, Pixels: make([]byte, 63)}
	for _, request := range []f.Request{
		{Operation: "inspect", Image: rgba, Coverage: gray, Selection: true, Width: 3, Height: 4, Box: [4]int{-2, -1, 6, 7}},
		{Operation: "film-preview", Image: gray, Width: 3, Height: 4, Box: [4]int{-2, -1, 6, 7}},
		{Operation: "overlay", Image: gray, Width: 3, Height: 4, Fill: true},
		{Operation: "thumbnail", Image: rgba, Value: 3},
	} {
		r := p.Request{Version: 1, Finishing: &request}
		input, e := p.Encode(r)
		if e != nil {
			t.Fatal(e)
		}
		raw := p.Process(context.Background(), input)
		out, e := p.Validate(raw, r, p.Identity(input))
		if e != nil {
			t.Fatal(request.Operation, e)
		}
		for _, change := range []func(*p.Response){
			func(v *p.Response) { v.Finishing.Image.Width++ },
			func(v *p.Response) { v.Finishing.Image.Stride++ },
			func(v *p.Response) { v.Finishing.WorkingBytes-- },
			func(v *p.Response) { v.Finishing.Detail = gray },
		} {
			bad := out
			change(&bad)
			b, _ := json.Marshal(bad)
			if _, e = p.Validate(b, r, p.Identity(input)); !errors.Is(e, fx.ErrInvalid) {
				t.Fatal(request.Operation, "malformed response", e)
			}
		}
	}
}

func TestCompositionPrimitiveWireRoundTrip(t *testing.T) {
	gray := fx.Frame{Format: fx.Gray8, Width: 3, Height: 2, Stride: 3, Pixels: []byte{42, 64, 80, 128, 192, 255}}
	rgba := fx.Frame{Format: fx.RGBA8, Width: 3, Height: 2, Stride: 12, Pixels: make([]byte, 24)}
	for _, req := range []c.Request{
		{Operation: "tone", Image: gray, Tone: c.Tone{Contrast: 1, Gamma: 1}},
		{Operation: "rotate", Image: rgba, Rotation: 37, Expand: true, Filter: g.Bicubic},
		{Operation: "rotate", Image: gray, Rotation: -90, Expand: true},
		{Operation: "rotate", Image: gray, Rotation: 90},
		{Operation: "place", Image: rgba, Width: 4, Height: 5, Placement: c.Placement{X: 2, Y: 2, Width: 3, Height: 2}},
		{Operation: "mask", Width: 3, Height: 4, Mask: c.Mask{Shape: "all"}},
		{Operation: "gray", Image: rgba},
		{Operation: "multiply", Image: gray, Other: gray},
		{Operation: "support", Image: gray},
		{Operation: "alpha", Image: rgba, Other: rgba},
		{Operation: "blur", Image: gray, Radius: 1},
		{Operation: "morphology", Image: gray, Radius: 1},
	} {
		t.Run(req.Operation, func(t *testing.T) {
			r := p.Request{Version: 1, Composition: &req}
			input, err := p.Encode(r)
			if err != nil {
				t.Fatal(err)
			}
			identity := p.Identity(input)
			out, err := p.Validate(p.Process(context.Background(), input), r, identity)
			if err != nil {
				t.Fatal(err)
			}
			out.Composition.Image.Height++
			bad, err := json.Marshal(out)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = p.Validate(bad, r, identity); !errors.Is(err, fx.ErrInvalid) {
				t.Fatalf("changed output height returned %v", err)
			}
		})
	}
}

func TestCompositionNegativeLUTWirePreflight(t *testing.T) {
	for _, req := range []c.Request{
		{Operation: "layer", Layer: c.Input{Invert: true, NegativeLUT: make([]byte, 257)}},
		{Operation: "page", Layers: []c.Input{{NegativeLUT: make([]byte, 256)}}},
	} {
		if _, err := p.Encode(p.Request{Version: 1, Composition: &req}); !errors.Is(err, fx.ErrInvalid) {
			t.Fatalf("%s: invalid table returned %v", req.Operation, err)
		}
	}
	// A valid table counts toward the conservative pre-marshal budget.
	pixels := make([]byte, (p.MaxWire-65536)*3/4-128)
	req := c.Request{Operation: "layer", Layer: c.Input{Invert: true, Image: fx.Frame{Format: fx.RGBA8, Width: 1, Height: 1, Stride: uint32(len(pixels)), Pixels: pixels}}}
	r := p.Request{Version: 1, Composition: &req}
	if _, err := p.Encode(r); err != nil {
		t.Fatal(err)
	}
	req.Layer.NegativeLUT = make([]byte, 256)
	if _, err := p.Encode(r); !errors.Is(err, fx.ErrBudget) {
		t.Fatalf("table near wire budget returned %v", err)
	}
	// Protection ignores layer settings. Their serialized bytes still count.
	normal := c.Request{Operation: "protection", Width: 1, Height: 1, Layer: c.Input{NegativeLUT: make([]byte, 256)}}
	unused := p.Request{Version: 1, Composition: &normal}
	input, err := p.Encode(unused)
	if err != nil {
		t.Fatal(err)
	}
	out, err := p.Validate(p.Process(context.Background(), input), unused, p.Identity(input))
	if err != nil || len(out.Composition.Image.Pixels) != 1 || out.Composition.Image.Pixels[0] != 255 {
		t.Fatalf("protection round trip: %+v, %v", out.Composition.Image, err)
	}
	normal.Layer.Image.Pixels = pixels
	if _, err = p.Encode(unused); !errors.Is(err, fx.ErrBudget) {
		t.Fatalf("unused table near wire budget returned %v", err)
	}
}

func TestPrimitivePlanningSharesRendererAdmission(t *testing.T) {
	gray := fx.Frame{Format: fx.Gray8, Width: 1, Height: 1, Stride: 1, Pixels: []byte{42}}
	transmission := gray
	transmission.Format = fx.Transmission8
	for _, req := range []c.Request{
		{Operation: "rotate", Image: transmission},
		{Operation: "place", Image: gray, Width: 32769, Height: 1, Placement: c.Placement{Width: 1, Height: 1}},
		{Operation: "rotate", Image: gray, Filter: g.Lanczos},
		{Operation: "tone", Image: gray, Tone: c.Tone{Contrast: 1, Gamma: 0}},
	} {
		if _, err := c.PlanImage(req, p.Limits()); !errors.Is(err, fx.ErrInvalid) {
			t.Errorf("%s plan: %v", req.Operation, err)
		}
		if _, err := c.Render(context.Background(), req, p.Limits()); !errors.Is(err, fx.ErrInvalid) {
			t.Errorf("%s render: %v", req.Operation, err)
		}
	}
}
