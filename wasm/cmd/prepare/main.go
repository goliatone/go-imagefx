// This build-only tool gives the TinyGo reactor a binary start section so its
// runtime initialization runs identically in browsers and extension-bytes-v1.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	fx "github.com/goliatone/go-imagefx"
	"os"
	"path/filepath"
)

func read(b []byte, at *int) uint64 {
	v, n := binary.Uvarint(b[*at:])
	if n <= 0 {
		panic("bad wasm integer")
	}
	*at += n
	return v
}
func main() {
	if len(os.Args) != 3 {
		panic("usage: prepare raw.wasm imagefx.wasm")
	}
	b, e := os.ReadFile(os.Args[1])
	if e != nil {
		panic(e)
	}
	if len(b) < 8 || !bytes.Equal(b[:8], []byte{0, 97, 115, 109, 1, 0, 0, 0}) {
		panic("bad WASM")
	}
	type section struct {
		id  byte
		raw []byte
	}
	var sections []section
	found := false
	var index uint64
	for at := 8; at < len(b); {
		start := at
		id := b[at]
		at++
		size := int(read(b, &at))
		end := at + size
		if end > len(b) {
			panic("bad section")
		}
		if id == 8 {
			panic("unexpected existing start")
		}
		if id == 7 {
			p := at
			count := read(b, &p)
			for i := uint64(0); i < count; i++ {
				n := int(read(b, &p))
				name := string(b[p : p+n])
				p += n
				kind := b[p]
				p++
				idx := read(b, &p)
				if name == "_initialize" && kind == 0 {
					index = idx
					found = true
				}
			}
		}
		sections = append(sections, section{id, b[start:end]})
		at = end
	}
	if !found {
		panic("TinyGo _initialize export missing")
	}
	payload := binary.AppendUvarint(nil, index)
	start := append([]byte{8}, binary.AppendUvarint(nil, uint64(len(payload)))...)
	start = append(start, payload...)
	out := append([]byte{}, b[:8]...)
	inserted := false
	for _, s := range sections {
		if !inserted && s.id != 0 && s.id > 8 {
			out = append(out, start...)
			inserted = true
		}
		out = append(out, s.raw...)
	}
	if !inserted {
		out = append(out, start...)
	}
	if e = os.WriteFile(os.Args[2], out, 0644); e != nil {
		panic(e)
	}
	metadata := map[string]any{"id": "goliatone.imagefx", "version": "0.2.2", "sha256": fmt.Sprintf("%x", sha256.Sum256(out)), "bytes": len(out), "abi": "imagefx-binary-v2", "engineABI": "extension-bytes-v1", "entryPoint": "process", "memoryBytes": 536870912}
	raw, err := json.MarshalIndent(metadata, "", "  ")
	if err != nil {
		panic(err)
	}
	if err = os.WriteFile(filepath.Join(filepath.Dir(os.Args[2]), "artifact.json"), append(raw, '\n'), 0644); err != nil {
		panic(err)
	}
	ops, err := json.Marshal(fx.Descriptors())
	if err != nil {
		panic(err)
	}
	sdk := filepath.Join(filepath.Dir(os.Args[2]), "../sdk/browser/operations.mjs")
	if err = os.WriteFile(sdk, append(append([]byte("// Generated from Go descriptors by wasm/cmd/prepare; do not hand-edit.\nexport const operations = "), ops...), ';', '\n'), 0644); err != nil {
		panic(err)
	}
	fmt.Printf("Wrote %s (%d bytes)\n", os.Args[2], len(out))
}
