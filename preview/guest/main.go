//go:build tinygo

package main

import (
	"context"
	p "github.com/goliatone/go-imagefx/preview"
	"unsafe"
)

var input, output []byte

//go:wasmexport alloc
func alloc(n uint32) uint32 {
	if n == 0 || n > p.MaxWire {
		return 0
	}
	input = make([]byte, n)
	return uint32(uintptr(unsafe.Pointer(&input[0])))
}

//go:wasmexport process
func process(ptr, n uint32) uint64 {
	if len(input) == 0 || n != uint32(len(input)) || ptr != uint32(uintptr(unsafe.Pointer(&input[0]))) {
		return 0
	}
	output = p.Process(context.Background(), input)
	return uint64(uintptr(unsafe.Pointer(&output[0])))<<32 | uint64(len(output))
}
func main() {}
