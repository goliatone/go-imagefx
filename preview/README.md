# Portable preview guest

A separate, digest-pinned `imagefx-preview-v1` artifact extends browser previews
with normalized composition and treatment finishing/simulation. The existing
`sh preview/build.sh` rebuilds the effects guest and then `artifact/preview.wasm`
from the same source tree, and records their digests. The metadata identifies the
bytes in a pair; it does not independently prove their source provenance. Before
release, `sh preview/check-reproducible.sh` rebuilds both guests in an isolated
copy and checks them against the committed artifacts and generated SDK. It ignores
only the preview guest's unstable optional name section. Its `_initialize` export runs once per fresh
instance; unlike the effects guest it has no injected start section.

The wire contains JSON `Version:1` and exactly one `Composition`, `Finishing`, or `Glyph`
request. Pixels use Go JSON byte encoding (base64). Responses echo a SHA-256 of the
exact input bytes, with typed results or an error. The host validates identity,
packed output dimensions/formats/lengths, unused planes, support and result budget.
Client pixels are confined to disposable preview sessions and never enter export
inputs or authoritative caches. Clients verify artifact length/hash and reject
imports. The same bytes execute in browsers and wazero qualification.

Bounds: 8 MiB wire, 64 MiB logical raster work, 512 MiB maximum linear memory per
fresh instance. Studio admits at most two continuation sessions and keeps its
existing shared image-work admission. Both the SDK and host reserve 64 MiB plus
seven wire buffers and 1 MiB under a 96 MiB transport/raster budget. Runtime and
allocator overhead are additional, bounded by the guest memory maximum. A worker
is terminated on cancellation or timeout; the server session has a 45-second lease.
Oversize or unsupported work falls back to the full native preview without
reducing its recipe or resolution. The source tree is a candidate, not deployed.

Studio resolves units, document/layout rules and normalized source pixels. It
routes supported layer construction, compiled channel effects between tone and
placement, incremental photo/sheet assembly, treatment support weighting, film
finishing, transmission blending and blue/color simulation through this guest.
Assembly preserves weighted dose, clipping, overlap rejection and annotation-mask
application. Mixed-treatment region classification/selection, rounded joins,
protected per-item dose/support and test-sheet occupancy/max joins also execute
in this guest. Registration marks, normalized glyph stamping/placement, layout
masks, label clipping and ink-saving guides also execute in workers. Screen grouping
and pass selection remain host-owned. Original/selection presentation, film page
and detail sampling, mask/fill overlays and thumbnail integer pre-reduction now
execute in workers. Ordinary original/selection requests use the bounded worker
route; specialized photo-edit inspection retains its native provider. Source codecs,
photo edits/retouch, document orchestration, PNG transport
and response metadata remain Go-owned. Image effects use
the existing effect guest.
Hinted glyph metrics and mono/gray mask generation run in the same worker using
the source-pinned FreeType subset described in `../glyph/README.md`. Font selection
and multiline layout remain host policy. T19 remains open for integrated qualification. Go exports
and fallback remain authoritative.

From the repository root:

```sh
sh preview/build.sh
FINISHING_REFERENCE_VECTORS=/tmp/finishing.json \
  COMPOSITION_REFERENCE_VECTORS=/tmp/composition.json \
  go test ./preview -run TestGuestParity -count=1 -v
node scripts/verify-preview-wasm.mjs /tmp/finishing.json /tmp/preview-report.json
node scripts/verify-preview-wasm.mjs /tmp/channel-assembly.json /tmp/channel-report.json Composition
```

Generate reference vectors using the finishing and composition READMEs. The
preview budget intentionally rejects some larger composition corpus entries;
within-budget results must remain byte-exact, and rejected cases publish no planes.
The Chromium verifier uses only a temporary random-port static server. The SPA
integration test uses copied fixture data and an independently built `/tmp` binary
and SPA via `STUDIO_GO_BIN` and `CYANOTYPE_DIST`; it must never target a live service.
