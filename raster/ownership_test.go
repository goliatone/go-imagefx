package raster_test

import (
	"bytes"
	"context"
	"errors"
	r "github.com/goliatone/go-imagefx/raster"
	"math"
	"testing"
)

func TestOwnedRasterOperationsAndCancellation(t *testing.T) {
	b := r.Buffer{Width: 2, Height: 2, Channels: 1, Pixels: []byte{0, 60, 120, 255}}
	calls := map[string]func(context.Context) (r.Buffer, error){
		"crop": func(c context.Context) (r.Buffer, error) {
			return r.ResizeBox(c, b, 3, 3, [4]float64{.25, 0, 2, 2}, r.Lanczos)
		},
		"blur": func(c context.Context) (r.Buffer, error) { return r.GaussianBlur(c, b, .7) },
		"paint": func(c context.Context) (r.Buffer, error) {
			return r.PaintGray(c, b, []r.Mark{{Kind: r.Rectangle, Coordinates: [4]float64{0, 0, 1, 1}, Ink: 255}})
		},
		"polygon": func(c context.Context) (r.Buffer, error) {
			return r.PaintPolygon(c, b, [][2]int{{0, 0}, {1, 0}, {1, 1}}, 255)
		},
	}
	before := bytes.Clone(b.Pixels)
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			out, e := call(context.Background())
			if e != nil {
				t.Fatal(e)
			}
			out.Pixels[0] ^= 255
			if !bytes.Equal(before, b.Pixels) {
				t.Fatal("aliased input")
			}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if _, e = call(ctx); !errors.Is(e, context.Canceled) {
				t.Fatal(e)
			}
		})
	}
	if _, e := r.ResizeBox(context.Background(), b, 2, 2, [4]float64{0, 0, math.NaN(), 2}, r.Lanczos); !errors.Is(e, r.ErrInvalid) {
		t.Fatal(e)
	}
	if _, e := r.GaussianBlur(context.Background(), b, math.Inf(1)); !errors.Is(e, r.ErrInvalid) {
		t.Fatal(e)
	}
	rgba := r.Buffer{Width: 1, Height: 1, Channels: 4, Pixels: []byte{1, 2, 3, 128}}
	before = bytes.Clone(rgba.Pixels)
	out, e := r.AlphaComposite(context.Background(), rgba, rgba)
	if e != nil {
		t.Fatal(e)
	}
	out.Pixels[0] = 255
	if !bytes.Equal(rgba.Pixels, before) {
		t.Fatal("composite aliased input")
	}
}
