package codec_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/goliatone/go-imagefx/codec"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
)

func TestReferenceDecode(t *testing.T) {
	testDecodeVectors(t, "vectors.json")
}

func TestHEIFOrientationAndBigTIFF(t *testing.T) {
	testDecodeVectors(t, "regressions.json")
}

func TestRGBA16PNGStraightColor(t *testing.T) {
	im := image.NewNRGBA64(image.Rect(0, 0, 2, 1))
	im.SetNRGBA64(0, 0, color.NRGBA64{R: 0x8099, G: 0x4077, B: 0xf055})
	im.SetNRGBA64(1, 0, color.NRGBA64{R: 0xffff, G: 0x80ff, B: 0x40ff, A: 0x0100})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, im); err != nil {
		t.Fatal(err)
	}
	got, err := (codec.Decoder{}).Decode(context.Background(), encoded.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	// Expected straight RGBA from the legacy Pillow normalizer.
	want := []byte{128, 64, 240, 0, 255, 128, 64, 1}
	if !bytes.Equal(got.Pixels.Pixels, want) {
		t.Fatalf("got %v, want %v", got.Pixels.Pixels, want)
	}
}

func testDecodeVectors(t *testing.T, name string) {
	t.Helper()
	raw, e := os.ReadFile("testdata/" + name)
	if e != nil {
		t.Fatal(e)
	}
	var cases []struct {
		Name, SHA256  string
		Width, Height int
		Pixels        []byte
	}
	if e = json.Unmarshal(raw, &cases); e != nil {
		t.Fatal(e)
	}
	for _, v := range cases {
		t.Run(v.Name, func(t *testing.T) {
			data, e := os.ReadFile("testdata/" + v.Name)
			if e != nil {
				t.Fatal(e)
			}
			sum := sha256.Sum256(data)
			if hex.EncodeToString(sum[:]) != v.SHA256 {
				t.Fatal("fixture changed")
			}
			before := bytes.Clone(data)
			out, e := (codec.Decoder{}).Decode(context.Background(), data)
			if e != nil {
				t.Fatal(e)
			}
			b := out.Pixels
			if b.Width != v.Width || b.Height != v.Height {
				t.Fatalf("size got %dx%d want %dx%d", b.Width, b.Height, v.Width, v.Height)
			}
			if !bytes.Equal(b.Pixels, v.Pixels) {
				for i, p := range b.Pixels {
					if p != v.Pixels[i] {
						t.Fatalf("byte %d got %d want %d", i, p, v.Pixels[i])
					}
				}
			}
			if !bytes.Equal(before, data) {
				t.Fatal("encoded input mutated")
			}
		})
	}
}
