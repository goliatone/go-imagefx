#!/bin/sh
# Verify source and the checked-in artifacts in an isolated build, without
# changing the working tree. Ignore only TinyGo's unstable name custom section.
set -eu
cd "$(dirname "$0")/.."
root=$(pwd)
export GOTOOLCHAIN=go1.27.3 GOWORK=off
case "$(tinygo version)" in
  'tinygo version 0.44.0 '*'(using go version go1.27.3 and LLVM version 22.1.4)') ;;
  *) echo 'guest verification requires TinyGo 0.44.0, Go 1.27.3 and LLVM 22.1.4' >&2; exit 1 ;;
esac
tmp=$(mktemp -d "${TMPDIR:-/tmp}/imagefx-guests.XXXXXX")
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
mkdir "$tmp/source"
tar -C "$root" --exclude=.git -cf - . | tar -C "$tmp/source" -xf -
(cd "$tmp/source" && sh preview/build.sh)
cmp "$root/wasm/imagefx.wasm" "$tmp/source/wasm/imagefx.wasm" || { echo 'effect guest is stale' >&2; exit 1; }
cmp "$root/wasm/artifact.json" "$tmp/source/wasm/artifact.json" || { echo 'effect manifest is stale' >&2; exit 1; }
cmp "$root/sdk/browser/operations.mjs" "$tmp/source/sdk/browser/operations.mjs" || { echo 'SDK descriptors are stale' >&2; exit 1; }
go run ./glyph/cmd/stripname "$root/preview/artifact/preview.wasm" "$tmp/preview-current.wasm"
go run ./glyph/cmd/stripname "$tmp/source/preview/artifact/preview.wasm" "$tmp/preview-rebuilt.wasm"
cmp "$tmp/preview-current.wasm" "$tmp/preview-rebuilt.wasm" || { echo 'preview guest is stale' >&2; exit 1; }
go test ./preview/artifact -run '^TestCompatibilityBindsBothGuests$' -count=1
printf '%s\n' 'Both guests and SDK match the current sources; their recorded pair matches.'
