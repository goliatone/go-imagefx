package preview_test

import (
	"context"
	"encoding/json"
	c "github.com/goliatone/go-imagefx/composition"
	f "github.com/goliatone/go-imagefx/finishing"
	g "github.com/goliatone/go-imagefx/glyph"
	p "github.com/goliatone/go-imagefx/preview"
	"os"
	"testing"
)

func TestGlyphWire(t *testing.T) {
	font, e := os.ReadFile("../glyph/testdata/aileron-regular.ttf")
	if e != nil {
		t.Fatal(e)
	}
	r := p.Request{Version: 1, Glyph: &g.Request{Font: font, Text: "AV j", Size: 12.5, Mode: 2, X: .25}}
	input, e := p.Encode(r)
	if e != nil {
		t.Fatal(e)
	}
	raw := p.Process(context.Background(), input)
	v, e := p.Validate(raw, r, p.Identity(input))
	if e != nil {
		t.Fatal(e)
	}
	for _, mutate := range []func(*p.Response){func(v *p.Response) { v.Glyph.Pixels = v.Glyph.Pixels[:1] }, func(v *p.Response) { v.Glyph.WorkingBytes = 0 }, func(v *p.Response) { v.Composition.WorkingBytes = 1 }, func(v *p.Response) { v.Finishing.WorkingBytes = 1 }, func(v *p.Response) { v.Identity = "wrong" }} {
		out := v
		mutate(&out)
		b, _ := json.Marshal(out)
		if _, e = p.Validate(b, r, p.Identity(input)); e == nil {
			t.Fatal("malformed response accepted")
		}
	}
	for _, q := range []p.Request{{Version: 1}, {Version: 1, Glyph: r.Glyph, Composition: &c.Request{}}, {Version: 1, Glyph: r.Glyph, Finishing: &f.Request{}}} {
		if _, e = p.Encode(q); e == nil {
			t.Fatal("invalid union encoded")
		}
		if _, e = p.Execute(context.Background(), q); e == nil {
			t.Fatal("invalid union executed")
		}
	}
}
