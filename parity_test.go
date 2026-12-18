package imagefx_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"

	extension "github.com/goliatone/go-extension"
	"github.com/goliatone/go-extension/engines/wazero"
	fx "github.com/goliatone/go-imagefx"
	"github.com/goliatone/go-imagefx/kernels"
	guest "github.com/goliatone/go-imagefx/wasm"
	"github.com/goliatone/go-imagefx/wasm/abi"
)

type vector struct{ Name, Request, Response, RequestSHA256, ResponseSHA256 string }

func vectors(t *testing.T) []vector {
	t.Helper()
	b, e := os.ReadFile("testdata/vectors.json")
	if e != nil {
		t.Fatal(e)
	}
	var v struct{ Cases []vector }
	if e = json.Unmarshal(b, &v); e != nil {
		t.Fatal(e)
	}
	data, e := os.ReadFile("testdata/catalog/catalog-vectors.json")
	if e != nil {
		t.Fatal(e)
	}
	var catalog struct{ Cases []vector }
	if e = json.Unmarshal(data, &catalog); e != nil {
		t.Fatal(e)
	}
	for _, c := range catalog.Cases {
		c.Name = "catalog/" + c.Name
		c.Request = "catalog/" + c.Request
		c.Response = "catalog/" + c.Response
		v.Cases = append(v.Cases, c)
	}
	return v.Cases
}
func fixture(t *testing.T, path, sha string) []byte {
	t.Helper()
	b, e := os.ReadFile("testdata/" + path)
	if e != nil {
		t.Fatal(e)
	}
	if fmt.Sprintf("%x", sha256.Sum256(b)) != sha {
		t.Fatal("fixture changed", path)
	}
	return b
}
func runner(t *testing.T) (*extension.Runtime, *guest.Runner) {
	t.Helper()
	r, e := extension.New(extension.Config{Engines: []extension.Engine{wazero.Engine{}}, Limits: guest.RuntimeLimits()})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { r.Close() })
	g, e := guest.New(context.Background(), r, fx.DefaultLimits())
	if e != nil {
		t.Fatal(e)
	}
	return r, g
}
func TestFrozenNativeAndWASMParity(t *testing.T) {
	_, wasm := runner(t)
	native := kernels.Executor{Limits: fx.DefaultLimits()}
	for _, v := range vectors(t) {
		t.Run(v.Name, func(t *testing.T) {
			input := fixture(t, v.Request, v.RequestSHA256)
			before := bytes.Clone(input)
			expected := fixture(t, v.Response, v.ResponseSHA256)
			r, _, e := abi.Decode(input, false, fx.DefaultLimits())
			if e != nil {
				t.Fatal(e)
			}
			want, cell, e := abi.Decode(expected, true, fx.DefaultLimits())
			if e != nil {
				t.Fatal(e)
			}
			p, e := fx.PlanRequest(r, fx.DefaultLimits())
			if e != nil || p.CellPx != cell {
				t.Fatal(p, e)
			}
			encoded, e := abi.Encode(r, fx.DefaultLimits())
			if e != nil || !bytes.Equal(encoded, input) {
				t.Fatal("wire roundtrip differs", e)
			}
			for _, engine := range []fx.Executor{native, wasm} {
				out, e := engine.Execute(context.Background(), r)
				if e != nil {
					t.Fatal(e)
				}
				if out.Format != want.Frame.Format || !bytes.Equal(out.Pixels, want.Frame.Pixels) || !bytes.Equal(out.Support, want.Frame.Support) {
					for i, a := range out.Pixels {
						if a != want.Frame.Pixels[i] {
							t.Fatalf("%T differs at byte %d: %d want %d", engine, i, a, want.Frame.Pixels[i])
						}
					}
					t.Fatalf("%T differs from frozen support/format", engine)
				}
				if e = fx.ValidateOutput(r.Frame, out, p.Descriptor.Output, fx.DefaultLimits()); e != nil {
					t.Fatal(e)
				}
			}
			if !bytes.Equal(input, before) {
				t.Fatal("input was mutated")
			}
		})
	}
}
func TestContractsBudgetsAlphaAndPipeline(t *testing.T) {
	l := fx.DefaultLimits()
	f := fx.Frame{Format: fx.RGBA8, Width: 2, Height: 1, Stride: 8, Pixels: []byte{255, 0, 1, 0, 2, 3, 4, 127}}
	if e := f.Validate(l); e != nil {
		t.Fatal(e)
	}
	out := f.Clone()
	out.Pixels[0] = 0
	if e := fx.ValidateOutput(f, out, fx.RGBA8, l); e != nil {
		t.Fatal(e)
	}
	out.Pixels[3] = 255
	if e := fx.ValidateOutput(f, out, fx.RGBA8, l); !errors.Is(e, fx.ErrInvalid) {
		t.Fatal("alpha change accepted", e)
	}
	v := vectors(t)[0]
	for _, candidate := range vectors(t) {
		if candidate.Name == "frozen-posterize" {
			v = candidate
		}
	}
	b := fixture(t, v.Request, v.RequestSHA256)
	r, _, _ := abi.Decode(b, false, l)
	broken := r
	broken.Frame.Stride = 0
	if _, e := fx.PlanRequest(broken, l); !errors.Is(e, fx.ErrInvalid) {
		t.Fatal(e)
	}
	small := l
	small.MaxPixels = 1
	if _, e := fx.PlanRequest(r, small); !errors.Is(e, fx.ErrBudget) {
		t.Fatal(e)
	}
	small = l
	small.MaxWorkingBytes = 1
	if _, e := fx.PlanRequest(r, small); !errors.Is(e, fx.ErrBudget) {
		t.Fatal(e)
	}
	broken = r
	broken.Operation.Version = 999
	if _, e := fx.PlanRequest(broken, l); !errors.Is(e, fx.ErrUnsupported) {
		t.Fatal(e)
	}
	broken = r
	broken.Operation.Parameters = nil
	if _, e := fx.PlanRequest(broken, l); !errors.Is(e, fx.ErrInvalid) {
		t.Fatal(e)
	}
	// A point operation cannot silently accept a source-alpha buffer it cannot process.
	broken = r
	broken.Frame = f
	if _, e := fx.PlanRequest(broken, l); !errors.Is(e, fx.ErrInvalid) {
		t.Fatal(e)
	}
	for _, v := range vectors(t) {
		if v.Name != "frozen-dither" {
			continue
		}
		b = fixture(t, v.Request, v.RequestSHA256)
		broken, _, _ = abi.Decode(b, false, l)
		broken.Context.OriginX = 1
		if _, e := fx.PlanRequest(broken, l); !errors.Is(e, fx.ErrInvalid) {
			t.Fatal("partial diffusion accepted", e)
		}
	}
	_, wasm := runner(t)
	result, e := fx.Pipeline(context.Background(), wasm, r.Frame, r.Context, []fx.Operation{r.Operation, r.Operation}, l)
	if e != nil {
		t.Fatal(e)
	}
	if e = result.Validate(l); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = fx.Pipeline(ctx, wasm, r.Frame, r.Context, []fx.Operation{r.Operation}, l); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
func TestGuestRejectsMalformedWireAndKeepsIsolation(t *testing.T) {
	rt, wasm := runner(t)
	v := vectors(t)[0]
	original := fixture(t, v.Request, v.RequestSHA256)
	ref := guest.Artifact().Manifest.Ref
	mutations := []func([]byte) []byte{
		func(b []byte) []byte { return b[:16] }, func(b []byte) []byte { binary.LittleEndian.PutUint32(b[4:], 99); return b },
		func(b []byte) []byte { binary.LittleEndian.PutUint32(b[52:], 33); return b }, func(b []byte) []byte { binary.LittleEndian.PutUint32(b[44:], 0xffffffff); return b },
		func(b []byte) []byte { binary.LittleEndian.PutUint32(b[28:], 0xffffffff); return b }, func(b []byte) []byte { binary.LittleEndian.PutUint32(b[16:], 999); return b },
	}
	for _, mutate := range mutations {
		response, e := rt.Invoke(context.Background(), ref, extension.Invocation{EntryPoint: "process", Payload: mutate(bytes.Clone(original))})
		if e == nil {
			_, _, e = abi.Decode(response.Payload, true, fx.DefaultLimits())
		}
		if e == nil {
			t.Fatal("malformed envelope accepted")
		}
	}
	request, _, _ := abi.Decode(original, false, fx.DefaultLimits())
	want := fixture(t, v.Response, v.ResponseSHA256)
	expected, _, _ := abi.Decode(want, true, fx.DefaultLimits())
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			out, e := wasm.Execute(context.Background(), request)
			if e != nil || !bytes.Equal(out.Pixels, expected.Frame.Pixels) {
				t.Error("instance contamination", e)
			}
		})
	}
	wg.Wait()
}

