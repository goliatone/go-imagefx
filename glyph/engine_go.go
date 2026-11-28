//go:build !tinygo

package glyph

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"sync"

	fx "github.com/goliatone/go-imagefx"
	"github.com/tetratelabs/wazero"
)

//go:embed artifact/glyph.wasm
var guest []byte
var engine struct {
	sync.Once
	runtime  wazero.Runtime
	compiled wazero.CompiledModule
	err      error
	ready    chan struct{}
}

// Render executes a fresh, import-free reactor. Cancellation closes the instance,
// including when a font is inside the TrueType hinting interpreter.
func Render(ctx context.Context, r Request, l fx.Limits) (Result, error) {
	if e := ctx.Err(); e != nil {
		return Result{}, e
	}
	l = bounded(l)
	n, e := validate(r, l)
	if e != nil {
		return Result{}, e
	}
	if r.Text == "" {
		return Result{WorkingBytes: n}, nil
	}
	engine.Do(func() {
		engine.ready = make(chan struct{})
		go func() {
			defer close(engine.ready)
			c := context.Background()
			engine.runtime = wazero.NewRuntimeWithConfig(c, wazero.NewRuntimeConfig().WithCloseOnContextDone(true).WithMemoryLimitPages(8192))
			engine.compiled, engine.err = engine.runtime.CompileModule(c, guest)
		}()
	})
	select {
	case <-ctx.Done():
		return Result{}, ctx.Err()
	case <-engine.ready:
	}
	if engine.err != nil {
		return Result{}, engine.err
	}
	input, e := json.Marshal(wire{r, l})
	if e != nil {
		return Result{}, e
	}
	m, e := engine.runtime.InstantiateModule(ctx, engine.compiled, wazero.NewModuleConfig().WithName(""))
	if e != nil {
		return Result{}, e
	}
	defer m.Close(context.Background())
	fail := func(e error) (Result, error) {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		return Result{}, fmt.Errorf("%w: glyph reactor: %v", fx.ErrInvalid, e)
	}
	if _, e = m.ExportedFunction("_initialize").Call(ctx); e != nil {
		return fail(e)
	}
	ptr, e := m.ExportedFunction("alloc").Call(ctx, uint64(len(input)))
	if e != nil {
		return fail(e)
	}
	if len(ptr) != 1 || ptr[0] == 0 || !m.Memory().Write(uint32(ptr[0]), input) {
		return Result{}, fx.ErrBudget
	}
	out, e := m.ExportedFunction("process").Call(ctx, ptr[0], uint64(len(input)))
	if e != nil {
		return fail(e)
	}
	if len(out) != 1 || uint32(out[0]) > 96<<20 {
		return Result{}, fx.ErrBudget
	}
	raw, ok := m.Memory().Read(uint32(out[0]>>32), uint32(out[0]))
	if !ok {
		return Result{}, fx.ErrInvalid
	}
	var v reply
	if e = json.Unmarshal(raw, &v); e != nil {
		return Result{}, fx.ErrInvalid
	}
	if v.Error != "" {
		if v.Error == fx.ErrBudget.Error() {
			return Result{}, fx.ErrBudget
		}
		return Result{}, fx.ErrInvalid
	}
	if e = ValidateResult(r, v.Result, l); e != nil {
		return Result{}, e
	}
	if e = ctx.Err(); e != nil {
		return Result{}, e
	}
	return v.Result, nil
}
