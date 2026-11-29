# ImageFX binary ABI v1/v2

A little-endian binary payload inside `extension-bytes-v1`. The guest has no imports.
A host creates a fresh instance, calls `alloc(length)`, writes the request to returned
memory, then calls `process(pointer,length)`. The i64 result packs pointer in the
high 32 bits and length in the low 32 bits. Validate ranges before reading. Memory
belongs to that instance; copy output before destroying it. One request is supported
per instance. No `free` or shared state survives invocation. A binary start section
initializes TinyGo automatically. Do not call the compiler `_initialize` export.

## Envelope

Version 1 has a 112-byte header. Version 2 has a 128-byte header and supports exact
53-bit signed origins. The v0.2.0 artifact accepts both; encoders use v1 when origins
fit signed 32 bits and v2 otherwise. Integers are unsigned 32-bit unless indicated.
All doubles are IEEE-754 binary64, little-endian. Finite physical/parameter values
are required by the operation planner. Seeds are unsigned 64-bit; JS uses BigInt.

| Offset | Field |
|---|---|
| 0 | Magic 0x31584649 (`IFX1`) |
| 4 | ABI version 1 or 2 |
| 8 | Header length 112 for v1; 128 for v2 |
| 12 | Direction: 0 request, 1 response |
| 16, 20 | Operation ID, operation version |
| 24 | Format: 1 RGBA8, 2 Gray8, 3 Transmission8, 4 Transmission1 |
| 28, 32, 36 | Width, height, pixel row stride in bytes |
| 40 | Support row stride; 0 when absent |
| 44, 48 | Exact pixel and support byte lengths |
| 52 | Parameter count (maximum 32) |
| 56 | Seed (u64) |
| 64, 68 | v1 origin X/Y (signed i32 pixels); reserved zero in v2 |
| 72, 80, 88 | DPI, physical width/height mm (f64) |
| 96, 100 | Opaque channel/pass tags |
| 104 | Status: request must be 0; response 0 success, 1 invalid, 2 unsupported, 3 budget |
| 108 | Request reserved 0; successful response effective cell pixels |
| 112, 120 | v2 only: origin X/Y (signed i64 pixels, constrained to ±(2^53−1)) |

The header is followed by parameter-count × 8 bytes of positional f64 parameters,
then pixel bytes, then support bytes. No trailing bytes are permitted. A failed
response is header-only, with direction 1 and a nonzero status; other identity fields
are zero. Allocation failure/traps/deadlines may instead surface as engine errors.
No partial output is published as success. Invalid/missing versions never fall back.

RGBA8 is row-major straight-alpha sRGB; Gray8 is positive gray; Transmission8 uses
0 opaque/255 clear; Transmission1 uses an unpacked byte 0/255 per pixel. RGBA operations accept RGBA8; transmission and gray operations reject incompatible
formats. Width/height must be
positive, width×height ≤40,000,000, stride ≥ width×channels, and pixel length must
equal stride×height. Optional support is one byte per pixel with its own stride and
exact stride×height length. Combined pixel/support length ≤256 MiB. All support
bytes and row padding are retained unchanged. Support magnitude has no weighting
meaning: zero is inactive and nonzero active. Operation output must retain shape,
source alpha (when applicable) and support. Parameters, seed and context are echoed
bit-for-bit. Successful responses change only direction, output format, effective
cell pixels and logical pixels.

## Operation semantics

ID 1/version 1 takes Gray8 and `[levels]`, an integer 2–16; returns Gray8. For a byte
v and n=levels−1, q=floor(v*n/255+0.5), result=floor(255*q/n+0.5). Integer arithmetic
implements these half-up steps exactly. Every logical pixel is transformed; support
is retained separately. Arbitrary int32 origins are valid. Effective cell pixels=1.

ID 1/version 2 has the same parameter and format contract. With two levels, first
replace byte `v` with `floor(255*(v/255)^0.75+0.5)`, then apply the version-1
quantizer. For 3–16 levels it is pixel-identical to version 1. This operation
version is independent of the wire header's coordinate encoding version.

ID 2/version 1 takes Transmission8 and `[grainMm]` in [0.05,2]; returns
Transmission1. Requires full-frame origin (0,0); arbitrary tiles are rejected. DPI
is finite and in (0,9600]; physical dimensions are finite and positive. Cell pixels
=max(1,floor(grainMm*DPI/25.4+0.5)); effective mm=cell pixels×25.4/DPI. Edge cells
use their actual pixel extents. Each cell's gray value is its pixel sum divided by
its actual pixel count×255 (float64). It is active if support is absent or any
member support byte is nonzero. Inactive cells output 0 and neither receive nor
propagate error. Active cells are processed left-to-right, top-to-bottom; threshold
is ≥0.5. Error weights are right 7/16, below-left 3/16, below 5/16, below-right 1/16,
only to active cells. Float64 operations preserve rounding between weighted error
and accumulation (no fused multiply-add). The cell result fills its actual extent;
there is no rescaling or wraparound at frame edges.

Operations 1/2 ignore Context.Seed and opaque channel/pass tags but preserve them.
Seeded catalog operations take an explicit uint32 parameter, matching saved recipes. Source orientation/color normalization,
coverage/exposure interpretation and application recipe bindings remain host policy.
The package supplies no source fetching, font, codec, print finishing or filesystem
capability to the guest.

## Catalog operations added in v0.2.0

The complete version-1 operation/parameter list is defined in ../catalog.go and
emitted to ../sdk/browser/operations.mjs by the guest build. IDs 1 and 2 retain their
original contracts. New IDs 3–21 are additive; wire-header v2 changes coordinate
encoding only. Operation ID 19 (woodcut) version 2 keeps the v1 parameter order,
contour and alpha behavior but replaces luminance `v` with
`floor(255*sqrt(v/255)+0.5)` before the existing tonal quantizer. Operation version
1 remains unchanged. Numeric enum mappings follow their declared order:
color-screen pattern continuous/dots/lines = 0/1/2, palette nearest/luminance = 0/1,
and distress light/dark = 0/1. Colors are integer RGB values 0x000000–0xffffff.
All boolean parameters are integer 0 or 1. Parameters never imply defaults.

Halftone takes lpi, phaseStart and phaseWeight; cell size uses nearest-even rounding
of DPI/lpi. The application computes phaseWeight directly as seconds/total, avoiding
phase-end subtraction drift. Cumulative/static schedules use the same kernel.
Color screens preserve Pillow 13.0.0 reduction, expanded bicubic forward rotation,
nearest-neighbor return rotation and centered cropping. The supporting license and
source attribution are in ../THIRD_PARTY.md. Planning accounts for expanded rasters.

RGBA operations keep source alpha and hidden RGB unchanged. Neighborhoods truncate
at true edges. Smoothing excludes RGB-distant neighbors and weights alpha; speckle
cleanup uses an alpha-weighted local mean. Contours use alpha-aware gradients and
stable maxima ties, then physical square strokes. Woodcut uses original-tone contours
before posterization. Palette ties select the earliest color. Grain/distress use
coordinate-hashed uint32 noise, floor division for negative origins, explicit seeds
and physical source scale; hatch/stipple similarly retain page anchoring. No ambient
RNG, tile-local origin or host-side algorithm substitution is permitted.

Full catalog semantics are qualified by testdata/catalog vectors derived from the
hash-verified frozen implementation, in addition to the original v1 vectors. Both
server and browser revalidate output identity, shape, support, alpha and format.
