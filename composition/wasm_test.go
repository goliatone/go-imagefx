//go:build !js && !wasip1

package composition_test

import (
	"context"
	"encoding/json"
	c "github.com/goliatone/go-imagefx/composition"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"os"
	"reflect"
	"testing"
	"time"
)

func TestWazeroComposition(t *testing.T) {
	path, vpath := os.Getenv("COMPOSITION_WASM_GUEST"), os.Getenv("COMPOSITION_REFERENCE_VECTORS")
	if path == "" || vpath == "" {
		t.Skip("build qualification guest and native vectors; see README")
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	vectorsRaw, e := os.ReadFile(vpath)
	if e != nil {
		t.Fatal(e)
	}
	var vectors []struct {
		Name    string
		Request c.Request
		Result  c.Result
	}
	if e = json.Unmarshal(vectorsRaw, &vectors); e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithCloseOnContextDone(true).WithMemoryLimitPages(8192))
	defer rt.Close(ctx)
	compiled, e := rt.CompileModule(ctx, raw)
	if e != nil {
		t.Fatal(e)
	}
	defer compiled.Close(ctx)
	prepare := func(r c.Request) api.Module {
		t.Helper()
		m, e := rt.InstantiateModule(ctx, compiled, wazero.NewModuleConfig().WithName(""))
		if e != nil {
			t.Fatal(e)
		}
		if _, e = m.ExportedFunction("_initialize").Call(ctx); e != nil {
			t.Fatal(e)
		}
		wire, e := json.Marshal(struct{ Request c.Request }{r})
		if e != nil {
			t.Fatal(e)
		}
		p, e := m.ExportedFunction("alloc").Call(ctx, uint64(len(wire)))
		if e != nil || len(p) == 0 || p[0] == 0 || !m.Memory().Write(uint32(p[0]), wire) {
			t.Fatal("guest input", e)
		}
		return m
	}
	for _, v := range vectors {
		m := prepare(v.Request)
		r, e := m.ExportedFunction("process").Call(ctx)
		if e != nil {
			t.Fatal(v.Name, e)
		}
		data, ok := m.Memory().Read(uint32(r[0]>>32), uint32(r[0]))
		if !ok {
			t.Fatal("output bounds")
		}
		var output struct {
			Result c.Result
			Error  string
		}
		if e = json.Unmarshal(data, &output); e != nil {
			t.Fatal(e)
		}
		if output.Error != "" || !reflect.DeepEqual(output.Result, v.Result) {
			t.Fatal(v.Name, "parity", output.Error)
		}
		if e = m.Close(ctx); e != nil {
			t.Fatal(e)
		}
	}
	r := requests()[11]
	r.Width, r.Height = 2000, 2000
	r.Layers[0].Placement = c.Placement{X: 1000, Y: 1000, Width: 1900, Height: 1900, Rotation: 17}
	m := prepare(r)
	callCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	timer := time.AfterFunc(10*time.Millisecond, cancel)
	defer timer.Stop()
	start := time.Now()
	_, e = m.ExportedFunction("process").Call(callCtx)
	if e == nil || callCtx.Err() != context.Canceled || !m.IsClosed() {
		t.Fatal("guest cancellation did not close instance", e)
	}
	if time.Since(start) > time.Second {
		t.Fatal("cancellation deadline")
	}
	m = prepare(vectors[0].Request)
	defer m.Close(ctx)
	if _, e = m.ExportedFunction("process").Call(ctx); e != nil {
		t.Fatal("recovery", e)
	}
	t.Logf("%d exact composition cases; in-flight cancellation and recovery pass", len(vectors))
}