func TestCatalogResourceAndVersionBoundaries(t *testing.T) {
	_, wasm := runner(t)
	l := fx.DefaultLimits()
	c := fx.Context{DPI: 300, WidthMM: 1, HeightMM: 1}
	f := fx.Frame{Format: fx.Transmission8, Width: 1, Height: 1, Stride: 1, Pixels: []byte{127}}
	// Zero-parameter operations accept nil and empty slices identically.
	if _, e := wasm.Execute(context.Background(), fx.Request{Operation: fx.Operation{ID: fx.Photographic, Version: 1}, Frame: f, Context: c}); e != nil {
		t.Fatal(e)
	}
	for _, v := range vectors(t) {
		if len(v.Name) < 8 || v.Name[:8] != "catalog/" {
			continue
		}
		b := fixture(t, v.Request, v.RequestSHA256)
		r, _, e := abi.Decode(b, false, l)
		if e != nil {
			t.Fatal(e)
		}
		p, e := fx.PlanRequest(r, l)
		if e != nil {
			t.Fatal(e)
		}
		small := l
		small.MaxWorkingBytes = p.WorkingBytes - 1
		if _, e = fx.PlanRequest(r, small); !errors.Is(e, fx.ErrBudget) {
			t.Fatal("scratch not admitted", v.Name, e)
		}
		// Versions are not necessarily consecutive with the frozen vector: an
		// operation may retain v1 while also supporting a newer implementation.
		// Qualify every registered version, then reject both zero and a version
		// beyond the highest registered version for this operation.
		var unsupported uint32 = 1
		for _, d := range fx.Descriptors() {
			if d.ID != r.Operation.ID {
				continue
			}
			r.Operation.Version = d.Version
			if d.ID == fx.Halftone && d.Version == 2 {
				// The frozen v1 vector has three slots. Keep its phase and pitch.
				v := r.Operation.Parameters
				r.Operation.Parameters = []float64{0, 0, 0, v[0], .6, 0, 0, 1, 0, 0, 0, 1, v[1], v[2]}
			}
			if d.ID == fx.Halftone && (d.Version == 4 || d.Version == 5) {
				r.Operation.Parameters = append(r.Operation.Parameters, 1)
			}
			if d.ID == fx.Halftone && d.Version == 6 {
				r.Operation.Parameters = append(r.Operation.Parameters, 0, 1, 0, 0)
			}
			if _, e = fx.PlanRequest(r, l); e != nil {
				t.Fatalf("%s: registered version %d rejected: %v", v.Name, d.Version, e)
			}
			if d.Version >= unsupported {
				unsupported = d.Version + 1
			}
		}
		for _, version := range []uint32{0, unsupported} {
			r.Operation.Version = version
			if _, e = fx.PlanRequest(r, l); !errors.Is(e, fx.ErrUnsupported) {
				t.Fatalf("%s: unknown version %d: %v", v.Name, version, e)
			}
		}
	}
}

