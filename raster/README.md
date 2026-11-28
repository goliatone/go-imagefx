# Native raster primitives

`raster` exposes owned packed Gray8/RGBA8 buffers, resampling, inverse affine
transforms, Gaussian blur, drawing, alpha composition and ordered hard mask strokes. It has no Studio, HTTP, filesystem or
extension-runtime dependency. The portable `go-imagefx` core and WASM guest do not
import this CGO package.

The selected Pillow 13.0.0 C primitives reproduce the frozen pixel arithmetic.
`upstream.json` records original source hashes; `LICENSE.pillow` retains the license.
Alterations: standalone standard-C platform declarations; per-invocation bounded
allocation instead of Python/Arrow/global-arena ownership; native failure returns;
no interpreter exceptions, GIL callbacks, shared arena or Python linking. The C
bridge owns intermediates and borrows pinned Go input/output byte arrays only
during synchronous calls; no pointer survives return. Identity resize
preserves hidden RGB; interpolated RGBA uses premultiplied alpha.
`AlphaComposite` implements the same seven-bit integer coefficients in Go and
checks cancellation by row. Drawing uses inclusive native rectangle, ellipse,
line and polygon rules; fractional resize boxes preserve fit/crop sampling.

Dimensions are limited to 40 million pixels and 32768 per edge. Mask strokes are
limited to 128 strokes, 8192 points and 80 million clipped work pixels. Operations
check context before and after native calls; callers must budget concurrent images.
Opaque native calls are synchronous, not preemptible. Long-running segmentation is
isolated separately in the application's killable native worker.

Build: CGO and a C compiler, currently qualified on macOS arm64. Tests consume
120 pinned reference vectors without Python. `testdata/capture.py` requires Pillow
13.0.0 only when intentionally generating additional oracles; it does not modify
T02 fixtures. Resources and notices travel with this package on extraction.
