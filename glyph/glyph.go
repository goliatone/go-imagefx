// Package glyph runs bounded, source-pinned FreeType hinting over caller-owned
// TrueType font bytes. Native Go executes the same reactor without CGO.
package glyph

import (
	"context"
	"encoding/json"
	fx "github.com/goliatone/go-imagefx"
	"math"
	"unicode/utf8"
)

type Request struct {
	Font       []byte
	Text       string
	Size, X, Y float64
	Mode       int
}
type Metrics struct {
	Left, Top, Right, Bottom int
	Advance                  float64
}
type Result struct {
	Metrics       Metrics
	Width, Height int
	Pixels        []byte
	WorkingBytes  uint64
}

func bounded(l fx.Limits) fx.Limits {
	if l.MaxWorkingBytes > 64<<20 {
		l.MaxWorkingBytes = 64 << 20
	}
	return l
}

func validate(r Request, l fx.Limits) (uint64, error) {
	if e := l.Validate(); e != nil {
		return 0, e
	}
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	if len(r.Font) == 0 || len(r.Font) > 16<<20 || !utf8.ValidString(r.Text) || utf8.RuneCountInString(r.Text) > 4096 || !finite(r.Size) || r.Size <= 0 || r.Size > 2048 || !finite(r.X) || !finite(r.Y) || r.X <= -1 || r.X >= 1 || r.Y <= -1 || r.Y >= 1 || r.Mode < 0 || r.Mode > 2 {
		return 0, fx.ErrInvalid
	}
	n := uint64(len(r.Font) + len(r.Text) + utf8.RuneCountInString(r.Text)*4)
	if uint64(len(r.Font)) > l.MaxBufferBytes || n > l.MaxWorkingBytes {
		return 0, fx.ErrBudget
	}
	return n, nil
}

// ValidateResult checks shape/finite metrics and unused bitmap fields before a
// caller can use untrusted preview measurements to allocate or place raster data.
func ValidateResult(r Request, v Result, l fx.Limits) error {
	n, e := validate(r, l)
	if e != nil {
		return e
	}
	if v.WorkingBytes < n || v.WorkingBytes > l.MaxWorkingBytes || v.Width < 0 || v.Height < 0 || v.Width > 32768 || v.Height > 32768 || uint64(v.Width)*uint64(v.Height) > l.MaxPixels || uint64(len(v.Pixels)) > l.MaxBufferBytes || uint64(len(v.Pixels)) != uint64(v.Width)*uint64(v.Height) {
		return fx.ErrInvalid
	}
	if math.IsNaN(v.Metrics.Advance) || math.IsInf(v.Metrics.Advance, 0) || math.Abs(v.Metrics.Advance) > 1<<24 {
		return fx.ErrInvalid
	}
	for _, v := range []int{v.Metrics.Left, v.Metrics.Top, v.Metrics.Right, v.Metrics.Bottom} {
		if v < -(1<<24) || v > 1<<24 {
			return fx.ErrInvalid
		}
	}
	if r.Mode == 0 && (v.Width != 0 || v.Height != 0 || len(v.Pixels) != 0) {
		return fx.ErrInvalid
	}
	return nil
}

// Wire is used only by the standalone Go reactor; previews embed Request directly.
type wire struct {
	Request Request
	Limits  fx.Limits
}
type reply struct {
	Result Result
	Error  string
}

func Process(ctx context.Context, b []byte) []byte {
	var w wire
	var out reply
	if len(b) > 24<<20 || json.Unmarshal(b, &w) != nil {
		out.Error = fx.ErrInvalid.Error()
	} else {
		var e error
		out.Result, e = Render(ctx, w.Request, w.Limits)
		if e != nil {
			out.Error = e.Error()
		}
	}
	raw, _ := json.Marshal(out)
	return raw
}
