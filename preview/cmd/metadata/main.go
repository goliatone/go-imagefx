// Command metadata records the digests of the two supplied guest artifacts.
// Source provenance is verified by preview/check-reproducible.sh.
package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
)

func main() {
	effect, e := os.ReadFile("wasm/imagefx.wasm")
	if e != nil {
		panic(e)
	}
	preview, e := os.ReadFile("preview/artifact/preview.wasm")
	if e != nil {
		panic(e)
	}
	data := map[string]string{"effectSHA256": fmt.Sprintf("%x", sha256.Sum256(effect)), "previewSHA256": fmt.Sprintf("%x", sha256.Sum256(preview))}
	b, e := json.MarshalIndent(data, "", "  ")
	if e != nil {
		panic(e)
	}
	if e = os.WriteFile("preview/artifact/compatibility.json", append(b, '\n'), 0644); e != nil {
		panic(e)
	}
}
