#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
# TinyGo 0.44.0 / LLVM 22.1.4; no WASI/JS imports, no scheduler or shared state.
raw=$(mktemp /tmp/imagefx-raw.XXXXXX)
trap 'rm -f "$raw" "$raw.wasm"' EXIT
tinygo build -target ./wasm/target.json -opt=2 -panic=trap -no-debug -o "$raw.wasm" ./wasm/guest
go run ./wasm/cmd/prepare "$raw.wasm" ./wasm/imagefx.wasm
