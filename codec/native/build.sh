#!/bin/sh
# Build the encoder dependency independently of the application working directory.
set -eu
prefix=${1:?usage: build.sh ABSOLUTE_INSTALL_PREFIX}
case "$prefix" in /*) ;; *) echo 'prefix must be absolute' >&2; exit 2;; esac
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT HUP INT TERM
curl -fL https://github.com/zlib-ng/zlib-ng/archive/refs/tags/2.3.3.tar.gz -o "$work/source.tar.gz"
actual=$(shasum -a 256 "$work/source.tar.gz" | cut -d ' ' -f 1)
[ "$actual" = f9c65aa9c852eb8255b636fd9f07ce1c406f061ec19a2e7d508b318ca0c907d1 ] || { echo 'source checksum mismatch' >&2; exit 1; }
tar -xzf "$work/source.tar.gz" -C "$work"
cmake -S "$work/zlib-ng-2.3.3" -B "$work/build" -DZLIB_COMPAT=OFF -DZLIB_ENABLE_TESTS=OFF -DBUILD_SHARED_LIBS=OFF -DCMAKE_BUILD_TYPE=Release -DCMAKE_INSTALL_PREFIX="$prefix"
cmake --build "$work/build" --parallel 4
cmake --install "$work/build"
mkdir -p "$prefix/share/licenses/zlib-ng"
cp "$work/zlib-ng-2.3.3/LICENSE.md" "$prefix/share/licenses/zlib-ng/LICENSE.md"
