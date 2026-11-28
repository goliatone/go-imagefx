package artifact

import (
	"crypto/sha256"
	_ "embed"
	"fmt"
)

//go:embed preview.wasm
var binary []byte

func Bytes() []byte  { return append([]byte{}, binary...) }
func Digest() string { return fmt.Sprintf("%x", sha256.Sum256(binary)) }
func Info() map[string]any {
	return map[string]any{"id": "goliatone.imagefx.preview", "version": "0.1.0", "sha256": Digest(), "bytes": len(binary), "abi": "imagefx-preview-v1", "engineABI": "extension-bytes-v1", "entryPoint": "process", "memoryBytes": 536870912}
}
