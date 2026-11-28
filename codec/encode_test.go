package codec_test

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/goliatone/go-imagefx/codec"
	"image/png"
	"os"
	"testing"
)

func TestReferencePNGBytes(t *testing.T) {
	raw, e := os.ReadFile("testdata/encode.json")
	if e != nil {
		t.Fatal(e)
	}
	var cases []struct {
		Name                    string
		Width, Height, Channels int
		Input, Output           []byte
	}
	if e = json.Unmarshal(raw, &cases); e != nil {
		t.Fatal(e)
	}
	for _, v := range cases {
		t.Run(v.Name, func(t *testing.T) {
			out, e := codec.PNG(context.Background(), v.Width, v.Height, v.Channels, v.Input)
			if e != nil {
				t.Fatal(e)
			}
			if !bytes.Equal(out, v.Output) {
				t.Fatalf("PNG bytes differ: got %d want %d", len(out), len(v.Output))
			}
		})
	}
}

func TestBilevelMetadataAndInputOwnership(t *testing.T) {
	pixels := []byte{0, 255, 0, 255, 0, 255, 0, 255, 255, 255, 0, 255, 0, 255, 0, 255, 0, 0}
	original := bytes.Clone(pixels)
	raw, e := codec.PNGWithOptions(context.Background(), 9, 2, 1, pixels, codec.PNGOptions{Bilevel: true, DPI: 300, Text: map[string]string{"content_box": "0,0,9,2"}})
	if e != nil {
		t.Fatal(e)
	}
	if raw[24] != 1 || !bytes.Contains(raw, []byte("content_box\x000,0,9,2")) || !bytes.Contains(raw, []byte("pHYs")) {
		t.Fatal("missing PNG contract metadata")
	}
	im, e := png.Decode(bytes.NewReader(raw))
	if e != nil {
		t.Fatal(e)
	}
	for y := 0; y < 2; y++ {
		for x := 0; x < 9; x++ {
			r, _, _, _ := im.At(x, y).RGBA()
			if byte(r>>8) != pixels[y*9+x] {
				t.Fatalf("pixel %d,%d", x, y)
			}
		}
	}
	if !bytes.Equal(pixels, original) {
		t.Fatal("encoder mutated input")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := codec.PNGWithOptions(ctx, 9, 2, 1, pixels, codec.PNGOptions{Bilevel: true}); e == nil {
		t.Fatal("ignored cancellation")
	}
}
