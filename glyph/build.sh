#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
tinygo build -target ./glyph/target.json -opt=2 -panic=trap -no-debug -o ./glyph/artifact/glyph.wasm ./glyph/guest
