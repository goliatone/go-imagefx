//go:build !js && !wasip1

package geometry_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	fx "github.com/goliatone/go-imagefx"
	g "github.com/goliatone/go-imagefx/geometry"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

// The guest is built separately so ordinary tests never overwrite a packaged
// artifact. See README for the explicit TinyGo qualification command.
func TestWazeroGeometry(t *testing.T) {
	path := os.Getenv("GEOMETRY_WASM_GUEST")
	if path == "" {
		t.Skip("set GEOMETRY_WASM_GUEST to the qualification reactor")
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	runtime := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithCloseOnContextDone(true).WithMemoryLimitPages(8192))
	defer runtime.Close(ctx)
	compiled, e := runtime.CompileModule(ctx, raw)
	if e != nil {
		t.Fatal(e)
	}
	defer compiled.Close(ctx)
	prepare := func(b fx.Frame, r g.Request) api.Module {
		t.Helper()
		m, e := runtime.InstantiateModule(ctx, compiled, wazero.NewModuleConfig().WithName(""))
		if e != nil {
			t.Fatal(e)
		}
		if _, e = m.ExportedFunction("_initialize").Call(ctx); e != nil {
			t.Fatal(e)
		}
		wire, e := json.Marshal(struct {
			Frame   fx.Frame
			Request g.Request
		}{b, r})
		if e != nil {
			t.Fatal(e)
		}
		p, e := m.ExportedFunction("alloc").Call(ctx, uint64(len(wire)))
		if e != nil || len(p) == 0 || p[0] == 0 || !m.Memory().Write(uint32(p[0]), wire) {
			t.Fatal("guest input", e)
		}
		return m
	}
	vectorsRaw, e := os.ReadFile("../raster/testdata/vectors.json")
	if e != nil {
		t.Fatal(e)
	}
	var vectors []vector
	if e = json.Unmarshal(vectorsRaw, &vectors); e != nil {
		t.Fatal(e)
	}
	for _, v := range vectors {
		m := prepare(v.frame(), v.request())
		result, e := m.ExportedFunction("process").Call(ctx)
		if e != nil {
			t.Fatal(v.Name, e)
		}
		data, ok := m.Memory().Read(uint32(result[0]>>32), uint32(result[0]))
		if !ok {
			t.Fatal("output bounds")
		}
		var output struct {
			Pixels []byte
			Error  string
		}
		if e = json.Unmarshal(data, &output); e != nil {
			t.Fatal(e)
		}
		if output.Error != "" || !bytes.Equal(v.Output, output.Pixels) {
			t.Fatal(v.Name, "pixel mismatch", output.Error)
		}
		if e = m.Close(ctx); e != nil {
			t.Fatal(e)
		}
	}
	// This is real runtime cancellation during a large interpolated transform,
	// in addition to the deterministic cooperative checkpoint tests.
	m := prepare(testFrame(256, 256), g.Request{Operation: g.AffineOp, Width: 4000, Height: 4000, Filter: g.Bicubic, Matrix: [6]float64{.064, 0, 0, 0, .064, 0}})
	callCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	timer := time.AfterFunc(10*time.Millisecond, cancel)
	defer timer.Stop()
	start := time.Now()
	_, e = m.ExportedFunction("process").Call(callCtx)
	if e == nil || callCtx.Err() != context.Canceled || !m.IsClosed() {
		t.Fatal("in-flight guest was not cancelled/closed", e)
	}
	if time.Since(start) > time.Second {
		t.Fatal("guest cancellation exceeded one second")
	}
	// A cancelled guest must not poison the compiled module or the next instance.
	v := vectors[0]
	m = prepare(v.frame(), v.request())
	defer m.Close(ctx)
	if _, e = m.ExportedFunction("process").Call(ctx); e != nil {
		t.Fatal("fresh-instance recovery", e)
	}
	t.Logf("%d exact vectors; in-flight guest cancellation and recovery passed", len(vectors))
}
