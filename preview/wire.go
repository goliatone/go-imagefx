// Package preview defines the bounded, versioned portable preview wire contract.
package preview

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	fx "github.com/goliatone/go-imagefx"
	c "github.com/goliatone/go-imagefx/composition"
	f "github.com/goliatone/go-imagefx/finishing"
	g "github.com/goliatone/go-imagefx/glyph"
	"io"
	"reflect"
)

const MaxWire = 8 << 20
const MaxWorking = 64 << 20
const ABI = "imagefx-preview-v1"

type Request struct {
	Version     int
	Composition *c.Request `json:",omitempty"`
	Finishing   *f.Request `json:",omitempty"`
	Glyph       *g.Request `json:",omitempty"`
}
type Response struct {
	Version     int
	Identity    string
	Composition c.Result
	Finishing   f.Result
	Glyph       g.Result
	Error       string `json:",omitempty"`
}

func oneKind(r Request) bool {
	n := 0
	if r.Composition != nil {
		n++
	}
	if r.Finishing != nil {
		n++
	}
	if r.Glyph != nil {
		n++
	}
	return n == 1
}

func Limits() fx.Limits        { l := fx.DefaultLimits(); l.MaxWorkingBytes = MaxWorking; return l }
func Identity(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func Decode(b []byte) (Request, error) {
	var r Request
	if len(b) > MaxWire {
		return r, fx.ErrBudget
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e := d.Decode(&r); e != nil {
		return Request{}, fx.ErrInvalid
	}
	if e := d.Decode(new(any)); e != io.EOF {
		return Request{}, fx.ErrInvalid
	}
	if r.Version != 1 || !oneKind(r) {
		return Request{}, fx.ErrInvalid
	}
	return r, nil
}

// Encode bounds raster bytes before JSON expansion. Metadata is separately capped
// and all invocation fields are validated by the portable renderer.
func Encode(r Request) ([]byte, error) {
	n := uint64(0)
	if r.Glyph != nil {
		n += uint64(len(r.Glyph.Font) + len(r.Glyph.Text))
	}
	count := func(b fx.Frame) { n += uint64(len(b.Pixels) + len(b.Support)) }
	metadataOK := true
	layer := func(v c.Input, used bool) {
		count(v.Image)
		count(v.Mask.Image)
		count(v.Clip)
		if len(v.Effects) > 32 || len(v.Tones) > 32 || used && !v.ValidNegativeLUT() {
			metadataOK = false
			return
		}
		n += uint64(len(v.NegativeLUT))
		for _, op := range v.Effects {
			if len(op.Parameters) > fx.MaxParameters {
				metadataOK = false
				return
			}
			n += uint64(len(op.Parameters))*32 + 128
		}
	}
	if r.Finishing != nil {
		v := r.Finishing
		if len(v.Films) > 16 || len(v.Durations) > 16 || len(v.Tints) > 16 {
			return nil, fx.ErrInvalid
		}
		count(v.Image)
		count(v.Other)
		count(v.Coverage)
		count(v.Clip)
		for _, b := range v.Films {
			count(b)
		}
	}
	if r.Composition != nil {
		v := r.Composition
		if len(v.Marks) > 16384 {
			return nil, fx.ErrInvalid
		}
		for _, mark := range v.Marks {
			if len(mark.Points) > 4 {
				return nil, fx.ErrInvalid
			}
			count(mark.Image)
			n += 512
		}
		if len(v.Layers) > 32 || len(v.Parts) > 32 {
			return nil, fx.ErrInvalid
		}
		count(v.Image)
		count(v.Other)
		count(v.Mask.Image)
		for _, b := range []fx.Frame{v.Base.Values, v.Base.Coverage, v.Base.Support, v.Base.Original, v.Labels, v.PageClip, v.CoverageClip} {
			count(b)
		}
		for _, part := range v.Parts {
			count(part.Layer.Values)
			count(part.Layer.Coverage)
			count(part.Layer.Original)
			count(part.Clip)
		}
		layer(v.Layer, v.Operation == "layer")
		for _, a := range v.Layers {
			layer(a, v.Operation == "page")
		}
		for _, m := range append([]c.Mask{v.Mask, v.Layer.Mask}, masks(v.Layers)...) {
			if len(m.Strokes) > 1000 {
				return nil, fx.ErrInvalid
			}
			points := 0
			for _, s := range m.Strokes {
				points += len(s.Points)
			}
			if points > 10000 {
				return nil, fx.ErrBudget
			}
			n += uint64(points) * 128
		}
	}
	if !metadataOK {
		return nil, fx.ErrInvalid
	}
	if n > (MaxWire-65536)*3/4 {
		return nil, fx.ErrBudget
	}
	b, e := json.Marshal(r)
	if e != nil {
		return nil, e
	}
	if len(b) > MaxWire {
		return nil, fx.ErrBudget
	}
	if _, e = Decode(b); e != nil {
		return nil, e
	}
	return b, nil
}
func masks(v []c.Input) []c.Mask {
	out := make([]c.Mask, len(v))
	for i := range v {
		out[i] = v[i].Mask
	}
	return out
}
func Execute(ctx context.Context, r Request) (Response, error) {
	out := Response{Version: 1}
	if r.Version != 1 || !oneKind(r) {
		return Response{}, fx.ErrInvalid
	}
	var e error
	if r.Composition != nil {
		out.Composition, e = c.Render(ctx, *r.Composition, Limits())
	} else if r.Glyph != nil {
		out.Glyph, e = g.Render(ctx, *r.Glyph, Limits())
	} else {
		out.Finishing, e = f.Render(ctx, *r.Finishing, Limits())
	}
	if e != nil {
		return Response{}, e
	}
	return out, nil
}
func Process(ctx context.Context, b []byte) []byte {
	r, e := Decode(b)
	out := Response{}
	if e == nil {
		out, e = Execute(ctx, r)
	}
	if e != nil {
		out = Response{Version: 1, Error: e.Error()}
	}
	out.Identity = Identity(b)
	n := len(out.Glyph.Pixels)
	for _, b := range []fx.Frame{out.Finishing.Image, out.Finishing.Detail, out.Composition.Image, out.Composition.Detail, out.Composition.Layer.Values, out.Composition.Layer.Coverage, out.Composition.Layer.Original, out.Composition.Page.Values, out.Composition.Page.Coverage, out.Composition.Page.Support, out.Composition.Page.Original} {
		n += len(b.Pixels) + len(b.Support)
	}
	if n > (MaxWire-65536)*3/4 {
		out = Response{Version: 1, Identity: out.Identity, Error: fx.ErrBudget.Error()}
	}
	raw, e := json.Marshal(out)
	if e != nil || len(raw) > MaxWire {
		raw, _ = json.Marshal(Response{Version: 1, Identity: out.Identity, Error: fx.ErrBudget.Error()})
	}
	return raw
}
func Validate(b []byte, r Request, identity string) (Response, error) {
	if r.Version != 1 || !oneKind(r) {
		return Response{}, fx.ErrInvalid
	}
	var out Response
	if len(b) > MaxWire {
		return out, fx.ErrBudget
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e := d.Decode(&out); e != nil {
		return Response{}, fx.ErrInvalid
	}
	if e := d.Decode(new(any)); e != io.EOF || out.Version != 1 || out.Identity != identity {
		return Response{}, fx.ErrInvalid
	}
	if out.Error != "" {
		if out.Error == fx.ErrBudget.Error() {
			return Response{}, fx.ErrBudget
		}
		if r.Finishing != nil && r.Finishing.Operation == "occupy" && out.Error == f.ErrOverlap.Error() {
			return Response{}, f.ErrOverlap
		}
		return Response{}, fx.ErrInvalid
	}
	if r.Glyph != nil {
		if !reflect.DeepEqual(out.Composition, c.Result{}) || !reflect.DeepEqual(out.Finishing, f.Result{}) {
			return Response{}, fx.ErrInvalid
		}
		if e := g.ValidateResult(*r.Glyph, out.Glyph, Limits()); e != nil {
			return Response{}, e
		}
		return out, nil
	}
	if !reflect.DeepEqual(out.Glyph, g.Result{}) {
		return Response{}, fx.ErrInvalid
	}
	valid := func(b fx.Frame, w, h uint32, format fx.Format) bool {
		if w == 0 {
			return b.Width == 0 && b.Height == 0 && b.Stride == 0 && b.Format == 0 && len(b.Pixels) == 0 && len(b.Support) == 0 && b.SupportStride == 0
		}
		return b.Width == w && b.Height == h && b.Format == format && b.Stride == w*format.Channels() && len(b.Support) == 0 && b.SupportStride == 0 && b.Validate(Limits()) == nil
	}
	if r.Finishing != nil {
		p, e := f.PlanRequest(*r.Finishing, Limits())
		if e != nil || out.Finishing.WorkingBytes != p.WorkingBytes || !valid(out.Finishing.Image, p.Image.Width, p.Image.Height, p.Image.Format) || !valid(out.Finishing.Detail, p.Detail.Width, p.Detail.Height, p.Detail.Format) {
			return Response{}, fx.ErrInvalid
		}
		if !reflect.DeepEqual(out.Composition, c.Result{}) {
			return Response{}, fx.ErrInvalid
		}
	}
	if r.Composition != nil {
		v := r.Composition
		ow, oh := uint32(0), uint32(0)
		if v.RetainOriginal {
			ow, oh = v.Width, v.Height
		}
		if out.Composition.WorkingBytes == 0 || out.Composition.WorkingBytes > MaxWorking || !reflect.DeepEqual(out.Finishing, f.Result{}) {
			return Response{}, fx.ErrInvalid
		}
		if v.Operation == "ink" {
			a := out.Composition
			if len(a.Counts) != 3 || a.Counts[0] > uint64(v.Image.Width)*uint64(v.Image.Height) || a.Counts[1] > a.Counts[0] || a.Counts[2] > a.Counts[1] || !valid(a.Image, v.Image.Width, v.Image.Height, fx.Gray8) || !valid(a.Detail, v.Image.Width, v.Image.Height, fx.Gray8) || !reflect.DeepEqual(a.Layer, c.Layer{}) || !reflect.DeepEqual(a.Page, c.Page{}) {
				return Response{}, fx.ErrInvalid
			}
			return out, nil
		}
		if !reflect.DeepEqual(out.Composition.Detail, fx.Frame{}) || len(out.Composition.Counts) > 0 {
			return Response{}, fx.ErrInvalid
		}
		switch v.Operation {
		case "layer":
			a := out.Composition.Layer
			if !valid(a.Values, v.Width, v.Height, fx.Gray8) || !valid(a.Coverage, v.Width, v.Height, fx.Gray8) || !valid(a.Original, ow, oh, fx.RGBA8) || !reflect.DeepEqual(out.Composition.Page, c.Page{}) || !reflect.DeepEqual(out.Composition.Image, fx.Frame{}) {
				return Response{}, fx.ErrInvalid
			}
		case "assemble", "page":
			a := out.Composition.Page
			if !valid(a.Values, v.Width, v.Height, fx.Gray8) || !valid(a.Coverage, v.Width, v.Height, fx.Gray8) || !valid(a.Support, v.Width, v.Height, fx.Gray8) || !valid(a.Original, ow, oh, fx.RGBA8) || !reflect.DeepEqual(out.Composition.Layer, c.Layer{}) || !reflect.DeepEqual(out.Composition.Image, fx.Frame{}) {
				return Response{}, fx.ErrInvalid
			}
		default:
			shape, err := c.PlanImage(*v, Limits())
			if err != nil {
				return Response{}, err
			}
			if !valid(out.Composition.Image, shape.Width, shape.Height, shape.Format) || !reflect.DeepEqual(out.Composition.Layer, c.Layer{}) || !reflect.DeepEqual(out.Composition.Page, c.Page{}) {
				return Response{}, fx.ErrInvalid
			}
		}
	}
	return out, nil
}
