# Portable hinted glyphs

`Render` accepts caller-owned TrueType bytes and returns basic-layout metrics,
monochrome masks (Mode 1) or grayscale masks (Mode 2); Mode 0 measures only. Font
selection, line wrapping, multiline positioning and document policy stay outside
this package. This is the qualified Aileron/FreeType path, not a shaping API.

Unmodified FreeType 2.15.0 sources are pinned by archive and file hashes in
`upstream.json`. TT/SFNT, autofit, mono/smooth raster and PostScript-name modules
are built with memory-only adapters. No files, environment, compressed fonts,
HarfBuzz or CFF are available. The validator's longjmp aborts the isolated guest
instead of recovering individual broken font tables. Invalid fonts fail closed.

TinyGo links these sources directly into the preview reactor. Standard Go uses
wazero and the separately embedded, import-free glyph reactor, without CGO or a
system FreeType dependency. Host native rendering remains the independent parity
oracle and authoritative export/fallback path. Each execution gets a fresh instance.

Limits validate font/text/size/offsets before work. Font/rune input, engine
allocations (including a conservative per-allocation overhead), and both mask
copies count toward a cumulative 64 MiB working limit; freed engine blocks remain
charged because the guest uses a leaking allocator. Pixel and buffer limits apply
before mask allocation. JSON/runtime overhead is additional and bounded by a
512 MiB linear-memory ceiling. Checkpoints cover glyph and pixel passes; host
cancellation closes an executing instance even inside the hint interpreter.
Browser cancellation terminates its worker. Errors return no partial result.

Rebuild with TinyGo 0.44.0 and the Go 1.27.3 toolchain:

```sh
sh glyph/build.sh
sh preview/build.sh
GLYPH_REFERENCE_OUT=/tmp/glyph.json go test ./internal/providers/filmtext -run TestPortableGlyphParity -count=1 -v
GLYPH_REFERENCE_VECTORS=/tmp/glyph.json go test ./preview -run TestGuestParity -count=1 -v
node scripts/verify-preview-wasm.mjs /tmp/glyph.json /tmp/glyph-browser.json Glyph
CGO_ENABLED=0 go test ./glyph
```

See LICENSE.freetype, LICENSE.pillow and NOTICE for attribution. Source hashes
allow verification without downloading or linking against the native installation.
