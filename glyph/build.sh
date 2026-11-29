#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
# The linked name section contains unstable LLVM-generated symbol suffixes.
# Pin the toolchain and omit only that optional section; runtime sections and
# the producer/target metadata remain untouched.
export GOTOOLCHAIN=go1.27.3 GOWORK=off
case "$(tinygo version)" in
  'tinygo version 0.44.0 '*'(using go version go1.27.3 and LLVM version 22.1.4)') ;;
  *) echo 'glyph build requires TinyGo 0.44.0, Go 1.27.3 and LLVM 22.1.4' >&2; exit 1 ;;
esac
output=${1:-./glyph/artifact/glyph.wasm}
raw=$(mktemp "${TMPDIR:-/tmp}/glyph-raw.XXXXXX")
trap 'rm -f "$raw"' EXIT HUP INT TERM
tinygo build -target ./glyph/target.json -opt=2 -panic=trap -no-debug -trimpath -o "$raw" ./glyph/guest
go run ./glyph/cmd/stripname "$raw" "$output"