func TestQualifiedStripesMatchWholeWASM(t *testing.T) {
	_, wasm := runner(t)
	for _, v := range vectors(t) {
		t.Run(v.Name, func(t *testing.T) {
			r, _, e := abi.Decode(fixture(t, v.Request, v.RequestSHA256), false, fx.DefaultLimits())
			if e != nil {
				t.Fatal(e)
			}
			before := r.Frame.Clone()
			want, e := wasm.Execute(context.Background(), r)
			if e != nil {
				t.Fatal(e)
			}
			got, e := (fx.Striped{Executor: wasm, MaxBytes: uint64(r.Frame.Stride + r.Frame.SupportStride), Limits: fx.DefaultLimits()}).Execute(context.Background(), r)
			if e != nil {
				t.Fatal(e)
			}
			if !bytes.Equal(got.Pixels, want.Pixels) || !bytes.Equal(got.Support, want.Support) || got.Format != want.Format {
				t.Fatal("striped output differs")
			}
			if !bytes.Equal(r.Frame.Pixels, before.Pixels) || !bytes.Equal(r.Frame.Support, before.Support) {
				t.Fatal("striping mutated input")
			}
		})
	}
}

func TestTextureStripesPreserveCellRounding(t *testing.T) {
	_, wasm := runner(t)
	for _, id := range []uint32{fx.Grain, fx.Distress} {
		for _, origin := range []int64{-9007199254740991, -53, 0, 2147483648} {
			for k := range 5 {
				for _, epsilon := range []float64{-1e-12, 0, 1e-12} {
					frame := fx.Frame{Format: fx.RGBA8, Width: 23, Height: 31, Stride: 23 * 4, Pixels: make([]byte, 23*31*4)}
					for i := range frame.Pixels {
						frame.Pixels[i] = byte(i * 37)
					}
					params := []float64{17, .2, 30}
					if id == fx.Distress {
						params = []float64{30, 17, .2, 70, 1}
					}
					r := fx.Request{Operation: fx.Operation{ID: id, Version: 1, Parameters: params}, Frame: frame, Context: fx.Context{DPI: 300, WidthMM: 25, HeightMM: .2 * 31 / (float64(k) + .5 + epsilon), OriginY: origin}}
					want, e := wasm.Execute(context.Background(), r)
					if e != nil {
						t.Fatal(e)
					}
					got, e := (fx.Striped{Executor: wasm, MaxBytes: uint64(frame.Stride) * 7, Limits: fx.DefaultLimits()}).Execute(context.Background(), r)
					if e != nil {
						t.Fatal(e)
					}
					if !bytes.Equal(want.Pixels, got.Pixels) {
						t.Fatalf("texture cell drift: id %d origin %d k %d epsilon %g", id, origin, k, epsilon)
					}
				}
			}
		}
	}
}

