package kernels

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	fx "github.com/goliatone/go-imagefx"
	"testing"
)

func stippleV5Frame(t *testing.T, tone byte, diameter, spacing, dpi float64, seed uint32, size uint32) []byte {
	t.Helper()
	frame := fx.Frame{Format: fx.Transmission8, Width: size, Height: size, Stride: size, Pixels: bytes.Repeat([]byte{tone}, int(size*size))}
	req := fx.Request{Operation: fx.Operation{ID: fx.Stipple, Version: 5, Parameters: []float64{100, diameter, 0, float64(seed), spacing}}, Frame: frame, Context: fx.Context{DPI: dpi, WidthMM: spacing, HeightMM: spacing}}
	got, err := (Executor{Limits: fx.DefaultLimits()}).Execute(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return got.Pixels
}
func TestStippleV5SmallDotsAndToneNesting(t *testing.T) {
	for _, diameter := range []float64{.05, .1, .2, .3} {
		for _, dpi := range []float64{300, 600, 1200} {
			for _, seed := range []uint32{0, 61, 4294967295} {
				pitch := uint32(half(.6 * dpi / 25.4))
				maxDot := min(int(pitch/2), max(1, half(diameter*dpi/25.4)))
				var prev []byte
				for tone := 0; tone <= 255; tone++ {
					pixels := stippleV5Frame(t, byte(tone), diameter, .6, dpi, seed, pitch)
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
func TestStippleV5HighlightsPreserveBands(t *testing.T) {
	for _, diameter := range []float64{.05, .1, .2, .3} {
		for _, dpi := range []float64{300, 600} {
			last := -1
			for _, tone := range []byte{192, 193, 196, 200, 204, 208, 216, 224, 232, 240, 248, 252, 254, 255} {
				pixels := stippleV5Frame(t, tone, diameter, .6, dpi, 61, 256)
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

// Frozen from tagged v0.1.5 prior to v5; v4 recipes must retain their pixels.
func TestTaggedStippleV4PixelsRemainFrozen(t *testing.T) {
	f := fx.Frame{Format: fx.Transmission8, Width: 64, Height: 64, Stride: 64, Pixels: bytes.Repeat([]byte{193}, 4096)}
	r := fx.Request{Operation: fx.Operation{ID: fx.Stipple, Version: 4, Parameters: []float64{100, .2, 0, 61, .6}}, Frame: f, Context: fx.Context{DPI: 300, WidthMM: 5.4, HeightMM: 5.4, OriginX: -7, OriginY: 13}}
	got, err := (Executor{Limits: fx.DefaultLimits()}).Execute(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	if digest := fmt.Sprintf("%x", sha256.Sum256(got.Pixels)); digest != "1aecee9f278819a62e87cc4b57d7430441d2e6018a5edbd3be73adf02e9a246b" {
		t.Fatalf("tagged v4 changed: %s", digest)
	}
}

func TestStippleV5HighlightDensitySupportAndInvert(t *testing.T) {
	const width = uint32(128)
	support := make([]byte, width*width)
	for i := range support {
		if (i / int(width)) < int(width)/2 {
			support[i] = 1
		}
	}
	for _, density := range []float64{0, 37, 100} {
		last := -1
		for _, tone := range []byte{192, 193, 200, 208, 224, 240, 254, 255} {
			f := fx.Frame{Format: fx.Transmission8, Width: width, Height: width, Stride: width, Pixels: bytes.Repeat([]byte{tone}, int(width*width)), Support: bytes.Clone(support), SupportStride: width}
			req := fx.Request{Operation: fx.Operation{ID: fx.Stipple, Version: 5, Parameters: []float64{density, .2, 0, 1, .6}}, Frame: f, Context: fx.Context{DPI: 300, WidthMM: 10.8, HeightMM: 10.8, OriginX: -11, OriginY: 17}}
			plain, err := (Executor{Limits: fx.DefaultLimits()}).Execute(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(plain.Support, support) {
				t.Fatal("support changed")
			}
			clear := 0
			for i, v := range plain.Pixels {
				if support[i] == 0 && v != 0 {
					t.Fatalf("unsupported pixel %d changed", i)
				}
				if v == 255 {
					clear++
				}
			}
			if density == 0 && tone < 255 && clear != 0 {
				t.Fatalf("zero density activated %d marks at tone %d", clear, tone)
			}
			if density > 0 && clear <= last {
				t.Fatalf("density %g tone %d not distinct: %d <= %d", density, tone, clear, last)
			}
			if density == 100 && tone == 254 && (clear < 8192*95/100 || clear >= 8192) {
				t.Fatalf("density %g near-white coverage=%d", density, clear)
			}
			req.Operation.Parameters[2] = 1
			inverse, err := (Executor{Limits: fx.DefaultLimits()}).Execute(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			for i, v := range plain.Pixels {
				if support[i] != 0 && int(v)+int(inverse.Pixels[i]) != 255 {
					t.Fatalf("invert mismatch at %d", i)
				}
				if support[i] == 0 && inverse.Pixels[i] != 0 {
					t.Fatalf("inverted unsupported pixel %d changed", i)
				}
			}
			last = clear
		}
	}
}
