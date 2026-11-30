package kernels

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	fx "github.com/goliatone/go-imagefx"
	"testing"
)

func stippleV4Frame(t *testing.T, tone byte, diameter, spacing, dpi float64, seed uint32, size uint32) []byte {
	t.Helper()
	frame := fx.Frame{Format: fx.Transmission8, Width: size, Height: size, Stride: size, Pixels: bytes.Repeat([]byte{tone}, int(size*size))}
	req := fx.Request{Operation: fx.Operation{ID: fx.Stipple, Version: 4, Parameters: []float64{100, diameter, 0, float64(seed), spacing}}, Frame: frame, Context: fx.Context{DPI: dpi, WidthMM: spacing, HeightMM: spacing}}
	got, err := (Executor{Limits: fx.DefaultLimits()}).Execute(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return got.Pixels
}
func TestStippleV4SmallDotsAndToneNesting(t *testing.T) {
	for _, diameter := range []float64{.05, .1, .2, .3} {
		for _, dpi := range []float64{300, 600, 1200} {
			for _, seed := range []uint32{0, 61, 4294967295} {
				pitch := uint32(half(.6 * dpi / 25.4))
				maxDot := min(int(pitch/2), max(1, half(diameter*dpi/25.4)))
				var prev []byte
				for tone := 0; tone <= 255; tone++ {
					pixels := stippleV4Frame(t, byte(tone), diameter, .6, dpi, seed, pitch)
					minX, minY, maxX, maxY := int(pitch), int(pitch), -1, -1
					for i, v := range pixels {
						if prev != nil && prev[i] == 255 && v != 255 {
							t.Fatalf("d=%g dpi=%g seed=%d tone=%d not nested", diameter, dpi, seed, tone)
						}
						if v == 255 {
							x, y := i%int(pitch), i/int(pitch)
							minX = min(minX, x)
							minY = min(minY, y)
							maxX = max(maxX, x)
							maxY = max(maxY, y)
						}
					}
					if tone <= 192 && maxX >= 0 && (maxX-minX+1 > maxDot || maxY-minY+1 > maxDot) {
						t.Fatalf("d=%g dpi=%g tone=%d exceeds %d pixels", diameter, dpi, tone, maxDot)
					}
					if diameter == .2 && dpi == 300 && tone == 128 && maxX < 0 {
						t.Fatal("one-pixel midtone dot disappeared")
					}
					prev = pixels
				}
			}
		}
	}
}
func TestStippleV4HighlightsPreserveBands(t *testing.T) {
	for _, diameter := range []float64{.05, .1, .2, .3} {
		for _, dpi := range []float64{300, 600} {
			last := -1
			for _, tone := range []byte{240, 248, 252, 254, 255} {
				pixels := stippleV4Frame(t, tone, diameter, .6, dpi, 61, 256)
				clear := bytes.Count(pixels, []byte{255})
				if clear <= last {
					t.Fatalf("d=%g dpi=%g tone=%d no distinct coverage: %d <= %d", diameter, dpi, tone, clear, last)
				}
				if tone == 254 && (clear >= len(pixels) || clear < len(pixels)*95/100) {
					t.Fatalf("d=%g dpi=%g near-white coverage %d/%d is clipped or too dark", diameter, dpi, clear, len(pixels))
				}
				last = clear
			}
		}
	}
}
func TestPublishedStippleV3PixelsRemainFrozen(t *testing.T) {
	f := fx.Frame{Format: fx.Transmission8, Width: 64, Height: 64, Stride: 64, Pixels: bytes.Repeat([]byte{193}, 4096)}
	r := fx.Request{Operation: fx.Operation{ID: fx.Stipple, Version: 3, Parameters: []float64{100, .2, 0, 61, .6}}, Frame: f, Context: fx.Context{DPI: 300, WidthMM: 5.4, HeightMM: 5.4, OriginX: -7, OriginY: 13}}
	got, err := (Executor{Limits: fx.DefaultLimits()}).Execute(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	const expected = "0c0f018114ed0b907b8a465cc4b76574bf002d8ea3e7dd126a779de38ce7573a"
	if digest := fmt.Sprintf("%x", sha256.Sum256(got.Pixels)); digest != expected {
		t.Fatalf("tagged v3 changed: %s", digest)
	}
}
