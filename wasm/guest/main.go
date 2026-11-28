//go:build tinygo

package main

import (
	fx "github.com/goliatone/go-imagefx"
	"github.com/goliatone/go-imagefx/kernels"
	"github.com/goliatone/go-imagefx/wasm/abi"
	"unsafe"
)

var input []byte
var failure []byte

//go:wasmexport alloc
func alloc(size uint32) uint32 {
	if size < fx.HeaderBytes || uint64(size) > abi.MaxWireBytes {
		return 0
	}
	input = make([]byte, size)
	return uint32(uintptr(unsafe.Pointer(&input[0])))
}

//go:wasmexport process
func process(ptr, size uint32) uint64 {
	fail := func(err error) uint64 {
		failure = abi.Failure(err)
		return uint64(uintptr(unsafe.Pointer(&failure[0])))<<32 | uint64(len(failure))
	}
	if len(input) == 0 || ptr != uint32(uintptr(unsafe.Pointer(&input[0]))) || size != uint32(len(input)) {
		return fail(fx.ErrInvalid)
	}
	r, _, e := abi.Decode(input, false, fx.DefaultLimits())
	if e != nil {
		return fail(e)
	}
	p, e := fx.PlanRequest(r, fx.DefaultLimits())
	if e != nil {
		return fail(e)
	}
	if p.GuestBytes > 536870912 {
		return fail(fx.ErrBudget)
	}
	e = kernels.Apply(r, p, func() error { return nil })
	if e != nil {
		return fail(e)
	}
	abi.Success(input, p)
	return uint64(ptr)<<32 | uint64(size)
}
func main() {}
