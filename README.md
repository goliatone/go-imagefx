# go-imagefx

Portable raster contracts, deterministic kernels and a shared server/browser WASM
artifact. The core depends only on the Go standard library. `kernels` implements
the core executor; `wasm` adapts the same kernels through `go-extension`. No Studio,
admin, command, storage, codec or print-policy dependency belongs here.

## Qualified operations

All 21 frozen Studio plugins are mapped by the application to portable operations.
The library's operation IDs/versions and ordered numeric parameter contracts are
listed in [descriptor.go](descriptor.go) and [catalog.go](catalog.go). The browser's
`operations.mjs` is generated from these Go descriptors at guest build time.

- Gray point effects: posterize, levels, curves and solarize.
- RGBA effects: smoothing, speckle cleanup, palette, contour, woodcut, grain and distress.
- Transmission kernels: photographic identity, threshold, Floyd–Steinberg, Bayer-4,
  adaptive threshold, photocopy, halftone, color screens, hatch and stipple.

Posterize and woodcut also offer operation version 2. Two-level posterize v2
lifts shadows before quantization; other level counts retain v1 pixels. Woodcut
v2 lifts shadows before tonal banding while preserving its contour controls. Both
v1 operations remain available for pinned recipes. Exact rounding is documented in
the [ABI](wasm/ABI.md); consumers must explicitly select an operation version.
Posterize v3 uses a supported-pixel whole-frame histogram for two levels;
woodcut v3 adds conservative adaptive two-level banding. Stipple v2 uses fixed
seeded dot centers and tone-dependent diameters. Stipple v3 adds seeded
highlight marks bounded by the requested dot diameter; marks can merge as
transmission approaches white. At low DPI edges quantize to pixels and connected
highlights can exceed one dot. Stipple v4 calibrates small-dot highlight coverage
and keeps odd-sized midtone dots visible inside even-sized maximum dots. Stipple
v5 calibrates highlight activation against the actual local mark geometry and
scales nonwhite mark activation by density. At 0% density, only pure white is
clear; at lower densities the white endpoint can be abrupt. Earlier
versions remain available for saved recipes.

The application maps both static and cumulative halftone to the same operation
with explicit phase start/weight; exposure schedules remain outside this library.
Enums are ordinal numbers, booleans 0/1, colors packed 24-bit RGB, and every
parameter is explicit. Unknown IDs/versions fail visibly. Source alpha, hidden RGB
and support are preserved according to the frozen operation semantics. Seeded
texture/dot kernels use their explicit uint32 seed parameter; Context.Seed is
carried unchanged and does not replace the recipe's saved seed. Origins preserve
exact signed coordinates through ±(2^53−1). Full-frame-only kernels reject nonzero
origins; point procedures retain their page/source anchoring.

`Frame` owns strided byte pixels and optional independently strided support. Support
zero excludes a pixel/cell; any nonzero value is active and retained exactly. Support
is not an exposure weight. An application may enforce binary support before calling
this package. Frame validation checks exact allocation sizes and byte/pixel budgets;
`ValidateOutput` also enforces unchanged support and source alpha. Row padding is
retained. Transmission1 is unpacked 0/255 bytes, not bit-packed.

## Portable geometry and composition

[geometry](geometry/README.md) adds CGO-free resize/crop and inverse affine
primitives with explicit memory admission and cooperative cancellation. It has
native, TinyGo/Chromium and wazero byte-parity coverage. These shape-changing
operations are a separate API used by the candidate preview guest; the production
effect ABI and deployed artifacts remain unchanged.

[composition](composition/README.md) builds bounded page rasters from normalized
pixels: rotation, placement, tone, compiled channel effects, masks/strokes,
protection, incremental scalar/RGBA page assembly, normalized glyph/registration
painting, layout masks and ink-saving guides. Its qualification has exact native/Go/WASM
coverage. [finishing](finishing/README.md) supplies transmission post-processing,
mixed-treatment region handling/joins, blue/color simulation, final page/detail
presentation, overlays and thumbnails with integer pre-reduction;
[preview](preview/README.md) provides a separate bounded
worker artifact and contract. Remaining native continuations are documented there.

## Go consumption

