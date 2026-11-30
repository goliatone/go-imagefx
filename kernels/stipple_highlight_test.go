package kernels

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	fx "github.com/goliatone/go-imagefx"
	"testing"
)

// A one-level change must not clear an entire spacing cell. Repeat across
// geometry, seeds and all highlight levels while checking nested output.
func TestStippleV3HighlightCellContinuity(t *testing.T) {
	for _, geometry := range [][2]float64{{.1, .6}, {.2, .6}, {.4, 1.2}} {
		for _, dpi := range []float64{300, 600, 1200} {
			pitch := half(geometry[1] * dpi / 25.4)
			for _, seed := range []uint32{0, 1, 42, 61, 4294967295} {
				t.Run(fmt.Sprintf("diameter-%g-dpi-%g-seed-%d", geometry[0], dpi, seed), func(t *testing.T) {
					var previous []byte
					for tone := 192; tone <= 255; tone++ {
						n := uint32(pitch)
						f := fx.Frame{Format: fx.Transmission8, Width: n, Height: n, Stride: n, Pixels: bytes.Repeat([]byte{byte(tone)}, pitch*pitch)}
						r := fx.Request{Operation: fx.Operation{ID: fx.Stipple, Version: 3, Parameters: []float64{100, geometry[0], 0, float64(seed), geometry[1]}}, Frame: f, Context: fx.Context{DPI: dpi, WidthMM: geometry[1], HeightMM: geometry[1]}}
						out, err := (Executor{Limits: fx.DefaultLimits()}).Execute(context.Background(), r)
						if err != nil {
							t.Fatal(err)
						}
						if previous != nil {
							changed := 0
							for i, b := range out.Pixels {
								if previous[i] == 255 && b != 255 {
									t.Fatalf("tone %d shrank at %d", tone, i)
								}
								if b != previous[i] {
									changed++
								}
							}
							if changed > pitch*pitch/3 {
								t.Fatalf("tone %d cleared %d/%d in one step", tone, changed, pitch*pitch)
							}
						}
						if tone == 255 && bytes.Count(out.Pixels, []byte{255}) != pitch*pitch {
							t.Fatal("white must be clear")
						}
						previous = out.Pixels
					}
				})
			}
		}
	}
}

// A newly introduced highlight mark must respect the requested physical dot
// extent, rather than turning its entire spacing cell into a square opening.
func TestStippleV3HighlightMarkSize(t *testing.T) {
	var before, after []byte
	for _, tone := range []byte{220, 221} {
		f := fx.Frame{Format: fx.Transmission8, Width: 7, Height: 7, Stride: 7, Pixels: bytes.Repeat([]byte{tone}, 49)}
		r := fx.Request{Operation: fx.Operation{ID: fx.Stipple, Version: 3, Parameters: []float64{100, .2, 0, 3, .6}}, Frame: f, Context: fx.Context{DPI: 300, WidthMM: .6, HeightMM: .6}}
		got, err := (Executor{Limits: fx.DefaultLimits()}).Execute(context.Background(), r)
		if err != nil {
			t.Fatal(err)
		}
		if before == nil {
			before = got.Pixels
		} else {
			after = got.Pixels
		}
	}
	minX, minY, maxX, maxY, count := 7, 7, -1, -1, 0
	for i, v := range after {
		if before[i] == 0 && v == 255 {
			x, y := i%7, i/7
			minX = min(minX, x)
			minY = min(minY, y)
			maxX = max(maxX, x)
			maxY = max(maxY, y)
			count++
		}
	}
	if count == 0 || maxX-minX+1 > 2 || maxY-minY+1 > 2 {
		t.Fatalf("new mark count=%d bounds=(%d,%d)-(%d,%d); expected at most 2x2", count, minX, minY, maxX, maxY)
	}
}

// Hash captured from the owner-published v0.1.3 implementation before v3.
func TestPublishedStippleV2PixelsRemainFrozen(t *testing.T) {
	f := fx.Frame{Format: fx.Transmission8, Width: 64, Height: 64, Stride: 64, Pixels: bytes.Repeat([]byte{193}, 4096)}
	r := fx.Request{Operation: fx.Operation{ID: fx.Stipple, Version: 2, Parameters: []float64{100, .2, 0, 61, .6}}, Frame: f, Context: fx.Context{DPI: 300, WidthMM: 5.4, HeightMM: 5.4, OriginX: -7, OriginY: 13}}
	got, err := (Executor{Limits: fx.DefaultLimits()}).Execute(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	if digest := fmt.Sprintf("%x", sha256.Sum256(got.Pixels)); digest != "0abbf1de371a4b3ad3fbdcffca160458054368324ab71b6d1fd483c53f02a4d1" {
		t.Fatalf("published v2 changed: %s", digest)
	}
}

func TestStippleV3HighlightsApproachWhite(t *testing.T) {
	for _, density := range []float64{0, 37, 100} {
		for _, dpi := range []float64{300, 600} {
			const n = uint32(120)
			previous := []byte(nil)
			for _, tone := range []byte{192, 208, 224, 240, 254, 255} {
				f := fx.Frame{Format: fx.Transmission8, Width: n, Height: n, Stride: n, Pixels: bytes.Repeat([]byte{tone}, int(n*n))}
				r := fx.Request{Operation: fx.Operation{ID: fx.Stipple, Version: 3, Parameters: []float64{density, .2, 0, 42, .6}}, Frame: f, Context: fx.Context{DPI: dpi, WidthMM: 10, HeightMM: 10}}
				out, err := (Executor{Limits: fx.DefaultLimits()}).Execute(context.Background(), r)
				if err != nil {
					t.Fatal(err)
				}
				for i, v := range out.Pixels {
					if previous != nil && previous[i] == 255 && v != 255 {
						t.Fatalf("density %g dpi %g tone %d not nested at %d", density, dpi, tone, i)
					}
				}
				if tone == 254 && bytes.Count(out.Pixels, []byte{255}) < int(n*n)*95/100 {
					t.Fatalf("density %g dpi %g: highlights remain dark", density, dpi)
				}
				if tone == 255 && bytes.Count(out.Pixels, []byte{255}) != int(n*n) {
					t.Fatal("white must remain clear")
				}
				previous = out.Pixels
			}
		}
	}
}
