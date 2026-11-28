package kernels

import (
	fx "github.com/goliatone/go-imagefx"
	"math"
	"sort"
	"strconv"
)

// Geometry/reduction semantics follow Pillow 13.0.0; see THIRD_PARTY.md.
type gray struct {
	w, h int
	b    []byte
}

func screen(r fx.Request, p fx.Plan, check func() error) error {
	f, v := r.Frame, r.Operation.Parameters
	// The owned request stays unchanged until the final result copy. Tight rows
	// can serve as the screen source directly, avoiding one full-frame guest copy.
	g := gray{int(f.Width), int(f.Height), f.Pixels}
	if f.Stride != f.Width {
		g.b = make([]byte, g.w*g.h)
		for y := 0; y < g.h; y++ {
			if e := check(); e != nil {
				return e
			}
			copy(g.b[y*g.w:(y+1)*g.w], f.Pixels[y*int(f.Stride):y*int(f.Stride)+g.w])
		}
	}
	pattern, angle, start, weight := 1, 0., 0., 1.
	if r.Operation.ID == fx.ColorScreen {
		angle, pattern = v[0], int(v[2])
		if pattern == 0 {
			return check()
		}
	} else {
		start, weight = v[1], v[2]
	}
	var e error
	if angle != 0 {
		g, e = rotate(g, angle, true, check)
		if e != nil {
			return e
		}
	}
	out := gray{g.w, g.h, make([]byte, len(g.b))}
	cell := int(p.CellPx)
	ranks := map[[2]int][]int{}
	for y := 0; y < g.h; y += cell {
		if e := check(); e != nil {
			return e
		}
		for x := 0; x < g.w; x += cell {
			w, h := min(cell, g.w-x), min(cell, g.h-y)
			sum := 0
			for yy := y; yy < y+h; yy++ {
				for xx := x; xx < x+w; xx++ {
					value := int(g.b[yy*g.w+xx])
					if pattern == 1 {
						value = 255 - value
					}
					sum += value
				}
			}
			n := w * h
			mean := int((uint32(sum+n/2) * uint32(float32(1<<24)/float32(n))) >> 24)
			if pattern == 2 {
				count := int(math.RoundToEven(float64(w*mean) / 255))
				left := (w - count) / 2
				for yy := y; yy < y+h; yy++ {
					for xx := left; xx < left+count; xx++ {
						out.b[yy*g.w+x+xx] = 255
					}
				}
				continue
			}
			q := 1 - float64(mean)/255
			count := int(math.RoundToEven(float64(n) * math.Min(1, math.Max(0, (q-start)/weight))))
			key := [2]int{w, h}
			rank, ok := ranks[key]
			if !ok {
				rank = make([]int, n)
				for i := range rank {
					rank[i] = i
				}
				dist := func(i int) int { dx, dy := 2*(i%w)+1-w, 2*(i/w)+1-h; return dx*dx + dy*dy }
				sort.Slice(rank, func(i, j int) bool {
					a, b := dist(rank[i]), dist(rank[j])
					return a < b || (a == b && rank[i] < rank[j])
				})
				ranks[key] = rank
			}
			for _, i := range rank[:count] {
				out.b[(y+i/w)*g.w+x+i%w] = 255
			}
		}
	}
	if angle != 0 {
		out, e = rotate(out, -angle, false, check)
		if e != nil {
			return e
		}
	}
	left, top := (out.w-int(f.Width))/2, (out.h-int(f.Height))/2
	for y := 0; y < int(f.Height); y++ {
		copy(f.Pixels[y*int(f.Stride):y*int(f.Stride)+int(f.Width)], out.b[(top+y)*out.w+left:(top+y)*out.w+left+int(f.Width)])
	}
	return check()
}
func decimal15(v float64) float64 {
	s := strconv.FormatFloat(v, 'f', 15, 64)
	r, _ := strconv.ParseFloat(s, 64)
	return r
}
func cubic(a, b, c, d, t float64) float64 {
	p2 := -a + c
	p3 := 2*(a-b) + c - d
	p4 := -a + b - c + d
	return b + float64(t*(p2+float64(t*(p3+float64(t*p4)))))
}
func rotate(g gray, angle float64, bicubic bool, check func() error) (gray, error) {
	angle = math.Mod(angle, 360)
	if angle < 0 {
		angle += 360
	}
	if angle == 0 {
		return g, nil
	}
	if angle == 90 || angle == 180 || angle == 270 {
		w, h := g.w, g.h
		if angle != 180 {
			w, h = h, w
		}
		out := gray{w, h, make([]byte, w*h)}
		for y := 0; y < h; y++ {
			if e := check(); e != nil {
				return gray{}, e
			}
			for x := 0; x < w; x++ {
				xx, yy := g.w-1-x, g.h-1-y
				if angle == 90 {
					xx, yy = g.w-1-y, x
				}
				if angle == 270 {
					xx, yy = y, g.h-1-x
				}
				out.b[y*w+x] = g.b[yy*g.w+xx]
			}
		}
		return out, nil
	}
	a := -angle * (math.Pi / 180)
	sin, cos := math.Sincos(a)
	co, si := decimal15(cos), decimal15(sin)
	m := [6]float64{co, si, 0, -si, co, 0}
	transform := func(x, y float64) (float64, float64) {
		return float64(m[0]*x) + float64(m[1]*y) + m[2], float64(m[3]*x) + float64(m[4]*y) + m[5]
	}
	cx, cy := float64(g.w)/2, float64(g.h)/2
	m[2], m[5] = transform(-cx, -cy)
	m[2] += cx
	m[5] += cy
	minx, miny, maxx, maxy := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, pt := range [][2]float64{{0, 0}, {float64(g.w), 0}, {float64(g.w), float64(g.h)}, {0, float64(g.h)}} {
		x, y := transform(pt[0], pt[1])
		minx = math.Min(minx, x)
		maxx = math.Max(maxx, x)
		miny = math.Min(miny, y)
		maxy = math.Max(maxy, y)
	}
	w, h := int(math.Ceil(maxx)-math.Floor(minx)), int(math.Ceil(maxy)-math.Floor(miny))
	m[2], m[5] = transform(-float64(w-g.w)/2, -float64(h-g.h)/2)
	out := gray{w, h, make([]byte, w*h)}
	fixed := !bicubic
	for _, pt := range [][2]float64{{0, 0}, {float64(w), 0}, {float64(w), float64(h)}, {0, float64(h)}} {
		x, y := transform(pt[0], pt[1])
		fixed = fixed && math.Abs(x) < 32768 && math.Abs(y) < 32768
	}
	var fm [6]int64
	for i, v := range m {
		fm[i] = int64(math.Floor(v*65536 + .5))
	}
	fm[2] = int64(math.Floor((m[2]+m[0]*.5+m[1]*.5)*65536 + .5))
	fm[5] = int64(math.Floor((m[5]+m[3]*.5+m[4]*.5)*65536 + .5))
	xo, yo := m[2]+m[1]*.5+m[0]*.5, m[5]+m[4]*.5+m[3]*.5
	for y := 0; y < h; y++ {
		if e := check(); e != nil {
			return gray{}, e
		}
		xx, yy := xo, yo
		for x := 0; x < w; x++ {
			if fixed {
				ix, iy := (fm[2]+int64(y)*fm[1]+int64(x)*fm[0])>>16, (fm[5]+int64(y)*fm[4]+int64(x)*fm[3])>>16
				if ix >= 0 && ix < int64(g.w) && iy >= 0 && iy < int64(g.h) {
					out.b[y*w+x] = g.b[int(iy)*g.w+int(ix)]
				}
				continue
			}
			xin, yin := xx, yy
			xx += m[0]
			yy += m[3]
			if bicubic {
				xin, yin = transform(float64(x)+.5, float64(y)+.5)
			}
			if xin < 0 || yin < 0 || xin >= float64(g.w) || yin >= float64(g.h) {
				continue
			}
			if !bicubic {
				out.b[y*w+x] = g.b[int(yin)*g.w+int(xin)]
				continue
			}
			xin -= .5
			yin -= .5
			ix, iy := int(math.Floor(xin)), int(math.Floor(yin))
			dx, dy := xin-float64(ix), yin-float64(iy)
			ix--
			iy--
			var rows [4]float64
			for j := 0; j < 4; j++ {
				sy := iy + j
				if j > 0 && (sy < 0 || sy >= g.h) {
					rows[j] = rows[j-1]
					continue
				}
				sy = clamp(sy, 0, g.h-1)
				var vv [4]float64
				for k := 0; k < 4; k++ {
					vv[k] = float64(g.b[sy*g.w+clamp(ix+k, 0, g.w-1)])
				}
				rows[j] = cubic(vv[0], vv[1], vv[2], vv[3], dx)
			}
			out.b[y*w+x] = byte(clamp(int(cubic(rows[0], rows[1], rows[2], rows[3], dy)), 0, 255))
		}
		xo += m[1]
		yo += m[4]
	}
	return out, nil
}
