package composition

import (
	fx "github.com/goliatone/go-imagefx"
	g "github.com/goliatone/go-imagefx/geometry"
	"math"
)

func (w *work) mask(m Mask, x, y uint32) fx.Frame {
	if !w.check(0) {
		return fx.Frame{}
	}
	var keep fx.Frame
	if m.Shape == "all" {
		keep = w.newFrame(x, y, fx.Gray8)
		for n := range keep.Pixels {
			if !w.check(n) {
				return fx.Frame{}
			}
			keep.Pixels[n] = 255
		}
	} else {
		sw, sh := workingSize(m.Placement.Width, m.Placement.Height)
		var local fx.Frame
		if m.Shape == "image" {
			local = w.resize(m.Image, sw, sh, g.Lanczos)
		} else {
			local = w.newFrame(sw, sh, fx.Gray8)
			if w.err != nil {
				return fx.Frame{}
			}
			if m.Shape == "rectangle" {
				for n := range local.Pixels {
					if !w.check(n) {
						return fx.Frame{}
					}
					local.Pixels[n] = 255
				}
			} else {
				w.ellipse(local, 0, 0, int(sw)-1, int(sh)-1)
			}
		}
		keep = w.place(local, m.Placement, x, y)
	}
	for _, s := range m.Strokes {
		paint := w.newFrame(x, y, fx.Gray8)
		if w.err != nil {
			return fx.Frame{}
		}
		for j := 0; j+1 < len(s.Points); j++ {
			a, b := s.Points[j], s.Points[j+1]
			w.line(paint, int(a[0]), int(a[1]), int(b[0]), int(b[1]), s.Diameter)
		}
		radius := float64(s.Diameter) / 2
		for _, p := range s.Points {
			w.ellipse(paint, int(p[0]-radius), int(p[1]-radius), int(p[0]+radius), int(p[1]+radius))
		}
		if s.Softness != 0 {
			paint = w.blur(paint, float64(s.Diameter)*s.Softness/4)
		}
		if w.err != nil {
			return fx.Frame{}
		}
		for n, v := range paint.Pixels {
			if !w.check(n) {
				return fx.Frame{}
			}
			if s.Keep {
				keep.Pixels[n] = max(keep.Pixels[n], v)
			} else {
				keep.Pixels[n] = byte(int(keep.Pixels[n]) * int(255-v) / 255)
			}
		}
	}
	if m.Expand != 0 {
		mw, mh := m.MorphWidth, m.MorphHeight
		if mw == 0 {
			mw, mh = x, y
		}
		reduced := w.resize(keep, mw, mh, g.Box)
		reduced = w.morph(reduced, abs(m.Expand), m.Expand > 0)
		keep = w.resize(reduced, x, y, g.Bilinear)
	}
	if m.Feather != 0 {
		keep = w.blur(keep, m.Feather)
	}
	return keep
}
func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
func (w *work) morph(b fx.Frame, r int, expand bool) fx.Frame {
	if !w.check(0) {
		return fx.Frame{}
	}
	current := b
	for axis := 0; axis < 2; axis++ {
		out := w.newFrame(b.Width, b.Height, fx.Gray8)
		length, lines := int(b.Width), int(b.Height)
		if axis == 1 {
			length, lines = lines, length
		}
		if !w.reserve(uint64(length+2*r) * 4) {
			return fx.Frame{}
		}
		queue := make([]int32, length+2*r)
		index := func(line, pos int, stride uint32) int {
			pos = min(length-1, max(0, pos))
			if axis == 0 {
				return line*int(stride) + pos
			}
			return pos*int(stride) + line
		}
		for line := 0; line < lines; line++ {
			head, tail := 0, 0
			for i := -r; i < length+r; i++ {
				if !w.check(i + r) {
					return fx.Frame{}
				}
				v := current.Pixels[index(line, i, current.Stride)]
				for tail > head {
					if !w.check(tail) {
						return fx.Frame{}
					}
					old := current.Pixels[index(line, int(queue[tail-1]), current.Stride)]
					if expand && old > v || !expand && old < v {
						break
					}
					tail--
				}
				queue[tail] = int32(i)
				tail++
				for head < tail && int(queue[head]) < i-2*r {
					head++
				}
				if pos := i - r; pos >= 0 {
					out.Pixels[index(line, pos, out.Stride)] = current.Pixels[index(line, int(queue[head]), current.Stride)]
				}
			}
		}
		current = out
	}
	return current
}

// Three extended-box passes per axis, preserving native float32 radius and
// 24-bit integer weights. The input is never used as mutable scratch.
func (w *work) blur(b fx.Frame, radius float64) fx.Frame {
	if !w.check(0) {
		return fx.Frame{}
	}
	r := float32(radius)
	sigma := float32(float32(r*r) / 3)
	length := float32(math.Sqrt(12*float64(sigma) + 1))
	l := float32(math.Floor(float64(float32(length-1)) / 2))
	a := float32(float32(2*l+1) * float32(float32(l*float32(l+1))-float32(3*sigma)))
	a = float32(a / float32(6*float32(sigma-float32(float32(l+1)*float32(l+1)))))
	br := float32(l + a)
	integer := int(br)
	ww := uint32(float32(1<<24) / float32(br*2+1))
	fw := (uint32(1<<24) - uint32(integer*2+1)*ww) / 2
	current := b
	for axis := 0; axis < 2; axis++ {
		for pass := 0; pass < 3; pass++ {
			out := w.newFrame(b.Width, b.Height, fx.Gray8)
			if w.err != nil {
				return fx.Frame{}
			}
			length, lines := int(b.Width), int(b.Height)
			if axis == 1 {
				length, lines = lines, length
			}
			index := func(line, pos int, stride uint32) int {
				pos = max(0, min(length-1, pos))
				if axis == 0 {
					return line*int(stride) + pos
				}
				return pos*int(stride) + line
			}
			for line := 0; line < lines; line++ {
				var acc uint32
				acc = uint32(current.Pixels[index(line, 0, current.Stride)]) * uint32(integer+1)
				for j := 1; j <= min(integer, length-1); j++ {
					if !w.check(j) {
						return fx.Frame{}
					}
					acc += uint32(current.Pixels[index(line, j, current.Stride)])
				}
				if integer >= length {
					acc += uint32(integer-length+1) * uint32(current.Pixels[index(line, length-1, current.Stride)])
				}
				for x := 0; x < length; x++ {
					if !w.check(x) {
						return fx.Frame{}
					}
					if x > 0 {
						acc += uint32(current.Pixels[index(line, x+integer, current.Stride)])
						acc -= uint32(current.Pixels[index(line, x-integer-1, current.Stride)])
					}
					far := uint32(current.Pixels[index(line, x-integer-1, current.Stride)]) + uint32(current.Pixels[index(line, x+integer+1, current.Stride)])
					out.Pixels[index(line, x, out.Stride)] = byte((acc*ww + far*fw + (1 << 23)) >> 24)
				}
			}
			current = out
		}
	}
	return current
}
