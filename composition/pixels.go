package composition

import (
	fx "github.com/goliatone/go-imagefx"
	g "github.com/goliatone/go-imagefx/geometry"
	"math"
	"strconv"
)

func (w *work) rotate(b fx.Frame, degrees float64, expand bool, f g.Filter) fx.Frame {
	if !w.check(0) {
		return fx.Frame{}
	}
	degrees = rotationDegrees(degrees)
	if degrees == 0 {
		return w.copy(b)
	}
	if degrees == 180 || (degrees == 90 || degrees == 270) && (expand || b.Width == b.Height) {
		xsize, ysize := RotationSize(b.Width, b.Height, degrees, expand)
		out := w.newFrame(xsize, ysize, b.Format)
		if w.err != nil {
			return fx.Frame{}
		}
		ch := b.Format.Channels()
		for y := uint32(0); y < ysize; y++ {
			for x := uint32(0); x < xsize; x++ {
				if !w.check(int(x)) {
					return fx.Frame{}
				}
				sx, sy := b.Width-1-x, b.Height-1-y
				if degrees == 90 {
					sx, sy = b.Width-1-y, x
				} else if degrees == 270 {
					sx, sy = y, b.Height-1-x
				}
				copy(out.Pixels[y*out.Stride+x*ch:][:ch], b.Pixels[sy*b.Stride+sx*ch:][:ch])
			}
		}
		return out
	}
	// Account for the four bounded decimal-conversion strings used by the affine.
	if !w.reserve(256) {
		return fx.Frame{}
	}
	xsize, ysize, m := rotationAffine(b.Width, b.Height, degrees, expand)
	return w.geometry(b, g.Request{Operation: g.AffineOp, Width: xsize, Height: ysize, Matrix: m, Filter: f})
}

func rotationDegrees(degrees float64) float64 {
	return math.Mod(math.Mod(degrees, 360)+360, 360)
}

// RotationSize returns the composition raster's dimensions, or zero for an invalid angle.
func RotationSize(width, height uint32, degrees float64, expand bool) (uint32, uint32) {
	if !finite(degrees) {
		return 0, 0
	}
	degrees = rotationDegrees(degrees)
	switch {
	case !expand || degrees == 0 || degrees == 180:
		return width, height
	case degrees == 90 || degrees == 270:
		return height, width
	default:
		w, h, _ := rotationAffine(width, height, degrees, true)
		return w, h
	}
}

