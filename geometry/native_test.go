//go:build cgo

package geometry_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"testing"

	imagefx "github.com/goliatone/go-imagefx"
	g "github.com/goliatone/go-imagefx/geometry"
	native "github.com/goliatone/go-imagefx/raster"
)

func TestNativeParity(t *testing.T) {
	rng := rand.New(rand.NewSource(19023))
	ctx := context.Background()
	type exported struct {
		Name    string
		Frame   imagefx.Frame
		Request g.Request
		Pixels  []byte
	}
	var vectors []exported
	target := os.Getenv("GEOMETRY_PARITY_VECTORS")
	for n := 0; n < 160; n++ {
		w, h, ow, oh := 1+rng.Intn(60), 1+rng.Intn(70), 1+rng.Intn(90), 1+rng.Intn(80)
		channels := 1
		if n%2 == 0 {
			channels = 4
		}
		pixels := make([]byte, w*h*channels)
		rng.Read(pixels)
		if channels == 4 && n%6 == 0 {
			for i := 3; i < len(pixels); i += 4 {
				pixels[i] = 255
			}
		}
		if n%7 == 0 {
			ow = w
		}
		if n%11 == 0 {
			oh = h
		}
		b := native.Buffer{Width: w, Height: h, Channels: channels, Pixels: pixels}
		f := imagefx.Gray8
		if channels == 4 {
			f = imagefx.RGBA8
		}
		input := imagefx.Frame{Format: f, Width: uint32(w), Height: uint32(h), Stride: uint32(w * channels), Pixels: pixels}
		check := func(name string, r g.Request, want native.Buffer, e error) {
			t.Helper()
			if e != nil {
				t.Fatal(e)
			}
			if target != "" {
				vectors = append(vectors, exported{fmt.Sprintf("%s-%d", name, n), input, r, want.Pixels})
			}
			got, e := g.Render(ctx, input, r, imagefx.DefaultLimits())
			if e != nil {
				t.Fatal(e)
			}
			if got.Width != uint32(want.Width) || got.Height != uint32(want.Height) || got.Stride != uint32(want.Width*want.Channels) || len(got.Pixels) != len(want.Pixels) {
				t.Fatalf("%s: output shape mismatch", name)
			}
			if !bytes.Equal(got.Pixels, want.Pixels) {
				for i, p := range got.Pixels {
					if p != want.Pixels[i] {
						t.Fatalf("%s n=%d %dx%d -> %dx%d ch=%d byte=%d got=%d want=%d request=%+v", name, n, w, h, ow, oh, channels, i, p, want.Pixels[i], r)
					}
				}
			}
		}
		for filter := g.Nearest; filter <= g.Hamming; filter++ {
			r := g.Request{Width: uint32(ow), Height: uint32(oh), Filter: filter}
			want, e := native.Resize(ctx, b, ow, oh, native.Filter(filter))
			check("resize", r, want, e)
			if filter != g.Nearest {
				r.Operation = g.ResizeBoxOp
				r.Box = [4]float64{float64(w) * .123, float64(h) * .073, float64(w) * .937, float64(h) * .871}
				want, e = native.ResizeBox(ctx, b, ow, oh, r.Box, native.Filter(filter))
				check("box", r, want, e)
			}
		}
		angle := float64(n) * .173
		c, s := math.Cos(angle), math.Sin(angle)
		matrices := [][6]float64{{c, s, -2.7, -s, c, 8.9}, {.73, 0, -.7, 0, 1.31, 3.2}, {1, 0, 0, 0, 1, 0}, {1, 1, 40000, 0, 1, -50000}}
		for i, m := range matrices {
			for _, filter := range []g.Filter{g.Nearest, g.Bilinear, g.Bicubic} {
				r := g.Request{Operation: g.AffineOp, Width: uint32(ow), Height: uint32(oh), Filter: filter, Matrix: m}
				want, e := native.Affine(ctx, b, ow, oh, m, native.Filter(filter))
				check(fmt.Sprintf("affine-%d", i), r, want, e)
			}
		}
	}
	if target != "" {
		raw, e := json.Marshal(vectors)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(target, raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
