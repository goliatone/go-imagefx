package preview_test

import (
	"context"
	"encoding/json"
	"errors"
	fx "github.com/goliatone/go-imagefx"
	c "github.com/goliatone/go-imagefx/composition"
	f "github.com/goliatone/go-imagefx/finishing"
	g "github.com/goliatone/go-imagefx/glyph"
	p "github.com/goliatone/go-imagefx/preview"
	a "github.com/goliatone/go-imagefx/preview/artifact"
	"github.com/tetratelabs/wazero"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestGuestParity(t *testing.T) {
	ctx := context.Background()
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithCloseOnContextDone(true).WithMemoryLimitPages(8192))
	defer rt.Close(ctx)
	compiled, e := rt.CompileModule(ctx, a.Bytes())
	if e != nil {
		t.Fatal(e)
	}
	defer compiled.Close(ctx)
	type vector struct {
		Name    string
		Request p.Request
		Result  p.Response
	}
	var vectors []vector
	if path := os.Getenv("FINISHING_REFERENCE_VECTORS"); path != "" {
		raw, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		var v []struct {
			Name    string
			Request f.Request
			Result  f.Result
		}
		if e = json.Unmarshal(raw, &v); e != nil {
			t.Fatal(e)
		}
		for _, v := range v {
			r := v.Request
			vectors = append(vectors, vector{v.Name, p.Request{Version: 1, Finishing: &r}, p.Response{Version: 1, Finishing: v.Result}})
		}
	}
	if path := os.Getenv("COMPOSITION_REFERENCE_VECTORS"); path != "" {
		raw, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		var v []struct {
			Name    string
			Request c.Request
			Result  c.Result
		}
		if e = json.Unmarshal(raw, &v); e != nil {
			t.Fatal(e)
		}
		for _, v := range v {
			r := v.Request
			vectors = append(vectors, vector{v.Name, p.Request{Version: 1, Composition: &r}, p.Response{Version: 1, Composition: v.Result}})
		}
	}
	if path := os.Getenv("GLYPH_REFERENCE_VECTORS"); path != "" {
		raw, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		var rows []struct {
			Name    string
			Request g.Request
			Result  g.Result
		}
		if e = json.Unmarshal(raw, &rows); e != nil {
			t.Fatal(e)
		}
		for _, v := range rows {
			r := v.Request
			vectors = append(vectors, vector{v.Name, p.Request{Version: 1, Glyph: &r}, p.Response{Version: 1, Glyph: v.Result}})
		}
	}
	if len(vectors) == 0 {
		t.Skip("supply finishing/composition native vectors")
	}
	exact, rejected, wireRejected := 0, 0, 0
	call := func(v vector, cancel bool) {
		t.Helper()
		m, e := rt.InstantiateModule(ctx, compiled, wazero.NewModuleConfig().WithName(""))
		if e != nil {
			t.Fatal(e)
		}
		defer m.Close(ctx)
		if _, e = m.ExportedFunction("_initialize").Call(ctx); e != nil {
			t.Fatal(e)
		}
		input, e := p.Encode(v.Request)
		if errors.Is(e, fx.ErrBudget) {
			wireRejected++
			return
		}
		if e != nil {
			t.Fatal(v.Name, e)
		}
		ptr, e := m.ExportedFunction("alloc").Call(ctx, uint64(len(input)))
		if e != nil || ptr[0] == 0 {
			t.Fatal(e)
		}
		m.Memory().Write(uint32(ptr[0]), input)
		run, stop := context.WithCancel(ctx)
		defer stop()
		if cancel {
			timer := time.AfterFunc(time.Millisecond, stop)
			defer timer.Stop()
		}
		out, e := m.ExportedFunction("process").Call(run, ptr[0], uint64(len(input)))
		if cancel {
			if e == nil || !m.IsClosed() {
				t.Fatal("actual cancellation", e)
			}
			return
		}
		if e != nil {
			t.Fatal(v.Name, e)
		}
		raw, ok := m.Memory().Read(uint32(out[0]>>32), uint32(out[0]))
		if !ok {
			t.Fatal("output bounds")
		}
		var got p.Response
		if e = json.Unmarshal(raw, &got); e != nil {
			t.Fatal(e)
		}
		if v.Result.Composition.WorkingBytes > p.MaxWorking || v.Result.Finishing.WorkingBytes > p.MaxWorking {
			v.Result = p.Response{Version: 1, Error: fx.ErrBudget.Error()}
			rejected++
		} else {
			exact++
		}
		v.Result.Identity = p.Identity(input)
		if !reflect.DeepEqual(got, v.Result) {
			t.Fatal(v.Name, "guest parity", got.Error)
		}
	}
	for _, v := range vectors {
		call(v, false)
	}
	t.Logf("%d corpus cases: %d exact outputs, %d working-budget rejections, %d wire-budget rejections", len(vectors), exact, rejected, wireRejected)
	for _, v := range vectors {
		if v.Request.Finishing != nil && v.Request.Finishing.Operation == "dose" {
			r := *v.Request.Finishing
			r.Width, r.Height = 1000, 1000
			v.Request.Finishing = &r
			call(v, true)
			break
		}
	}
	// Interrupt a new region/join-stage plane allocation and pixel pass as well.
	call(vector{Name: "cancel-fill", Request: p.Request{Version: 1, Finishing: &f.Request{Operation: "fill", Width: 3000, Height: 3000, Value: 255}}}, true)
	for _, v := range vectors {
		if v.Request.Glyph != nil {
			r := *v.Request.Glyph
			r.Text = strings.Repeat("W", 4096)
			r.Mode = 0
			v.Request.Glyph = &r
			call(v, true)
			break
		}
	}
	call(vectors[0], false)
	t.Log("actual guest cancellation and fresh-instance recovery pass")
}