func rotationAffine(width, height uint32, degrees float64, expand bool) (uint32, uint32, [6]float64) {
	a := -degrees * math.Pi / 180
	s, c := math.Sincos(a)
	round15 := func(v float64) float64 { n, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'f', 15, 64), 64); return n }
	m := [6]float64{round15(c), round15(s), 0, round15(-s), round15(c), 0}
	cx, cy := float64(width)/2, float64(height)/2
	m[2] = math.FMA(m[0], -cx, m[1]*-cy) + cx
	m[5] = math.FMA(m[3], -cx, m[4]*-cy) + cy
	transform := func(x, y float64) (float64, float64) {
		return math.FMA(m[0], x, m[1]*y) + m[2], math.FMA(m[3], x, m[4]*y) + m[5]
	}
	xsize, ysize := width, height
	if expand {
		lx, ly, hx, hy := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		for _, p := range [4][2]float64{{0, 0}, {float64(width), 0}, {float64(width), float64(height)}, {0, float64(height)}} {
			x, y := transform(p[0], p[1])
			lx, ly, hx, hy = min(lx, x), min(ly, y), max(hx, x), max(hy, y)
		}
		xsize, ysize = uint32(math.Ceil(hx)-math.Floor(lx)), uint32(math.Ceil(hy)-math.Floor(ly))
		m[2], m[5] = transform(-float64(int(xsize)-int(width))/2, -float64(int(ysize)-int(height))/2)
	}
	return xsize, ysize, m
}
func (w *work) place(b fx.Frame, p Placement, xsize, ysize uint32) fx.Frame {
	if !w.check(0) {
		return fx.Frame{}
	}
	angle := math.Mod(math.Mod(p.Rotation, 360)+360, 360)
	if angle != 0 || b.Width != p.Width || b.Height != p.Height {
		a := angle * math.Pi / 180
		s, c := math.Sincos(a)
		rw := math.Ceil(math.Abs(c)*float64(p.Width)+math.Abs(s)*float64(p.Height)) + 2
		rh := math.Ceil(math.Abs(s)*float64(p.Width)+math.Abs(c)*float64(p.Height)) + 2
		if b.Width != p.Width || b.Height != p.Height || rw*rh > 36000000 {
			sx, sy := float64(b.Width)/float64(p.Width), float64(b.Height)/float64(p.Height)
			m := [6]float64{sx * c, sx * s, math.FMA(-sx, math.FMA(c, p.X, s*p.Y), float64(b.Width)/2), -sy * s, sy * c, math.FMA(-sy, math.FMA(c, p.Y, -s*p.X), float64(b.Height)/2)}
			return w.geometry(b, g.Request{Operation: g.AffineOp, Width: xsize, Height: ysize, Filter: g.Bicubic, Matrix: m})
		}
		b = w.rotate(b, -angle, true, g.Bicubic)
		if w.err != nil {
			return fx.Frame{}
		}
	}
	ox, oy := int(math.RoundToEven(p.X-float64(b.Width)/2)), int(math.RoundToEven(p.Y-float64(b.Height)/2))
	out := w.newFrame(xsize, ysize, b.Format)
	if w.err != nil {
		return fx.Frame{}
	}
	left, right := max(0, ox), min(int(xsize), ox+int(b.Width))
	ch := int(b.Format.Channels())
	if left < right {
		for y := max(0, oy); y < min(int(ysize), oy+int(b.Height)); y++ {
			if !w.check(0) {
				return fx.Frame{}
			}
			copy(out.Pixels[y*int(out.Stride)+left*ch:][:(right-left)*ch], b.Pixels[(y-oy)*int(b.Stride)+(left-ox)*ch:][:(right-left)*ch])
		}
	}
	return out
}
func (w *work) gray(b fx.Frame, channel string) fx.Frame {
	out := w.newFrame(b.Width, b.Height, fx.Gray8)
	if w.err != nil {
		return fx.Frame{}
	}
	k := -1
	switch channel {
	case "R":
		k = 0
	case "G":
		k = 1
	case "B":
		k = 2
	case "A":
		k = 3
	}
	for y := uint32(0); y < b.Height; y++ {
		for x := uint32(0); x < b.Width; x++ {
			if !w.check(int(x)) {
				return fx.Frame{}
			}
			p := b.Pixels[y*b.Stride+x*4:]
			v := byte((19595*uint32(p[0]) + 38470*uint32(p[1]) + 7471*uint32(p[2]) + 32768) >> 16)
			if k >= 0 {
				v = p[k]
			}
			out.Pixels[y*out.Stride+x] = v
		}
	}
	return out
}
func (w *work) tone(b fx.Frame, t Tone) fx.Frame {
	if !w.check(0) {
		return fx.Frame{}
	}
	var sum uint64
	for y := uint32(0); y < b.Height; y++ {
		for x := uint32(0); x < b.Width; x++ {
			if !w.check(int(x)) {
				return fx.Frame{}
			}
			sum += uint64(b.Pixels[y*b.Stride+x])
		}
	}
	mean := int(float64(sum)/float64(uint64(b.Width)*uint64(b.Height)) + .5)
	var lut [256]byte
	for i := range lut {
		if !w.check(i) {
			return fx.Frame{}
		}
		v := i
		if t.Contrast != 1 {
			v = int(float32(math.FMA(float64(float32(i-mean)), float64(float32(t.Contrast)), float64(float32(mean)))))
			v = min(255, max(0, v))
		}
		lut[i] = byte(math.RoundToEven(255 * math.Pow(float64(v)/255, t.Gamma)))
	}
	out := w.newFrame(b.Width, b.Height, fx.Gray8)
	if w.err != nil {
		return fx.Frame{}
	}
	for y := uint32(0); y < b.Height; y++ {
		for x := uint32(0); x < b.Width; x++ {
			if !w.check(int(x)) {
				return fx.Frame{}
			}
			out.Pixels[y*out.Stride+x] = lut[b.Pixels[y*b.Stride+x]]
		}
	}
	return out
}
func (w *work) multiply(a, b fx.Frame) fx.Frame {
	out := w.newFrame(a.Width, a.Height, fx.Gray8)
	if w.err != nil {
		return fx.Frame{}
	}
	for y := uint32(0); y < a.Height; y++ {
		for x := uint32(0); x < a.Width; x++ {
			if !w.check(int(x)) {
				return fx.Frame{}
			}
			out.Pixels[y*out.Stride+x] = byte(uint32(a.Pixels[y*a.Stride+x]) * uint32(b.Pixels[y*b.Stride+x]) / 255)
		}
	}
	return out
}
func (w *work) support(a fx.Frame) fx.Frame {
	out := w.newFrame(a.Width, a.Height, fx.Gray8)
	if w.err != nil {
		return fx.Frame{}
	}
	for y := uint32(0); y < a.Height; y++ {
		for x := uint32(0); x < a.Width; x++ {
			if !w.check(int(x)) {
				return fx.Frame{}
			}
			if a.Pixels[y*a.Stride+x] > 0 {
				out.Pixels[y*out.Stride+x] = 255
			}
		}
	}
	return out
}
func (w *work) protection(xsize, ysize uint32, b Border) fx.Frame {
	out := w.newFrame(xsize, ysize, fx.Gray8)
	if w.err != nil {
		return fx.Frame{}
	}
	left, top := int(math.Ceil(b.Left)), int(math.Ceil(b.Top))
	right, bottom := int(xsize)-int(math.Ceil(b.Right)), int(ysize)-int(math.Ceil(b.Bottom))
	ramp := func(i, lo, hi int) byte {
		if i < lo || i >= hi {
			return 0
		}
		if b.Fade == 0 {
			return 255
		}
		return byte(math.RoundToEven(255 * min(1, float64(i-lo+1)/b.Fade, float64(hi-i)/b.Fade)))
	}
	for y := 0; y < int(ysize); y++ {
		v := ramp(y, top, bottom)
		for x := 0; x < int(xsize); x++ {
			if !w.check(x) {
				return fx.Frame{}
			}
			out.Pixels[y*int(xsize)+x] = min(v, ramp(x, left, right))
		}
	}
	return out
}
func (w *work) alpha(dst, src fx.Frame) fx.Frame {
	out := w.newFrame(dst.Width, dst.Height, fx.RGBA8)
	if w.err != nil {
		return fx.Frame{}
	}
	div255 := func(v uint32) uint32 { return ((v >> 8) + v) >> 8 }
	for y := uint32(0); y < dst.Height; y++ {
		for x := uint32(0); x < dst.Width; x++ {
			if !w.check(int(x)) {
				return fx.Frame{}
			}
			a, b, p := dst.Pixels[y*dst.Stride+x*4:], src.Pixels[y*src.Stride+x*4:], out.Pixels[y*out.Stride+x*4:]
			if b[3] == 0 {
				copy(p[:4], a[:4])
				continue
			}
			blend := uint32(a[3]) * uint32(255-b[3])
			alpha := uint32(b[3])*255 + blend
			c1 := uint32(b[3]) * 255 * 255 * 128 / alpha
			c2 := 255*128 - c1
			for c := 0; c < 3; c++ {
				v := uint32(b[c])*c1 + uint32(a[c])*c2
				p[c] = byte(div255(v+(128<<7)) >> 7)
			}
			p[3] = byte(div255(alpha + 128))
		}
	}
	return out
}
