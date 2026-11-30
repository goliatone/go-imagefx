#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
# Build both guests from the same source tree before recording their pair.
GOWORK=off sh ./wasm/build.sh
GOWORK=off tinygo build -target ./wasm/target.json -opt=2 -panic=trap -no-debug -o ./preview/artifact/preview.wasm ./preview/guest
GOWORK=off go run ./preview/cmd/metadata
