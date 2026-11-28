# Portable geometry

CGO-free, deterministic Gray8/RGBA8 resize and inverse affine primitives for the
first T19 preview-composition slice. `Resize`, `ResizeBox` and `Affine` accept
`imagefx.Frame` and explicit `imagefx.Limits`. `Render` is their common entry point;
`Plan` exposes conservative working-byte admission without allocating images.

- Resize: nearest, Lanczos, bilinear, bicubic, box and Hamming.
- `Render` with `ResizeReducedOp`: integer box pre-reduction with gap 2, then
  interpolating resize. Partial blocks use the native float32-derived 24-bit
  reciprocal and fractional source bounds. Alpha conversion spans both stages;
  opaque RGBA skips conversion, preserving native reduction rounding.
- Fractional source crop boxes: all interpolating resize filters. Box coordinates
  retain the qualified native float32 precision before coefficient construction.
- Affine: nearest, bilinear and bicubic; inverse destination-to-source matrix,
  pixel-edge centers and zero/transparent outside pixels.
- Straight RGBA uses the reference integer premultiply/unpremultiply rules.
  Identity resize and nearest sampling preserve hidden RGB. Inputs may have padded
  strides; outputs are independently owned packed frames. Support planes are
  rejected rather than silently filtered: pass masks separately as Gray8 with the
  intended filter. No source or frame is retained or mutated.

The arithmetic is ported from the qualified Pillow 13.0.0 primitives recorded in
`../raster/upstream.json`; the Pillow license is retained here. Pass order,
22-bit coefficients, signed rounding, asymmetric edge handling and fused affine
interpolation match the frozen macOS arm64 reference. Explicit `math.FMA` makes
those rounding points portable; `math.Sincos` works with the production TinyGo
`wasm-unknown` target without libm imports. No pixel tolerance is used.

`Plan` checks shape, finite transforms, filter/format contracts, 32768-edge and
pixel limits, per-frame byte limits, and the sum of input, output, premultiplied
source, intermediate frames, coefficients and shared coefficient scratch before
allocation. Working storage is capped below 2 GiB for consistent 32-bit indexing.
The estimate counts backing-array lengths, not allocator rounding, Go runtime,
WASM runtime/linear-memory overhead or caller slice capacity. Callers must budget
those separately and admit simultaneous calls against an aggregate budget.

Cancellation is checked before allocation and throughout conversion, coefficient
construction and filtering (at most 256 inner-loop samples between checks).
Identity copies check by row, bounded to 128 KiB. Errors return an empty frame;
no partially computed output can be published. A synchronous WASM call cannot
receive a new browser message mid-call: worker integration must terminate the
worker on cancellation, as the existing effect-worker implementation does.

This slice does not replace the native renderer or production WASM/SPA artifact.
The adjacent [composition](../composition/README.md) package now supplies rotation,
normalized layer construction, tone/coverage/protection and page blending.
The [preview](../preview/README.md) guest integrates composition and finishing in
bounded workers, including final presentation and thumbnail pre-reduction.
Portable hinted glyph generation remains under T19. Go owns source normalization,
PNG transport, exports and fallback.

## Verification

From the repository root:

```sh
go test -race ./geometry ./raster
GEOMETRY_PARITY_VECTORS=/tmp/geometry-native.json \
  go test ./geometry -run TestNativeParity -count=1
tinygo build -target ./wasm/target.json -opt=2 -panic=trap -no-debug \
  -o /tmp/geometry.wasm ./geometry/testdata/guest
GEOMETRY_WASM_GUEST=/tmp/geometry.wasm \
  go test ./geometry -run TestWazeroGeometry -count=1 -v
node scripts/verify-geometry-wasm.mjs \
  /tmp/geometry.wasm /tmp/geometry-native.json /tmp/geometry-report.json
```

The qualification-only reactor is intentionally separate from the production ABI.
The verifier requires the checkout's Playwright/Chromium installation and uses
an isolated browser worker; it opens no application URL. It compares 120 unchanged
Pillow vectors plus 3,680 deterministic native cases in Node and Chromium, then
checks working limits, cancellation and fresh-instance recovery. Native tests also
exercise every cancellation checkpoint, real in-flight cancellation, padding,
input/output ownership and concurrent requests. The wazero check replays all
120 frozen vectors and cancels an executing large transform, then verifies
fresh-instance recovery. Frozen raster vectors live in
`../raster/testdata/vectors.json`; retain that corpus when extracting these tests.

T30's `TestPortablePresentationReference` adds thumbnail aspect fitting and reduced
resize cases across Gray8, opaque and translucent RGBA, thin images, large reduction
factors and partial blocks. The 688-case presentation corpus is qualified through
the preview guest in Go, Node, Chromium workers and wazero. Resource tests cover
every reduction cancellation checkpoint and exact/below-admission budgets.
