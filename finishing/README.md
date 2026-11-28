# Portable treatment finishing and simulation

`Render(ctx, Request, imagefx.Limits)` operates on Gray8 transmission films and
returns independently owned packed frames. Inputs can have padded rows. No input
is mutated; support planes on consumed inputs are rejected. `PlanRequest` validates shapes, formats,
finite positive exposure durations, at most 16 passes, output dimensions and a
conservative aggregate allocation budget before any raster allocation.

- `finish`: optional support multiplication and opening clip (separate integer
  floors), horizontal mirror and polarity inversion, in that order. Input masks
  use unmirrored coordinates. Optional `Cover` clears the output `Box` afterwards.
- `cover`: the same operations, used for label exclusion in positive simulation.
- `over`: layer transmission plus underlying transmission weighted by
  `255-max(coverage,layer transmission)`; native integer floor and saturation.
- `prepare`: multiply `Coverage` by `Clip`, then weight `Image` by that result
  using separate integer floors. `Detail` is binary support from protected coverage.
- `regions`: update the region IDs in `Image` using `Coverage` and `RegionID`
  (1–254). Opaque coverage replaces ownership; translucent coverage across different
  owners becomes mixed (255). Zero coverage retains ownership. `Detail` is a packed
  256×1 Gray8 presence table with 255 for IDs present in the final image; it is rebuilt
  on each call, so replacing a mixed region removes its stale presence flag.
- `select`: replace `Image` with `Other` only where region IDs in `Coverage` equal
  `RegionID`. Regions 0 and 255 remain untouched.
- `mix`: rounded alpha interpolation of `Other` over `Image` using `Coverage`;
  this differs from both transmission-over and coverage-weighted page assembly.
- `occupy`: reject any nonzero overlap of `Image` and `Coverage`; otherwise return
  their maximum. `ErrOverlap` returns no pixels, even when detected late.
- `max`: pixelwise maximum of `Image` and `Other`, used for disjoint test films.
  `Coverage` is unused and is not read or included in the working budget.
- `fill`: allocate `Width`×`Height` Gray8 pixels set to `Value` (0–255).
  `Image` and `Coverage` are unused and are not read or charged to the budget.
- `safe`: retain `Image` only where `Coverage` is exactly 255, otherwise clear to 0.
- `clear`: set `Image` to 255 where `Coverage` is zero, retaining other pixels.
- `inspect`: composite RGBA onto white, optionally apply the native selection tint
  using `Coverage`, crop native `Box` into `Detail`, and Lanczos-resize the page.
- `film-preview`: crop Gray8 native detail and nearest-resize the page.
- `overlay`: resize Gray8 coverage with Lanczos and apply the pink selection tint;
  `Fill` selects nearest sampling and the rounded amber ink-saving alpha instead.
- `thumbnail`: fit Gray8/RGBA8 within maximum edge `Value` (1–32768), without
  enlargement, using the native aspect-error tie rule and gap-2 integer reduction
  before Lanczos. Partial edge blocks and opaque/translucent alpha remain exact.
- `dose`: each film is Box-resized for the page and cropped at native resolution
  for detail. Exposure weights accumulate in pass order with explicit fused
  arithmetic; rounded dose selects the blue or positive print palette.
- `color`: native-resolution subtractive tint multiplication precedes Box
  reduction. Detail retains the native pixels and zero-padding outside the page.

`Width/Height` are fill or preview output dimensions; `Box` is a half-open native-pixel
rectangle. Tints are RGB bytes. Dose films must be physical transmission masks,
not ink-saving guide patterns. The composition package paints registration artwork,
normalized glyph stencils and ink-saving guides. Source normalization, planning,
hinted glyph generation and export orchestration belong to the application.

Every pixel/filter pass checks cancellation. Failure returns an empty result.
`WorkingBytes` counts input, output, float64 dose accumulation, geometry scratch
and intermediates conservatively, including retired buffers. Color geometry uses
an upper bound covering native/output planes and Box coefficients; it need not be
minimal. Runtime/allocator overhead and concurrent calls are host responsibilities.

Qualification: `go test -race ./finishing`. With native libraries
configured, run `FINISHING_REFERENCE_VECTORS=/tmp/finishing.json go test
./internal/studio -run TestPortableFinishingReference -count=1 -v`; the generated
640-case corpus is replayed by the separate preview guest and
`scripts/verify-preview-wasm.mjs`. Frozen complete-preview cases are checked by
`TestPortablePreviewDocumentReference`. No tolerance or oracle regeneration.

T28 adds 560 native mixed-join/region cases, including padded inputs and exact
presence tables. Generate them with `T28_REFERENCE_VECTORS=/tmp/regions.json go test
./internal/studio -run TestPortableRegionReference -count=1 -v`; pass that file to
the same preview verifier. `TestPortableMixedFilmReference` compares complete
mixed/test/recipe Film paths and their errors through the validated portable wire.
Unit tests cover every cancellation checkpoint, exact/insufficient memory budgets,
pre-allocation rejection, input ownership, region replacement and late overlap.

T30 adds 688 exact presentation/thumbnail vectors. Generate with
`T30_REFERENCE_VECTORS=/tmp/presentation.json go test ./internal/studio -run
TestPortablePresentationReference -count=1 -v` in the native library environment.
The preview verifier replays these as finishing requests. Native-resolution detail
crops retain zero padding (including alpha) outside the source; PNG serialization
and public response metadata remain host adapters.
