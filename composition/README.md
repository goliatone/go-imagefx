# Portable page composition

CGO-free page raster construction over `geometry`, qualified against the native
Pillow-derived renderer. `Render(ctx, Request, imagefx.Limits)` accepts normalized
Gray8/RGBA8 frames and explicit pixel-space geometry. Inputs may have padded rows;
outputs are packed, independently owned frames. Input support planes are rejected;
pass masks as separate Gray8 frames. No input pixels are modified or retained.

Operations cover quarter/arbitrary rotation, placement, luminance/channel
extraction, ordered contrast/gamma, mask multiplication, binary support, protection,
Gaussian feathering, min/max morphology, straight-alpha blending, layers and pages.
Layer fitting supports crop, contain and stretch. Masks support all/rectangle/
ellipse/decoded image, ordered keep/erase strokes, signed expansion on an optional
reduced grid and feathering. Placement coordinates are the image center; mask
placement and stroke coordinates have already been resolved into page pixels.
Use `Tone{Contrast: 1, Gamma: 1}` for an explicit identity tone, or omit tones.
Compiled Gray8 `Input.Effects` execute in order after tone and before inversion
and placement. `Dimensions` resolves the fitted working grid without allocation;
the host uses that grid to compile `EffectContext`. Recipe parsing stays outside
the package. All operations are validated before raster work.

`Layer.Values` is unweighted exposure; `Layer.Coverage` includes alpha, mask and
protection. `Page.Values` includes coverage. Pages blend layers in input order
using the native integer dose/coverage rule, then apply page protection and derive
binary support. `Input.Clip` applies only during page blending, separately to dose
and coverage; this preserves the native two rounding steps. `RejectOverlap`
rejects overlapping nonzero coverage before page protection. Optional `Original`
retains straight RGBA source alpha independently of selection/protection/clip,
matching the native inspection plane. It uses a separate RGBA blend rule.

`assemble` accepts an optional `Base` page and ordered `Parts` containing rendered
layers. `Part.Weighted` distinguishes page dose from unweighted layer exposure.
Part clips multiply dose and coverage separately; they do not clip inspection RGBA.
After blending, assembly applies border protection and a decoded annotation mask,
then rebuilds support from coverage (any supplied base support is not reused).
`PageClip` multiplies dose, coverage and support; `CoverageClip` then affects only
coverage. Apply these final controls once after incremental part assembly.

`paint` copies `Image` or fills a blank canvas with `Background`, then applies
ordered marks: inclusive rectangle/ellipse/line, half-open box, triangle/quad
polygon, clipped paste, or monochrome stencil (overwrite with `Ink` where nonzero).
Coordinates are pixels and truncate toward zero. `quarter` rotates Gray8 by 90°.
`ink` prepares diagonal/crosshatch guides from resolved pixel radii and spacing;
`Detail` is the fill mask and `Counts` contains black/fill/saved pixel totals.
Mirroring and the native erosion border rule are preserved. Physical metrics,
font layout and FreeType glyph generation remain host inputs.

## Bounds and cancellation

One invocation charges all input byte lengths, stroke/tone metadata and every
intermediate image or variable scratch allocation before that allocation occurs.
The cumulative charge deliberately includes retired intermediates, so it is a
conservative bound on logical working buffers. `Result.WorkingBytes` reports that
charge on success. It excludes allocator rounding, fixed stack/runtime overhead,
caller slice capacity and WASM serialization/linear-memory overhead. The host
must budget those and concurrent calls separately. Geometry is bounded to 32768
per edge and working storage below 2 GiB; explicit limits can be smaller.
Each compiled effect additionally reserves its full kernel working plan, including
the kernel's conservative transport/runtime allowance, in the same cumulative budget.

All layer inputs are validated before composing. Cancellation is checked before
allocations and throughout pixel, stroke and filtering work. Any error returns an
empty `Result`, including cancellation or budget exhaustion midway through a page.
A synchronous browser WASM call cannot receive a new message during computation;
the preview worker integration terminates its worker on cancellation. Embedded
wazero tests also exercise actual context cancellation of an executing guest.

## Qualification

From the repository root, with the native libraries configured as for Studio:

```sh
PKG_CONFIG_PATH="$PWD/tmp/go-native/lib/pkgconfig" \
  COMPOSITION_REFERENCE_VECTORS=/tmp/composition-native.json \
  go test ./internal/studio -run TestPortableCompositionReference -count=1 -v
go test -race ./composition ./geometry
tinygo build -target ./wasm/target.json -opt=2 -panic=trap -no-debug \
  -o /tmp/composition.wasm ./composition/testdata/guest
COMPOSITION_WASM_GUEST=/tmp/composition.wasm \
  COMPOSITION_REFERENCE_VECTORS=/tmp/composition-native.json \
  go test ./composition -run TestWazeroComposition -count=1 -v
node scripts/verify-composition-wasm.mjs /tmp/composition.wasm \
  /tmp/composition-native.json /tmp/composition-report.json
```

The differential corpus includes 42 unchanged frozen layers, 42 selections,
four independent native blends, two complete native sheet compositions and
1,520 deterministic primitive cases. Every frame and pixel must match exactly in
Go, Node, an isolated Chromium worker and wazero. The fixture adapter resolves
Studio units and source edits outside the portable package. Tests cover all
cooperative cancellation checkpoints, exact/insufficient budgets, admission before
allocation, padded inputs, concurrent ownership and fresh-instance recovery.

T27 adds 174 native channel-effect comparisons and 80 native page-assembly cases.
Generate these with `T27_REFERENCE_VECTORS=/tmp/channel-assembly.json` and
`go test ./internal/studio -run TestPortableChannelAndAssemblyReference -count=1 -v`
using the native library environment above. The preview verifier accepts these
vectors with a third argument of `Composition`.

T29 adds 704 exact native mark, polygon, box, paste, normalized glyph and ink cases.
Generate them with `T29_REFERENCE_VECTORS=/tmp/decoration.json` and
`go test ./internal/studio -run TestPortableDecorationReference -count=1 -v`.
`TestPortableDecorationFrozen` also retains 64 decoration/label oracle cases.

This is the T19 composition API, separate from the production effect ABI.
Source decoding/normalization, document/layout resolution, effect recipe compilation
and hinted glyph generation remain outside this package. Adjacent `finishing`
and `preview` packages supply finishing, simulation and bounded worker integration.
Native exports, fallback and deployed bundles remain unchanged.

The altered Go arithmetic follows qualified Pillow 13.0.0 `Image.py`,
`ImageEnhance.py`, `Draw.c`, `BoxBlur.c`, `AlphaComposite.c` and `Convert.c`, plus
Studio's established coverage rules. See `../raster/upstream.json` and the retained
`LICENSE.pillow`. Explicit fused operations and float32 rounding preserve the
qualified macOS arm64 reference across native Go and WASM; no tolerance is used.
