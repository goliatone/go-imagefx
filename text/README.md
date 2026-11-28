# Basic font layout

`text` owns immutable caller-supplied font bytes and exposes metrics, multiline
positions and monochrome or antialiased grayscale glyph masks. It imports no application, filesystem,
transport or extension runtime. The application owns its font and physical label
policy; `internal/providers/filmtext` carries the frozen Aileron resource.

The native adapter follows Pillow 13.0.0 `_imagingft.c` basic-layout arithmetic,
including 26.6 rounding, kerning and bitmap bearings. `LICENSE.pillow` retains the
upstream notice. The implementation uses FreeType directly, with an independent
library/face per call and explicit cleanup. No Python interpreter, GIL, shared
face or retained Go pointer is used. The package and its notices travel together
on extraction; callers supply their own licensed fonts.

Build requires CGO, a C compiler and `pkg-config freetype2`. Font data is limited
to 16 MiB, runs to 4096 Unicode characters, multiline layouts to 256 lines, and
mask output to 40 million pixels / 32768 pixels per edge. Cancellation is checked
before and after synchronous native calls and between lines. Native calls cannot
be interrupted midway. Complex-script shaping, bidi and typographic features are
outside this basic-layout contract.

The Studio font provider tests 48 reference metric/mask cases. Label, registration
and sheet rendering tests qualify application placement against source-pinned
Pillow outputs. Runtime builds and tests consume those retained fixtures without
Python; Python is used only to capture additional reference vectors.
