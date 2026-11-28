//go:build tinygo

// Qualification-only reactor. This is not the production imagefx ABI.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"unsafe"

	fx "github.com/goliatone/go-imagefx"
	g "github.com/goliatone/go-imagefx/geometry"
)

var input, output []byte

//go:wasmexport alloc
func alloc(size uint32) uint32 {
	if size == 0 || size > 8<<20 {
		return 0
	}
	input = make([]byte, size)
	return uint32(uintptr(unsafe.Pointer(&input[0])))
}

type request struct {
	Frame       fx.Frame
	Request     g.Request
	Limit       uint64
	CancelAfter int
}
type result struct {
	Pixels []byte
	Error  string
	Plan   g.MemoryPlan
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
	var out fx.Frame
	var e error
	var plan g.MemoryPlan
	e = json.Unmarshal(input, &r)
	if e == nil {
		l := fx.DefaultLimits()
		if r.Limit != 0 {
			l.MaxWorkingBytes = r.Limit
		}
		plan, e = g.Plan(r.Frame, r.Request, l)
		if e == nil {
			var ctx context.Context = context.Background()
			if r.CancelAfter > 0 {
				ctx = &counted{ctx, r.CancelAfter}
			}
			out, e = g.Render(ctx, r.Frame, r.Request, l)
		}
	}
	response := result{Pixels: out.Pixels, Plan: plan}
	if e != nil {
		switch {
		case errors.Is(e, fx.ErrBudget):
			response.Error = "budget"
		case errors.Is(e, context.Canceled):
			response.Error = "cancelled"
		default:
			response.Error = "invalid"
		}
	}
	output, _ = json.Marshal(response)
	return uint64(uintptr(unsafe.Pointer(&output[0])))<<32 | uint64(len(output))
}
func main() {}
