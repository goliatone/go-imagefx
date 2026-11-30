package artifact

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed preview.wasm
var binary []byte

//go:embed compatibility.json
var compatibility []byte

// Compatible reports whether both guests match the recorded pair. Release
// verification rebuilds both artifacts to establish their source provenance.
func Compatible(effectSHA string) bool {
	var m struct {
		EffectSHA  string `json:"effectSHA256"`
		PreviewSHA string `json:"previewSHA256"`
	}
	return json.Unmarshal(compatibility, &m) == nil && m.EffectSHA == effectSHA && m.PreviewSHA == Digest()
}

func Bytes() []byte  { return append([]byte{}, binary...) }
func Digest() string { return fmt.Sprintf("%x", sha256.Sum256(binary)) }
func Info() map[string]any {
	return map[string]any{"id": "goliatone.imagefx.preview", "version": "0.1.0", "sha256": Digest(), "bytes": len(binary), "abi": "imagefx-preview-v1", "engineABI": "extension-bytes-v1", "entryPoint": "process", "memoryBytes": 536870912}
}
