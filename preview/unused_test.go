package preview_test

import (
	"context"
	"encoding/json"
	fx "github.com/goliatone/go-imagefx"
	f "github.com/goliatone/go-imagefx/finishing"
	p "github.com/goliatone/go-imagefx/preview"
	artifact "github.com/goliatone/go-imagefx/preview/artifact"
	"github.com/tetratelabs/wazero"
	"reflect"
	"testing"
)

// Exercise the shipped reactor, not just Process compiled for native Go.
func TestGuestUnusedPlanesAndRecovery(t *testing.T) {
	ctx := context.Background()
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithCloseOnContextDone(true).WithMemoryLimitPages(8192))
	defer rt.Close(ctx)
	compiled, e := rt.CompileModule(ctx, artifact.Bytes())
	if e != nil {
		t.Fatal(e)
	}
	good := fx.Frame{Format: fx.Gray8, Width: 1, Height: 1, Stride: 1, Pixels: []byte{42}}
	bad := good
	bad.Pixels = nil
	fill := f.Request{Operation: "fill", Width: 1, Height: 1, Value: 42}
	cases := []struct {
		name    string
		request f.Request
		budget  uint64
		err     string
	}{
		{"fill-image", f.Request{Operation: "fill", Width: 1, Height: 1, Value: 42, Image: bad}, 1, ""},
		{"fill-coverage", f.Request{Operation: "fill", Width: 1, Height: 1, Value: 42, Coverage: bad}, 1, ""},
		{"max-coverage", f.Request{Operation: "max", Image: good, Other: good, Coverage: bad}, 3, ""},
		{"required-image", f.Request{Operation: "max", Image: bad, Other: good}, 0, fx.ErrInvalid.Error() + ": raster length"},
		{"required-other", f.Request{Operation: "max", Image: good, Other: bad}, 0, fx.ErrInvalid.Error() + ": raster length"},
		{"required-coverage", f.Request{Operation: "mix", Image: good, Other: good, Coverage: bad}, 0, fx.ErrInvalid.Error() + ": raster length"},
		{"pixel-budget", f.Request{Operation: "fill", Width: 32768, Height: 32768}, 0, fx.ErrBudget.Error()},
	}
	call := func(t *testing.T, r f.Request, budget uint64, err string) {
		t.Helper()
		request := p.Request{Version: 1, Finishing: &r}
		input, e := p.Encode(request)
		if e != nil {
			t.Fatal(e)
		}
		m, e := rt.InstantiateModule(ctx, compiled, wazero.NewModuleConfig().WithName(""))
		if e != nil {
			t.Fatal(e)
		}
		defer m.Close(ctx)
		if _, e = m.ExportedFunction("_initialize").Call(ctx); e != nil {
			t.Fatal(e)
		}
		ptr, e := m.ExportedFunction("alloc").Call(ctx, uint64(len(input)))
		if e != nil || len(ptr) != 1 || ptr[0] == 0 {
			t.Fatal("alloc", e)
		}
		if !m.Memory().Write(uint32(ptr[0]), input) {
			t.Fatal("input range")
		}
		out, e := m.ExportedFunction("process").Call(ctx, ptr[0], uint64(len(input)))
		if e != nil {
			t.Fatal("guest trapped instead of returning a result", e)
		}
		if len(out) != 1 {
			t.Fatal("result count")
		}
		raw, ok := m.Memory().Read(uint32(out[0]>>32), uint32(out[0]))
		if !ok {
			t.Fatal("output range")
		}
		var got p.Response
		if e = json.Unmarshal(raw, &got); e != nil {
			t.Fatal(e)
		}
		want := p.Response{Version: 1, Identity: p.Identity(input), Error: err}
		if err == "" {
			want.Finishing = f.Result{Image: good, WorkingBytes: budget}
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("guest result: %+v want %+v", got, want)
		}
		var native p.Response
		if e = json.Unmarshal(p.Process(ctx, input), &native); e != nil || !reflect.DeepEqual(native, got) {
			t.Fatal("Go/WASM divergence", e)
		}
		if err == "" {
			if _, e = p.Validate(raw, request, p.Identity(input)); e != nil {
				t.Fatal("host rejected valid result", e)
			}
		}
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { call(t, tc.request, tc.budget, tc.err); call(t, fill, 1, "") })
	}
}
