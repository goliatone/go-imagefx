#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
tinygo build -target ./wasm/target.json -opt=2 -panic=trap -no-debug -o ./preview/artifact/preview.wasm ./preview/guest
