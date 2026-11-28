//go:build tinygo

// Qualification reactor only; not a production ABI or distribution artifact.
package main

import (
	"context"
	"encoding/json"
	"errors"
	fx "github.com/goliatone/go-imagefx"
	c "github.com/goliatone/go-imagefx/composition"
	"unsafe"
)

var input, output []byte

//go:wasmexport alloc
func alloc(n uint32) uint32 {
	if n == 0 || n > 16<<20 {
		return 0
	}
	input = make([]byte, n)
	return uint32(uintptr(unsafe.Pointer(&input[0])))
}

type request struct {
	Request     c.Request
	Limit       uint64
	CancelAfter int
}
type response struct {
	Result c.Result
	Error  string
}
type counted struct {
	context.Context
	left int
}

func (c *counted) Err() error {
	c.left--
	if c.left <= 0 {
		return context.Canceled
	}
	return nil
}

//go:wasmexport process
func process() uint64 {
	var r request
	var out response
	e := json.Unmarshal(input, &r)
	if e == nil {
		l := fx.DefaultLimits()
		if r.Limit > 0 {
			l.MaxWorkingBytes = r.Limit
		}
		var ctx context.Context = context.Background()
		if r.CancelAfter > 0 {
			ctx = &counted{ctx, r.CancelAfter}
		}
		out.Result, e = c.Render(ctx, r.Request, l)
	}
	if e != nil {
		switch {
		case errors.Is(e, fx.ErrBudget):
			out.Error = "budget"
		case errors.Is(e, context.Canceled):
			out.Error = "cancelled"
		case errors.Is(e, c.ErrOverlap):
			out.Error = "overlap"
		default:
			out.Error = "invalid"
		}
	}
	output, _ = json.Marshal(out)
	return uint64(uintptr(unsafe.Pointer(&output[0])))<<32 | uint64(len(output))
}
func main() {}