```go
limits := imagefx.DefaultLimits()
executor := kernels.Executor{Limits: limits}
output, err := executor.Execute(ctx, imagefx.Request{
    Operation: imagefx.Operation{ID: imagefx.Posterize, Version: 1, Parameters: []float64{4}},
    Frame: imagefx.Frame{Format: imagefx.Gray8, Width: 2, Height: 1, Stride: 2, Pixels: []byte{42, 213}},
    Context: imagefx.Context{DPI: 300, WidthMM: 2*25.4/300, HeightMM: 25.4/300},
})
```

For WASM, construct `extension.New` with `wazero.Engine{}` and
`wasm.RuntimeLimits()`, then `wasm.New(ctx, runtime, limits)`. The returned Runner
implements the same Executor. The consumer owns and closes the extension runtime;
Runner borrows it. `Artifact()` returns owned artifact bytes. `Execute` preserves
caller buffers and returns owned output; callers must not mutate inputs concurrently.
`Pipeline` validates the full operation chain then executes sequentially and checks
every result. No application services/commands are created until a workflow consumes
these primitives. Native execution checks cancellation between scanlines; wazero
terminates the fresh guest instance on cancellation/deadline.

## ABI, build and delivery

[wasm/ABI.md](wasm/ABI.md) defines the binary schemas and numeric semantics.
The v0.2.2 guest supports both v1 and extended-origin v2 envelopes.
`wasm/imagefx.wasm` and `wasm/artifact.json` are a paired immutable distribution.
The server embeds them; a browser host copies the artifact and SDK without rewriting
bytes. The host adds a `url` to the manifest; prefer a same-origin digest-addressed
path such as `/assets/imagefx/v1/<sha256>.wasm`. Browser workers verify exact length,
SHA-256 and ABI before caching compiled modules. A fresh worker can reuse a module
verified by the same SDK instance or another client in the same page when the
manifest identity matches. Digests detect mismatches, not authenticity:
the host must supply the trusted manifest. No new application route is installed by
this package. Canonical pixel input is an ABI request from the qualified source
provider, tied by the application to its source revision/recipe. Encoded photos must
not be decoded through canvas as a substitute for canonical source normalization.

Build from any working directory with `sh /path/to/go-imagefx/wasm/build.sh`.
Qualified toolchain: TinyGo 0.44.0 / LLVM 22.1.4 with Go 1.27.3, `wasm-unknown`,
`-opt=2 -panic=trap -no-debug`. The owned target caps memory at 512 MiB and stack at
64 KiB. The package-owned `wasm/cmd/prepare` source adds a binary start section
calling TinyGo `_initialize`;
this runs at instantiation in both engines without WASI, JS imports or host calls.
The guest exports `memory`, `alloc(i32)->i32`, `process(i32,i32)->i64` (plus unused
compiler helpers). Consumers never call `_initialize` again. All guest sources,
manifest generation, fixtures and SDK travel with this package. Extraction changes
Go import/module paths and the explicit external oracle input, not resource lookup.
Build inputs live outside ignored output directories. Include `wasm/cmd/prepare`,
`wasm/guest`, `wasm/target.json` and `wasm/build.sh` in source distributions; verify
a source-only rebuild regenerates the artifact, manifest and SDK descriptors.
No nested module or package publication is needed to use it now.

## Browser SDK

```js
import {ImageFX} from './sdk/browser/client.mjs';
const client = new ImageFX({...manifest, url: artifactURL});
try {
  const result = await client.run(request, {signal: abortController.signal});
  // result.frame holds owned Uint8Array pixels/support; context.seed is a BigInt.
} finally { client.close(); }
```

`runBinary(ArrayBuffer)` accepts the exact request envelope and returns a response
envelope. Caller buffers are copied, never detached. `decode` borrows its envelope;
keep that ArrayBuffer alive. `encode` copies typed input. Each call owns a new module
worker and fresh instance. One active call is allowed per client; busy calls fail
without queueing. The consumer owns prioritization, batching, source-cache identity
and stale-result suppression. Abort, timeout and close terminate the worker even
inside synchronous WASM. The optional `onExecuting` callback signals entry into the
guest (useful for progress/cancellation checks). There are no window globals beyond
standard worker/crypto/browser APIs and no runtime npm dependency.

## Resource bounds and limits

