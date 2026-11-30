# Native image codecs and deterministic encoding

This optional CGO package normalizes encoded sources to oriented straight sRGB
RGBA8, reports whether an ICC profile was present, and emits PNG/JPEG bytes. It is
independent of Studio services and is not imported by the WASM guest.

Qualified native libraries: libjpeg-turbo 3.2.1, libheif 1.23.7, Little CMS 2.19,
libwebp 1.6.0 and libtiff 4.7.2. Resolve these through their pkg-config files. PNG
mask/retouch identities require **zlib-ng 2.3.3**, the frozen Pillow wheel's encoder;
plain Go zlib or system zlib does not establish byte parity. Its non-compat API
avoids collisions with libraries that use system zlib. Build the pinned static
library without installing anything globally:

```sh
codec/native/build.sh "$PWD/tmp/go-native"
export PKG_CONFIG_PATH="$PWD/tmp/go-native/lib/pkgconfig${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}"
go test ./codec ./raster
go build -o /tmp/studio ./cmd/studio
```

The release task uses Go’s `PKG_CONFIG` executable, automatically builds this local prefix when needed, and repairs stale or incomplete local installations. `./taskfile release:check` runs its checks without publishing. An externally configured zlib-ng must be version 2.3.3.

The build script is package-owned, takes an absolute prefix, verifies the source
archive SHA-256, and works outside the application directory. The prefix and native
compiler/pkg-config dependencies must be supplied when extracting this package.
Runtime packaging and cross-platform qualification belong to the final integration
slice; the development build uses the local native library installation.

`PNGWithOptions` adds bilevel packing, physical DPI and sorted Latin-1 text chunks
for deterministic film/metadata encoding. `Decode` returns independent Go-owned
pixels; encoded input is never mutated.
Dimensions are checked before pixel allocation. ICC work uses an invocation-local
Little CMS context. Context is checked before/after opaque native calls; segmentation
uses a separate killable provider. No runtime operation starts Python.

The default PNG filter selection is adapted from Pillow 13.0.0 `ZipEncode.c`;
see `LICENSE.pillow` and https://github.com/python-pillow/Pillow/blob/13.0.0/src/libImaging/ZipEncode.c.
Tests include 57 reference-exact source/EXIF/ICC cases, four explicit TIFF
orientation checks and nine byte-exact PNG cases, including
multiple IDAT chunks. `testdata/capture.py NEW_DIRECTORY` generates development
oracles from hash-verified T02 source and pinned Python libraries; normal Go tests
consume saved bytes only. Run `testdata/capture_tiff.py NEW_DIRECTORY` after
`capture.py` for TIFF layouts. Generated ICC profiles contain creation timestamps,
so their encoded hashes can vary while normalized pixels remain identical.

`testdata/legacy-tiff.json` records a reference-loader defect for uncompressed
RGBA TIFF orientation 5–8: Pillow 13 mmap loading uses incorrect dimensions.
These supplemental cases use explicit source-coordinate transposes; they do not
change T02 artifacts or numerical tolerances. Other frozen format cases remain exact.

`testdata/regressions.json` adds all eight HEIF orientations and little-/big-endian
BigTIFF. HEIF container orientation is applied once by libheif; its descriptive
EXIF orientation is not replayed. BigTIFF shares the existing native TIFF decoder
and size limits. Generate these additional fixtures with
`testdata/capture_regressions.py NEW_DIRECTORY`. Pillow 13 cannot open the
big-endian BigTIFF fixture; its pixels come from the identical little-endian
reference raster. The earlier TIFF orientation exclusions remain unchanged.

The application HTTP regression test also checks imported and pre-existing
sources against these pixels. After packaging, run
`.venv/bin/python scripts/verify-codec-runtime.py BUNDLE REPORT.json` from the
application repository to compare source/import pixels, previews and exported
films with reference-normalized PNGs on disposable data and an ephemeral port.
The Go subprocess runs with an executable allowlist that denies interpreters.
