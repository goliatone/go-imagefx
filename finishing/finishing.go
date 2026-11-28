// Package finishing implements portable treatment post-processing and preview
// simulation. Films are Gray8 transmission pixels, never ink-saving guides.
package finishing

import (
	"context"
	"errors"
	fx "github.com/goliatone/go-imagefx"
	g "github.com/goliatone/go-imagefx/geometry"
	"math"
)

var ErrOverlap = errors.New("finishing: overlapping coverage")

type Request struct {
	Operation                    string
	Image, Other, Coverage, Clip fx.Frame
	Mirror, Positive             bool
	Selection, Fill              bool
	Cover                        bool
	Box                          [4]int
	Width, Height                uint32
	Films                        []fx.Frame
	Durations                    []float64
	Tints                        [][3]byte
	// RegionID is 1..254 for regions/select; 255 is reserved for mixed ownership.
	// Value is the fill byte (0..255).
	RegionID, Value uint32
}
type Result struct {
	Image, Detail fx.Frame
	WorkingBytes  uint64
}
type Plan struct {
	WorkingBytes  uint64
	Image, Detail fx.Frame
}

func shape(w, h uint32, f fx.Format) fx.Frame {
	return fx.Frame{Format: f, Width: w, Height: h, Stride: w * f.Channels()}
}
func PlanRequest(r Request, l fx.Limits) (Plan, error) {
	var p Plan
	if presentation(r.Operation) {
		return presentationPlan(r, l)
	}
	if e := l.Validate(); e != nil {
		return p, e
	}
	add := func(n uint64) bool {
		if n > l.MaxWorkingBytes || p.WorkingBytes > l.MaxWorkingBytes-n || p.WorkingBytes+n > math.MaxInt32 {
			return false
		}
		p.WorkingBytes += n
		return true
	}
	frame := func(b fx.Frame, f fx.Format) error {
		if b.Format != f || len(b.Support) > 0 || b.SupportStride != 0 {
			return fx.ErrInvalid
		}
		if e := b.Validate(l); e != nil {
			return e
		}
		if b.Width > 32768 || b.Height > 32768 {
			return fx.ErrInvalid
		}
		if !add(uint64(len(b.Pixels))) {
			return fx.ErrBudget
		}
		return nil
	}
	allocation := func(b fx.Frame) error {
		if b.Width == 0 || b.Height == 0 || b.Width > 32768 || b.Height > 32768 {
			return fx.ErrInvalid
		}
		n := uint64(b.Width) * uint64(b.Height)
		if n > l.MaxPixels || n*uint64(b.Format.Channels()) > l.MaxBufferBytes || !add(n*uint64(b.Format.Channels())) {
			return fx.ErrBudget
		}
		return nil
	}
	same := func(b, a fx.Frame) bool { return b.Width == a.Width && b.Height == a.Height }
	switch r.Operation {
	case "fill":
		if r.Value > 255 {
			return Plan{}, fx.ErrInvalid
		}
		p.Image = shape(r.Width, r.Height, fx.Gray8)
	case "prepare", "regions", "select", "mix", "occupy", "max", "safe", "clear":
		if e := frame(r.Image, fx.Gray8); e != nil {
			return Plan{}, e
		}
		p.Image = shape(r.Image.Width, r.Image.Height, fx.Gray8)
		inputs := []fx.Frame{}
		switch r.Operation {
		case "prepare":
			inputs = []fx.Frame{r.Coverage, r.Clip}
			p.Detail = p.Image
		case "regions":
			inputs = []fx.Frame{r.Coverage}
			p.Detail = shape(256, 1, fx.Gray8)
		case "select", "mix":
			inputs = []fx.Frame{r.Other, r.Coverage}
		case "occupy", "safe", "clear":
			inputs = []fx.Frame{r.Coverage}
		case "max":
			inputs = []fx.Frame{r.Other}
		}
		if (r.Operation == "regions" || r.Operation == "select") && (r.RegionID == 0 || r.RegionID >= 255) {
			return Plan{}, fx.ErrInvalid
		}
		for _, b := range inputs {
			if !same(b, r.Image) {
				return Plan{}, fx.ErrInvalid
			}
			if e := frame(b, fx.Gray8); e != nil {
				return Plan{}, e
			}
		}
		if p.Detail.Width > 0 {
			if e := allocation(p.Detail); e != nil {
				return Plan{}, e
			}
		}
	case "finish", "over", "cover":
		if e := frame(r.Image, fx.Gray8); e != nil {
			return Plan{}, e
		}
		p.Image = shape(r.Image.Width, r.Image.Height, fx.Gray8)
		for _, b := range []fx.Frame{r.Other, r.Coverage, r.Clip} {
			if len(b.Pixels) > 0 {
				if !same(b, r.Image) {
					return Plan{}, fx.ErrInvalid
				}
				if e := frame(b, fx.Gray8); e != nil {
					return Plan{}, e
				}
			}
		}
		if r.Operation == "over" && (len(r.Other.Pixels) == 0 || len(r.Coverage.Pixels) == 0) {
			return Plan{}, fx.ErrInvalid
		}
	case "dose", "color":
		if len(r.Films) == 0 || len(r.Films) > 16 {
			return Plan{}, fx.ErrInvalid
		}
		if r.Operation == "dose" {
			if len(r.Durations) != len(r.Films) {
				return Plan{}, fx.ErrInvalid
			}
			total := 0.
			for _, v := range r.Durations {
				if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > 1e9 {
					return Plan{}, fx.ErrInvalid
				}
				total += v
			}
			if total <= 0 {
				return Plan{}, fx.ErrInvalid
			}
		}
		if r.Operation == "color" && len(r.Tints) != len(r.Films) {
			return Plan{}, fx.ErrInvalid
		}
		for _, b := range r.Films {
			if !same(b, r.Films[0]) {
				return Plan{}, fx.ErrInvalid
			}
			if e := frame(b, fx.Gray8); e != nil {
				return Plan{}, e
			}
		}
		p.Image = shape(r.Width, r.Height, fx.RGBA8)
		if r.Box[0] < -32768 || r.Box[1] < -32768 || r.Box[2] > 65536 || r.Box[3] > 65536 || r.Box[2] <= r.Box[0] || r.Box[3] <= r.Box[1] {
			return Plan{}, fx.ErrInvalid
		}
		p.Detail = shape(uint32(r.Box[2]-r.Box[0]), uint32(r.Box[3]-r.Box[1]), fx.RGBA8)
		if e := allocation(p.Detail); e != nil {
			return Plan{}, e
		}
		if r.Operation == "dose" {
			if !add((uint64(r.Width)*uint64(r.Height) + uint64(p.Detail.Width)*uint64(p.Detail.Height)) * 8) {
				return Plan{}, fx.ErrBudget
			}
			for _, b := range r.Films {
				gp, e := g.Plan(b, g.Request{Width: r.Width, Height: r.Height, Filter: g.Box}, l)
				if e != nil {
					return Plan{}, e
				}
				if !add(gp.WorkingBytes - gp.InputBytes) {
					return Plan{}, fx.ErrBudget
				}
			}
		} else {
			native := shape(r.Films[0].Width, r.Films[0].Height, fx.RGBA8)
			if e := allocation(native); e != nil {
				return Plan{}, e
			}
			// geometry.Plan validates length; a frame with an unallocated plane cannot be
			// passed to it. Conservative RGBA Box budget covers two planes and coefficients.
			n := uint64(native.Stride)*uint64(native.Height) + uint64(p.Image.Stride)*uint64(p.Image.Height)
			if !add(8*n + uint64(native.Width+native.Height+r.Width+r.Height)*512) {
				return Plan{}, fx.ErrBudget
			}
		}
	default:
		return Plan{}, fx.ErrUnsupported
	}
	if e := allocation(p.Image); e != nil {
		return Plan{}, e
	}
	return p, nil
}
func Render(ctx context.Context, r Request, l fx.Limits) (Result, error) {
	if presentation(r.Operation) {
		return present(ctx, r, l)
	}
	if e := ctx.Err(); e != nil {
		return Result{}, e
	}
	p, e := PlanRequest(r, l)
	if e != nil {
		return Result{}, e
	}
	makeFrame := func(b fx.Frame) fx.Frame { b.Pixels = make([]byte, int(b.Stride)*int(b.Height)); return b }
	out := Result{WorkingBytes: p.WorkingBytes}
	check := func(i int) error {
		if i%256 == 0 {
			return ctx.Err()
		}
		return nil
	}
	at := func(b fx.Frame, x, y int) byte {
		if x < 0 || y < 0 || x >= int(b.Width) || y >= int(b.Height) {
			return 0
		}
		return b.Pixels[y*int(b.Stride)+x]
	}
	if r.Operation == "fill" || r.Operation == "prepare" || r.Operation == "regions" || r.Operation == "select" || r.Operation == "mix" || r.Operation == "occupy" || r.Operation == "max" || r.Operation == "safe" || r.Operation == "clear" {
		out.Image = makeFrame(p.Image)
		if p.Detail.Width > 0 {
			out.Detail = makeFrame(p.Detail)
		}
		for y := 0; y < int(p.Image.Height); y++ {
			for x := 0; x < int(p.Image.Width); x++ {
				if e = check(x); e != nil {
					return Result{}, e
				}
				// Match PlanRequest: unused planes are neither validated nor read.
				v, a := 0, 0
				if r.Operation != "fill" {
					v = int(at(r.Image, x, y))
					if r.Operation != "max" {
						a = int(at(r.Coverage, x, y))
					}
				}
				n := y*int(out.Image.Stride) + x
				switch r.Operation {
				case "fill":
					v = int(r.Value)
				case "prepare":
					keep := a * int(at(r.Clip, x, y)) / 255
					v = v * keep / 255
					if keep > 0 {
						out.Detail.Pixels[n] = 255
					}
				case "regions":
					if a == 255 || (a > 0 && (v == 0 || v == int(r.RegionID))) {
						v = int(r.RegionID)
					} else if a > 0 {
						v = 255
					}
					out.Detail.Pixels[v] = 255
				case "select":
					if a == int(r.RegionID) {
						v = int(at(r.Other, x, y))
					}
				case "mix":
					v = int(at(r.Other, x, y))*a + v*(255-a) + 128
					v = (v + (v >> 8)) >> 8
				case "occupy":
					if min(v, a) > 0 {
						return Result{}, ErrOverlap
					}
					v = max(v, a)
				case "safe":
					if a != 255 {
						v = 0
					}
				case "clear":
					if a == 0 {
						v = 255
					}
				case "max":
					v = max(v, int(at(r.Other, x, y)))
				}
				out.Image.Pixels[n] = byte(v)
			}
		}
	} else if r.Operation == "finish" || r.Operation == "cover" || r.Operation == "over" {
		out.Image = makeFrame(p.Image)
		for y := 0; y < int(p.Image.Height); y++ {
			for x := 0; x < int(p.Image.Width); x++ {
				if e = check(x); e != nil {
					return Result{}, e
				}
				sx := x
				if r.Mirror {
					sx = int(p.Image.Width) - 1 - x
				}
				v := int(at(r.Image, sx, y))
				if r.Operation == "over" {
					v = min(255, int(at(r.Other, x, y))+v*(255-max(int(at(r.Coverage, x, y)), int(at(r.Other, x, y))))/255)
				} else {
					if len(r.Coverage.Pixels) > 0 {
						v = v * int(at(r.Coverage, sx, y)) / 255
					}
					if len(r.Clip.Pixels) > 0 {
						v = v * int(at(r.Clip, sx, y)) / 255
					}
					if r.Positive {
						v = 255 - v
					}
					if r.Cover && x >= r.Box[0] && y >= r.Box[1] && x < r.Box[2] && y < r.Box[3] {
						v = 0
					}
				}
				out.Image.Pixels[y*int(out.Image.Stride)+x] = byte(v)
			}
		}
	} else if r.Operation == "dose" {
		values := [][]float64{make([]float64, int(r.Width)*int(r.Height)), make([]float64, int(p.Detail.Width)*int(p.Detail.Height))}
		total := 0.
		for _, v := range r.Durations {
			total += v
		}
		for i, film := range r.Films {
			sample, e := g.Resize(ctx, film, r.Width, r.Height, g.Box, l)
			if e != nil {
				return Result{}, e
			}
			weight := r.Durations[i] / total
			for n := range values {
				w, h := int(r.Width), int(r.Height)
				if n == 1 {
					w, h = int(p.Detail.Width), int(p.Detail.Height)
				}
				for y := 0; y < h; y++ {
					for x := 0; x < w; x++ {
						if e = check(x); e != nil {
							return Result{}, e
						}
						v := byte(0)
						if n == 0 {
							v = at(sample, x, y)
						} else {
							v = at(film, x+r.Box[0], y+r.Box[1])
						}
						values[n][y*w+x] = math.FMA(float64(v), weight, values[n][y*w+x])
					}
				}
			}
		}
		out.Image, out.Detail = makeFrame(p.Image), makeFrame(p.Detail)
		from, to := [3]int{255, 255, 255}, [3]int{15, 63, 110}
		if r.Positive {
			from, to = [3]int{92, 68, 44}, [3]int{246, 240, 226}
		}
		for n, b := range []fx.Frame{out.Image, out.Detail} {
			for i, v := range values[n] {
				if e = check(i); e != nil {
					return Result{}, e
				}
				q := min(255, max(0, int(math.RoundToEven(v))))
				for c := 0; c < 3; c++ {
					delta := (to[c] - from[c]) * q
					d := delta / 255
					if delta < 0 {
						d = (delta - 254) / 255
					}
					b.Pixels[4*i+c] = byte(from[c] + d)
				}
				b.Pixels[4*i+3] = 255
			}
		}
	} else {
		native := makeFrame(shape(r.Films[0].Width, r.Films[0].Height, fx.RGBA8))
		for i := range native.Pixels {
			if e = check(i); e != nil {
				return Result{}, e
			}
			native.Pixels[i] = 255
		}
		for n, film := range r.Films {
			for y := 0; y < int(film.Height); y++ {
				for x := 0; x < int(film.Width); x++ {
					if e = check(x); e != nil {
						return Result{}, e
					}
					v := int(at(film, x, y))
					for c, t := range r.Tints[n] {
						factor := 255 + ((int(t)-255)*v-254)/255
						i := y*int(native.Stride) + x*4 + c
						native.Pixels[i] = byte(int(native.Pixels[i]) * factor / 255)
					}
				}
			}
		}
		out.Detail = makeFrame(p.Detail)
		for y := 0; y < int(p.Detail.Height); y++ {
			for x := 0; x < int(p.Detail.Width); x++ {
				if e = check(x); e != nil {
					return Result{}, e
				}
				sx, sy := x+r.Box[0], y+r.Box[1]
				if sx >= 0 && sy >= 0 && sx < int(native.Width) && sy < int(native.Height) {
					copy(out.Detail.Pixels[y*int(out.Detail.Stride)+x*4:][:4], native.Pixels[sy*int(native.Stride)+sx*4:][:4])
				}
			}
		}
		out.Image, e = g.Resize(ctx, native, r.Width, r.Height, g.Box, l)
		if e != nil {
			return Result{}, e
		}
	}
	if e = ctx.Err(); e != nil {
		return Result{}, e
	}
	return out, nil
}