The default contract allows 40 MP, 256 MiB combined pixel/support bytes, 32 pipeline
steps and a 2 GiB per-call working-buffer admission estimate. The shared guest caps
linear memory at 512 MiB. `PlanRequest` reports wire bytes, estimated guest live bytes
(wire + 36 bytes per diffusion column + 1 MiB) and conservative live host-buffer bytes
(7 × wire + scratch + 1 MiB). These estimates do not include GC retention, VM/compiler,
stack, browser or total-process overhead; TinyGo memory growth can exceed its live
allocation estimate. Hard linear-memory limits and process measurements supplement
the model. Consumers must budget total concurrent calls and retained pipeline inputs.
The browser exposes a configurable `maxWorkingBytes` and a 10-second watchdog; the
server uses the extension runtime's admission, timeout and concurrency controls.

T06 isolated process measurements exercise native/WASM diffusion with full support
at 64×48, 12 MP, 2550×3300, two concurrent native-size frames, 36 MP and 40 MP. See the
migration context evidence for measurements. This proves allocation for the initial
gray/transmission operations. T07 adds RGBA contour and grain component measurements.
These do not qualify complete render pipelines. WASM diffusion is substantially slower than native execution on the
qualification host; full workflow latency/cache checks remain an integration gate.

## Repeatable checks

Run `./taskfile go:quality:check` for the source-read-only gate: baseline
regression tests, formatting, Go tests, race tests, lint, vulnerability and gosec
scans, and GoHawk. The `go:quality:all` task first applies `gofmt` and `go fix`
and runs strict lint and gosec checks; review its changes. Individual tasks include
`go:test`, `go:race`, `go:vet`, `go:lint`, `go:security:all`, and `go:gohawk`.
Package patterns can scope individual checks; the baseline gate checks the whole
module. `go:lint:new` uses `origin/main` by default (`GO_LINT_NEW_FROM_REV` can
override it). The gate defaults to `GOWORK=off`; set `GOWORK` explicitly to use
a workspace.

Quality tasks prepare zlib-ng using the same selection and pinned local build as
`release:check`; the other native dependencies must be installed as described in
[codec/README.md](codec/README.md). The first local build requires network access,
CMake and a C compiler. CI also builds pinned libheif 1.23.7 with libde265
rather than relying on Ubuntu’s older system package. Pinned Go tools are installed into `.tools/bin` when needed;
`./taskfile go:tools:all` installs them in advance. Baseline comparisons require
Python 3 and Go, and govulncheck requires access to the Go vulnerability database.

Lint and gosec baselines record existing findings in `ops/quality/baselines`.
They compare the flagged source, enclosing statement, and control-flow context,
retaining occurrence counts and allowing complexity to decrease but not increase
beyond the recorded value. Security identities also include preceding statements
in enclosing blocks; changing that earlier code requires baseline review. Identical statements in one function are guarded by
a fingerprint of the function body; changing that function requires review and
a baseline refresh. After
reviewing intentional changes or cleanup, refresh them with
`./taskfile go:baseline:update:all`. Strict `go:lint` and `go:security:gosec`
report the full backlog.

Additional checks from the module root:

```sh
go test -race ./...
PLAYWRIGHT_MODULE="/absolute/path/to/playwright/index.mjs" node --test sdk/browser/parity.test.mjs
go build -o /tmp/imagefx-qualify testdata/qualify/main.go
/tmp/imagefx-qualify -width 6000 -height 6000 -engine wasm
```

The external Go tests and real Chromium worker run the same 214 exact vectors:
the 26 original point/diffusion vectors and 188 full-catalog vectors covering every
frozen output, parameter boundaries, cumulative phases, rotated screens, hidden RGB,
partial alpha/support, padded rows, seeded patterns and extended origins.
Failures, isolation, budgets and cancellation are checked. The resource harness
accepts `-concurrency 2`, `-engine native`, and operations 1 (posterize), 2 (diffusion),
18 (RGBA contour), or 20 (RGBA grain); run each workload in a
separate process for peak RSS. It measures the component, not the full print workflow.
The browser test requires a supplied Playwright install, not Studio UI sources.
`testdata/capture.py --source-root <frozen-repo> --output <new-directory>` verifies
frozen source/artifact hashes before deriving oracle fixtures. Python is test-oracle
tooling only; runtime/building the checked-in guest requires no Python.
`testdata/capture_catalog.py` adds full-catalog oracles using the same source guard.
Pillow-derived geometry/reduction semantics and their license are documented in
[THIRD_PARTY.md](THIRD_PARTY.md).