func TestTextureStripesAtScaleCeiling(t *testing.T) {
	_, wasm := runner(t)
	frame := fx.Frame{Format: fx.RGBA8, Width: 1, Height: 20, Stride: 4, Pixels: bytes.Repeat([]byte{128, 128, 128, 255}, 20)}
	ctx := context.Background()
	striped := fx.Striped{Executor: wasm, MaxBytes: 19 * 4, Limits: fx.DefaultLimits()}
	for _, op := range []fx.Operation{
		{ID: fx.Grain, Version: 1, Parameters: []float64{1, .93, 100}},
		{ID: fx.Distress, Version: 1, Parameters: []float64{60, 1, .93, 100, 0}},
	} {
		// Cross a texture cell boundary between the first stripe and the last row.
		r := fx.Request{Operation: op, Frame: frame, Context: fx.Context{DPI: 300, WidthMM: 1, HeightMM: 5.166666666666667e-7, OriginY: 36_000_000 - 19}}
		want, err := wasm.Execute(ctx, r)
		if err != nil {
			t.Fatal(op.ID, err)
		}
		got, err := striped.Execute(ctx, r)
		if err != nil || !bytes.Equal(got.Pixels, want.Pixels) {
			t.Fatalf("operation %d: stripe output differs from whole frame: %v", op.ID, err)
		}
	}
}

func TestValidateOutputPreservesPixelPadding(t *testing.T) {
	input := fx.Frame{Format: fx.Transmission8, Width: 1, Height: 2, Stride: 3, Pixels: []byte{42, 7, 8, 213, 9, 10}}
	output := input.Clone()
	output.Format = fx.Transmission1
	output.Pixels[0], output.Pixels[3] = 0, 255
	l := fx.DefaultLimits()
	if err := fx.ValidateOutput(input, output, fx.Transmission1, l); err != nil {
		t.Fatal(err)
	}
	output.Pixels[5] = 0
	if err := fx.ValidateOutput(input, output, fx.Transmission1, l); !errors.Is(err, fx.ErrInvalid) {
		t.Fatalf("changed padding returned %v", err)
	}
}
