#!/bin/sh
# Build the qualified HEIF decoder without changing system libraries.
set -eu
prefix=${1:?usage: build-libheif.sh ABSOLUTE_INSTALL_PREFIX}
case "$prefix" in /*) ;; *) echo 'prefix must be absolute' >&2; exit 2;; esac
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT HUP INT TERM
curl -fsSL https://codeload.github.com/strukturag/libheif/tar.gz/refs/tags/v1.23.7 -o "$work/source.tar.gz"
printf '%s  %s\n' 90e389caad285ca4946461d56d1c115e56bcbb5141d9038050282af91064fbc7 "$work/source.tar.gz" | sha256sum -c -
tar -xzf "$work/source.tar.gz" -C "$work"
cmake -S "$work/libheif-1.23.7" -B "$work/build" \
  -DCMAKE_BUILD_TYPE=Release -DCMAKE_INSTALL_PREFIX="$prefix" -DCMAKE_INSTALL_LIBDIR=lib \
  -DBUILD_TESTING=OFF -DWITH_EXAMPLES=OFF -DENABLE_PLUGIN_LOADING=OFF \
  -DWITH_LIBDE265=ON -DWITH_LIBDE265_PLUGIN=OFF \
  -DWITH_AOM_DECODER_PLUGIN=OFF -DWITH_DAV1D_PLUGIN=OFF
cmake --build "$work/build" --parallel 4
cmake --install "$work/build"