`Striped` is an opt-in executor adapter for version-one posterize, levels, curves,
solarize, threshold, photographic and palette operations, plus source-aligned grain
and distress, posterize v2 and stipple v2/v3/v4/v5. The first seven are coordinate-independent; grain/distress preserve
the full source's quantized physical cell size and advance its origin; stipple
advances its origin to preserve seeded cells. Extreme
origins whose stripe starts exceed the ABI range retain full-frame execution.
Exact cross-host tests include fractional half-cell boundaries and negative/53-bit
origins. Configure
`MaxBytes` and `Limits` before concurrent use. Every partition still executes in
the supplied executor; unqualified kernels run full-frame. This does not authorize
arbitrary tiling from descriptor locality. The core `Pipeline` remains sequential.

## Module boundary

Module: `github.com/goliatone/go-imagefx`, depending on the separately
extracted `github.com/goliatone/go-extension` for its WASM runner. Core contracts,
ABI and kernels use the standard library. `codec`, `raster` and `text` are optional
native subpackages; they are not linked into the portable guest. No package imports
Studio, admin, commands or jobs. The application's font, OpenCV provider, PDF
provider, source policy, export layout and HTTP routes remain application-owned.

The package tree includes ABI docs, guest/build/target inputs,
`imagefx.wasm` plus `artifact.json`, SDK modules, frozen test vectors, C sources,
headers, upstream provenance and licenses. For development and distribution:

- Pin module dependencies and regenerate go.sum. Retain the qualified Go/TinyGo
  toolchain and C compiler/pkg-config dependencies documented by the subpackages.
- Supply native library paths, including the pinned zlib-ng build prefix. No
  installed application font is assumed; text consumers supply licensed bytes.
- Rebuild and requalify guest/manifest together when imports or toolchains change;
  do not assume the rebuilt binary has the existing distribution digest.
- Supply source-pinned oracle inputs explicitly or retain qualified fixtures.
  Oracle capture scripts refer to migration research data; they are development
  tools, not runtime filesystem requirements.
- Host SDK modules and the exact guest bytes with correct MIME types and a trusted
  manifest URL. The browser test accepts an external Playwright installation.

`testdata/consumer/main.go` is an executable exported-API example. A separate
throwaway module can require this module to verify consumption without the application working directory: ABI
roundtrip, native/WASM equality, embedded guest loading and native PNG roundtrip.
Run `GOWORK=off GOPROXY=off go run -mod=mod .` there with the documented absolute
PKG_CONFIG_PATH after copying the example and creating its temporary go.mod.
It uses no internal packages or Studio data. 

The real Chromium parity test also runs from any directory using its absolute
script path and `PLAYWRIGHT_MODULE=/absolute/path/to/playwright/index.mjs`.
It resolves SDK/guest/vector resources relative to the package, not the current
working directory; all 214 vectors and worker cancellation/recovery checks pass.

## Releases

Install `git-cliff`, commit the repository, configure `origin`, and run `./taskfile release patch` (or `minor` / `major`). The task extracts the starting commit into a temporary directory, runs Go tests with workspace overrides disabled and verifies the glyph, effect and preview guests and generated SDK against a source rebuild. The glyph check requires TinyGo 0.44.0, LLVM 22.1.4 and Go 1.27.3. See [glyph/README.md](glyph/README.md).

Keep the checkout clean while the release runs. The task checks the branch, commit and working tree before generating the changelog and again before writing `.version` and `CHANGELOG.md`. It commits only those files, verifies the release commit and clean checkout, then tags and pushes. If a guard stops the release, review `git status` and `git log -1` before retrying.

The module depends on the published `github.com/goliatone/go-extension` release. Install the other native dependencies described in [codec/README.md](codec/README.md). The release checks use Go’s configured `PKG_CONFIG` executable and a configured zlib-ng 2.3.3 when available. Otherwise they build the checksum-verified pinned version under the ignored `tmp/go-native` directory and repair stale or incomplete local builds. Run `./taskfile release:check` to verify the current working tree, including uncommitted changes, without publishing. The first local build requires curl, CMake, a C compiler and network access.
