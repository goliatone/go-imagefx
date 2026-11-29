#!/bin/sh
# Compare two clean invocations with the checked-in guest, without modifying it.
set -eu
cd "$(dirname "$0")/.."
work=$(mktemp -d "${TMPDIR:-/tmp}/glyph-repro.XXXXXX")
trap 'rm -rf "$work"' EXIT HUP INT TERM
sh glyph/build.sh "$work/first.wasm"
sh glyph/build.sh "$work/second.wasm"
cmp "$work/first.wasm" "$work/second.wasm"
cmp "$work/first.wasm" glyph/artifact/glyph.wasm
printf '%s\n' 'Glyph guest builds reproducibly and matches the checked-in artifact.'
