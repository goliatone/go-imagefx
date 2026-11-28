package finishing

import (
	"context"
	fx "github.com/goliatone/go-imagefx"
	g "github.com/goliatone/go-imagefx/geometry"
	"math"
)

func presentation(op string) bool {
	return op == "inspect" || op == "film-preview" || op == "overlay" || op == "thumbnail"
}

// ThumbnailSize preserves the native aspect-error choice, including its tie rule.
func ThumbnailSize(w, h, edge uint32) (uint32, uint32) {
	if w <= edge && h <= edge {
		return w, h
	}
	aspect := float64(w) / float64(h)
	ow, oh := edge, edge
	if aspect <= 1 {
		v := float64(edge) * aspect
		a, z := math.Floor(v), math.Ceil(v)
		ow = uint32(a)
		if math.Abs(aspect-z/float64(edge)) < math.Abs(aspect-a/float64(edge)) {
			ow = uint32(z)
		}
		ow = max(1, ow)
	} else {
		v := float64(edge) / aspect
		a, z := math.Floor(v), math.Ceil(v)
		distance := func(n float64) float64 {
			if n == 0 {
				return 0
			}
			return math.Abs(aspect - float64(edge)/n)
		}
		oh = uint32(a)
		if distance(z) < distance(a) {
			oh = uint32(z)
		}
		oh = max(1, oh)
	}
	return ow, oh
}
func presentationGeometry(r Request) g.Request {
	q := g.Request{Width: r.Width, Height: r.Height, Filter: g.Lanczos}
	if r.Operation == "film-preview" || r.Operation == "overlay" && r.Fill {
		q.Filter = g.Nearest
	}
	if r.Operation == "thumbnail" {
		q.Width, q.Height = ThumbnailSize(r.Image.Width, r.Image.Height, r.Value)
		q.Operation = g.ResizeReducedOp
	}
	return q
}
func presentationPlan(r Request, l fx.Limits) (Plan, error) {
	var p Plan
	if e := l.Validate(); e != nil {
		return p, e
	}
	b := r.Image
	if b.Format != fx.Gray8 && b.Format != fx.RGBA8 || b.SupportStride != 0 || len(b.Support) > 0 {
		return p, fx.ErrInvalid
	}
	if e := b.Validate(l); e != nil {
		return p, e
	}
	if r.Operation == "inspect" && b.Format != fx.RGBA8 || (r.Operation == "film-preview" || r.Operation == "overlay") && b.Format != fx.Gray8 {
		return p, fx.ErrInvalid
	}
	if r.Operation == "thumbnail" && (r.Value == 0 || r.Value > 32768) {
		return p, fx.ErrInvalid
	}
	q := presentationGeometry(r)
	gp, e := g.Plan(b, q, l)
	if e != nil {
		return p, e
	}
	p.WorkingBytes = gp.WorkingBytes
	p.Image = shape(q.Width, q.Height, b.Format)
	add := func(n uint64) error {
		if n > l.MaxWorkingBytes || p.WorkingBytes > l.MaxWorkingBytes-n || p.WorkingBytes+n > math.MaxInt32 {
			return fx.ErrBudget
		}
		p.WorkingBytes += n
		return nil
	}
	alloc := func(b fx.Frame) error {
		n := uint64(b.Width) * uint64(b.Height)
		if b.Width == 0 || b.Height == 0 || b.Width > 32768 || b.Height > 32768 {
			return fx.ErrInvalid
		}
		if n > l.MaxPixels || n*uint64(b.Format.Channels()) > l.MaxBufferBytes {
			return fx.ErrBudget
		}
		return add(n * uint64(b.Format.Channels()))
	}
	if r.Operation == "overlay" {
		p.Image = shape(q.Width, q.Height, fx.RGBA8)
		if e = alloc(p.Image); e != nil {
			return Plan{}, e
		}
	}
	if r.Operation == "inspect" {
		if e = alloc(shape(b.Width, b.Height, fx.RGBA8)); e != nil {
			return Plan{}, e
		}
		if r.Selection {
			a := r.Coverage
			if a.Format != fx.Gray8 || a.Width != b.Width || a.Height != b.Height || a.SupportStride != 0 || len(a.Support) > 0 {
				return Plan{}, fx.ErrInvalid
			}
			if e = a.Validate(l); e != nil {
				return Plan{}, e
			}
			if e = add(uint64(len(a.Pixels))); e != nil {
				return Plan{}, e
			}
		}
	}
	if r.Operation == "inspect" || r.Operation == "film-preview" {
		if r.Box[0] < -32768 || r.Box[1] < -32768 || r.Box[2] > 65536 || r.Box[3] > 65536 || r.Box[2] <= r.Box[0] || r.Box[3] <= r.Box[1] {
			return Plan{}, fx.ErrInvalid
		}
		p.Detail = shape(uint32(r.Box[2]-r.Box[0]), uint32(r.Box[3]-r.Box[1]), b.Format)
		if e = alloc(p.Detail); e != nil {
			return Plan{}, e
		}
	}
	return p, nil
}
func present(ctx context.Context, r Request, l fx.Limits) (Result, error) {
	if e := ctx.Err(); e != nil {
		return Result{}, e
	}
	p, e := presentationPlan(r, l)
	if e != nil {
		return Result{}, e
	}
	out := Result{WorkingBytes: p.WorkingBytes}
	alloc := func(b fx.Frame) fx.Frame { b.Pixels = make([]byte, int(b.Stride)*int(b.Height)); return b }
	check := func(x uint32) error {
		if x%256 == 0 {
			return ctx.Err()
		}
		return nil
	}
	source := r.Image
	if r.Operation == "inspect" {
		source = alloc(shape(r.Image.Width, r.Image.Height, fx.RGBA8))
		for y := uint32(0); y < source.Height; y++ {
			for x := uint32(0); x < source.Width; x++ {
				if e = check(x); e != nil {
					return Result{}, e
				}
				src := r.Image.Pixels[y*r.Image.Stride+x*4:]
				dst := source.Pixels[y*source.Stride+x*4:]
				for c, tint := range [3]int{212, 127, 142} {
					n := int(src[c])*int(src[3]) + 255*(255-int(src[3])) + 128
					v := (n + (n >> 8)) >> 8
					if r.Selection {
						a := int(r.Coverage.Pixels[y*r.Coverage.Stride+x])
						blended := int(float32(v) + float32(tint-v)*float32(.45))
						n = v*a + blended*(255-a) + 128
						v = (n + (n >> 8)) >> 8
					}
					dst[c] = byte(v)
				}
				dst[3] = 255
			}
		}
	}
	if p.Detail.Width > 0 {
		out.Detail = alloc(p.Detail)
		channels := source.Format.Channels()
		for y := uint32(0); y < p.Detail.Height; y++ {
			for x := uint32(0); x < p.Detail.Width; x++ {
				if e = check(x); e != nil {
					return Result{}, e
				}
				sx, sy := int(x)+r.Box[0], int(y)+r.Box[1]
				if sx >= 0 && sy >= 0 && sx < int(source.Width) && sy < int(source.Height) {
					copy(out.Detail.Pixels[y*out.Detail.Stride+x*channels:][:channels], source.Pixels[uint32(sy)*source.Stride+uint32(sx)*channels:][:channels])
				}
			}
		}
	}
	sample, e := g.Render(ctx, source, presentationGeometry(r), l)
	if e != nil {
		return Result{}, e
	}
	if r.Operation == "overlay" {
		out.Image = alloc(p.Image)
		for i, v := range sample.Pixels {
			if e = check(uint32(i)); e != nil {
				return Result{}, e
			}
			q := out.Image.Pixels[i*4:]
			if r.Fill {
				q[0], q[1], q[2], q[3] = 223, 157, 41, byte(math.RoundToEven(float64(v)*.48))
			} else {
				q[0], q[1], q[2], q[3] = 212, 127, 142, 255-v
			}
		}
	} else {
		out.Image = sample
	}
	if e = ctx.Err(); e != nil {
		return Result{}, e
	}
	return out, nil
}
