// stripname removes the optional, nondeterministic WebAssembly name section.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
)

var wasmHeader = []byte{0, 'a', 's', 'm', 1, 0, 0, 0}

func stripName(src []byte) ([]byte, error) {
	if len(src) < len(wasmHeader) || !bytes.Equal(src[:8], wasmHeader) {
		return nil, fmt.Errorf("invalid WebAssembly header")
	}
	out := append([]byte(nil), src[:8]...)
	for offset := 8; offset < len(src); {
		start := offset
		id := src[offset]
		offset++
		size, n := binary.Uvarint(src[offset:])
		if n <= 0 {
			return nil, fmt.Errorf("invalid section size")
		}
		offset += n
		if size > uint64(len(src)-offset) {
			return nil, fmt.Errorf("truncated section")
		}
		end := offset + int(size)
		if id == 0 {
			length, n := binary.Uvarint(src[offset:end])
			if n <= 0 || length > uint64(end-offset-n) {
				return nil, fmt.Errorf("invalid custom section name")
			}
			name := src[offset+n : offset+n+int(length)]
			if string(name) == "name" {
				offset = end
				continue
			}
		}
		out = append(out, src[start:end]...)
		offset = end
	}
	return out, nil
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: stripname input.wasm output.wasm")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(input, output string) error {
	data, err := os.ReadFile(input)
	if err != nil {
		return err
	}
	data, err = stripName(data)
	if err != nil {
		return err
	}
	return os.WriteFile(output, data, 0644)
}
