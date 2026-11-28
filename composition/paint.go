package composition

import (
	fx "github.com/goliatone/go-imagefx"
	"math"
)

// Mark is pixel-space drawing data, not a font or document recipe. Rectangle,
// ellipse and line endpoints are inclusive and truncate toward zero. Box is
// half-open. Stencil overwrites with Ink wherever Image is nonzero; paste copies it.
// Polygon accepts a triangle or quadrilateral, as used by registration artwork.
type Mark struct {
	Kind        string
	Coordinates [4]float64
	Width       int
	Ink         byte
	Image       fx.Frame
	Points      [][2]int
}

func (w *work) validatePaint(r Request) bool {
	if !w.shape(r.Width, r.Height, 1) || !w.plane(r.Image, r.Width, r.Height, fx.Gray8, true) {
		return false
	}
	if len(r.Marks) > 16384 {
		w.err = fx.ErrInvalid
		return false
	}
	if !w.reserve(uint64(len(r.Marks)) * 128) {
		return false
	}
	for i, m := range r.Marks {
		if !w.check(i) {
			return false
		}
		for _, v := range m.Coordinates {
			if !finite(v) || math.Abs(v) > 1e6 {
				w.err = fx.ErrInvalid
				return false
			}
		}
		if m.Width < 0 || m.Width > 32768 {
			w.err = fx.ErrInvalid
			return false
		}
		switch m.Kind {
		case "rectangle", "ellipse":
			if m.Coordinates[0] > m.Coordinates[2] || m.Coordinates[1] > m.Coordinates[3] {
				w.err = fx.ErrInvalid
				return false
			}
			// Ellipse integer products must fit exactly on native and WASM hosts.
			if m.Kind == "ellipse" && (m.Coordinates[2]-m.Coordinates[0] > 32768 || m.Coordinates[3]-m.Coordinates[1] > 32768) {
				w.err = fx.ErrInvalid
				return false
			}
		case "line", "box":
		case "paste", "stencil":
			if !w.input(m.Image, fx.Gray8) {
				return false
			}
		case "polygon":
			if len(m.Points) < 3 || len(m.Points) > 4 {
				w.err = fx.ErrInvalid
				return false
			}
			if !w.reserve(uint64(len(m.Points)) * 16) {
				return false
			}
			for _, p := range m.Points {
				if p[0] < -1000000 || p[0] > 1000000 || p[1] < -1000000 || p[1] > 1000000 {
					w.err = fx.ErrInvalid
					return false
				}
			}
		default:
			w.err = fx.ErrInvalid
			return false
		}
	}
	return true
}
func (w *work) paint(r Request) fx.Frame {
	var out fx.Frame
	if len(r.Image.Pixels) > 0 {
		out = w.copy(r.Image)
	} else {
		out = w.newFrame(r.Width, r.Height, fx.Gray8)
		for i := range out.Pixels {
			if !w.check(i) {
				return fx.Frame{}
			}
			out.Pixels[i] = r.Background
		}
	}
	if w.err != nil {
		return fx.Frame{}
	}
	w.painting = true
	defer func() { w.painting = false }()
	for _, m := range r.Marks {
		if !w.check(0) {
			return fx.Frame{}
		}
		w.ink = m.Ink
		x0, y0, x1, y1 := int(m.Coordinates[0]), int(m.Coordinates[1]), int(m.Coordinates[2]), int(m.Coordinates[3])
		switch m.Kind {
		case "box", "rectangle":
			if m.Kind == "rectangle" {
				x1++
				y1++
			}
			for y := max(0, y0); y < min(int(out.Height), y1); y++ {
				w.hline(out, x0, y, x1-1)
			}
		case "ellipse":
			w.ellipse(out, x0, y0, x1, y1)
		case "line":
			w.line(out, x0, y0, x1, y1, max(1, m.Width))
		case "polygon":
			var p [4][2]int
			copy(p[:], m.Points)
			if len(m.Points) == 3 {
				p[3] = p[2]
			}
			w.polygon(out, p)
		case "paste", "stencil":
			for y := max(0, -y0); y < min(int(m.Image.Height), int(out.Height)-y0); y++ {
				for x := max(0, -x0); x < min(int(m.Image.Width), int(out.Width)-x0); x++ {
					if !w.check(x - max(0, -x0)) {
						return fx.Frame{}
					}
					v := m.Image.Pixels[y*int(m.Image.Stride)+x]
					n := (y+y0)*int(out.Stride) + x + x0
					if m.Kind == "paste" {
						out.Pixels[n] = v
					} else if v > 0 {
						out.Pixels[n] = m.Ink
					}
				}
			}
		}
	}
	return out
}
