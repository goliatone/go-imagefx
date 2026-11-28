package raster_test

import (
	"bytes"
	"context"
	"encoding/json"
	raster "github.com/goliatone/go-imagefx/raster"
	"os"
	"testing"
)

func TestReferencePixels(t *testing.T) {
	raw, e := os.ReadFile("testdata/vectors.json")
	if e != nil {
		t.Fatal(e)
	}
	var cases []struct {
		Name                            string
		Width, Height, Channels, OW, OH int
		Input, Output                   []byte
		Filter                          raster.Filter
		Matrix                          []float64
	}
	if e = json.Unmarshal(raw, &cases); e != nil {
		t.Fatal(e)
	}
	for _, v := range cases {
		t.Run(v.Name, func(t *testing.T) {
			before := bytes.Clone(v.Input)
			b := raster.Buffer{Width: v.Width, Height: v.Height, Channels: v.Channels, Pixels: v.Input}
			var out raster.Buffer
			var err error
			if len(v.Matrix) == 0 {
				out, err = raster.Resize(context.Background(), b, v.OW, v.OH, v.Filter)
			} else {
				out, err = raster.Affine(context.Background(), b, v.OW, v.OH, [6]float64(v.Matrix), v.Filter)
			}
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(out.Pixels, v.Output) {
				for i, p := range out.Pixels {
					if p != v.Output[i] {
						t.Fatalf("pixel byte %d: got %d want %d", i, p, v.Output[i])
					}
				}
			}
			if !bytes.Equal(before, v.Input) {
				t.Fatal("input mutated")
			}
		})
	}
}
