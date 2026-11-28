package composition

// Filled ellipse and wide-line scan conversion ported from Pillow 13.0.0
// libImaging/Draw.c. See LICENSE.pillow; inclusion and rounding are intentional.
import (
	fx "github.com/goliatone/go-imagefx"
	"math"
)

func (w *work) hline(b fx.Frame, x0, y, x1 int) {
	if y < 0 || y >= int(b.Height) || x1 < 0 || x0 >= int(b.Width) {
		return
	}
	for x := max(0, x0); x <= min(int(b.Width)-1, x1); x++ {
		if !w.check(x - max(0, x0)) {
			return
		}
		ink := byte(255)
		if w.painting {
			ink = w.ink
		}
		b.Pixels[y*int(b.Stride)+x] = ink
	}
}

type quarter struct {
	a, b, cx, cy, ex, ey int
	a2, b2, a2b2         int64
	done                 bool
}

func newQuarter(a, b int) quarter {
	return quarter{a: a, b: b, cx: a, cy: b % 2, ex: a % 2, ey: b, a2: int64(a) * int64(a), b2: int64(b) * int64(b), a2b2: int64(a) * int64(a) * int64(b) * int64(b), done: a < 0 || b < 0}
}
func (q *quarter) delta(x, y int) int64 {
	v := q.a2*int64(y)*int64(y) + q.b2*int64(x)*int64(x) - q.a2b2
	if v < 0 {
		return -v
	}
	return v
}
func (q *quarter) next() (int, int, bool) {
	if q.done {
		return 0, 0, false
	}
	x, y := q.cx, q.cy
	if x == q.ex && y == q.ey {
		q.done = true
	} else {
		nx, ny := x, y+2
		d := q.delta(nx, ny)
		if nx > 1 {
			if v := q.delta(x-2, y+2); d > v {
				nx, ny, d = x-2, y+2, v
			}
			if v := q.delta(x-2, y); d > v {
				nx, ny = x-2, y
			}
		}
		q.cx, q.cy = nx, ny
	}
	return x, y, true
}
func (w *work) ellipse(b fx.Frame, x0, y0, x1, y1 int) {
	if !w.check(0) {
		return
	}
	a, bb := x1-x0, y1-y0
	if a < 0 || bb < 0 || a+bb < 1 {
		return
	}
	q := newQuarter(a, bb)
	r, y, ok := q.next()
	count := 0
	for ok {
		if !w.check(count) {
			return
		}
		count++
		yy, rr := y, r
		for {
			count++
			if !w.check(count) {
				return
			}
			nx, ny, more := q.next()
			if !more {
				ok = false
				break
			}
			if ny > yy {
				r, y = nx, ny
				break
			}
		}
		// Filled ellipses have no interior quarter: join the two half spans.
		w.hline(b, x0+(-rr+a)/2, y0+(-yy+bb)/2, x0+(rr+a)/2)
		if yy > 0 {
			w.hline(b, x0+(-rr+a)/2, y0+(yy+bb)/2, x0+(rr+a)/2)
		}
	}
}
func roundUp(v float64) int   { return int(math.Copysign(math.Floor(math.Abs(v)+.5), v)) }
func roundDown(v float64) int { return int(math.Copysign(math.Ceil(math.Abs(v)-.5), v)) }

type edge struct {
	x0, y0, xmin, xmax, ymin, ymax int
	dx                             float32
}

func makeEdge(x0, y0, x1, y1 int) edge {
	e := edge{x0: x0, y0: y0, xmin: min(x0, x1), xmax: max(x0, x1), ymin: min(y0, y1), ymax: max(y0, y1)}
	if y1 != y0 {
		e.dx = float32(x1-x0) / float32(y1-y0)
	}
	return e
}
func edgeX(e edge, y int) float32 {
	return float32(math.FMA(float64(float32(y-e.y0)), float64(e.dx), float64(float32(e.x0))))
}
func (w *work) polygon(b fx.Frame, vertices [4][2]int) {
	var edges [4]edge
	var table [4]edge
	n := 0
	ymin, ymax := int(b.Height)-1, 0
	for i := range edges {
		v, v2 := vertices[i], vertices[(i+1)%4]
		e := makeEdge(v[0], v[1], v2[0], v2[1])
		edges[i] = e
		ymin = min(ymin, e.ymin)
		ymax = max(ymax, e.ymax)
		if e.ymin == e.ymax {
			w.hline(b, e.xmin, e.ymin, e.xmax)
		} else {
			table[n] = e
			n++
		}
	}
	ymin = max(0, ymin)
	ymax = min(int(b.Height), ymax)
	for y := ymin; y <= ymax; y++ {
		if !w.check(0) {
			return
		}
		var xx [8]float32
		j := 0
		for i := 0; i < n; i++ {
			e := table[i]
			if y < e.ymin || y > e.ymax {
				continue
			}
			xx[j] = edgeX(e, y)
			j++
			if y == e.ymax && y < ymax {
				xx[j] = xx[j-1]
				j++
			} else if (y == e.ymin || y == e.ymax) && e.dx != 0 {
				for k := 0; k < i; k++ {
					other := table[k]
					if (y != other.ymin && y != other.ymax) || other.dx == 0 {
						continue
					}
					if math.Round(float64(xx[j-1])) == math.Round(float64(edgeX(other, y))) {
						offset := 1
						if y == e.ymax {
							offset = -1
						}
						adj := edgeX(e, y+offset)
						if y+offset >= other.ymin && y+offset <= other.ymax {
							adj2 := edgeX(other, y+offset)
							if xx[j-1] > adj+1 && xx[j-1] > adj2+1 {
								xx[j-1] = float32(math.Round(float64(max(adj, adj2)))) + 1
							} else if xx[j-1] < adj-1 && xx[j-1] < adj2-1 {
								xx[j-1] = float32(math.Round(float64(min(adj, adj2)))) - 1
							}
						}
						break
					}
				}
			}
		}
		// Tiny fixed array: insertion sort avoids interface/closure allocations.
		for i := 1; i < j; i++ {
			for k := i; k > 0 && xx[k] < xx[k-1]; k-- {
				xx[k], xx[k-1] = xx[k-1], xx[k]
			}
		}
		for i := 1; i < j; i += 2 {
			w.hline(b, roundUp32(xx[i-1]), y, roundDown32(xx[i]))
		}
	}
}
func (w *work) line(b fx.Frame, x0, y0, x1, y1, width int) {
	if !w.check(0) {
		return
	}
	dx, dy := x1-x0, y1-y0
	if width <= 1 {
		xs, ys := 1, 1
		if dx < 0 {
			xs = -1
		}
		if dy < 0 {
			ys = -1
		}
		dx, dy = abs(dx), abs(dy)
		if dx > dy {
			e := 2*dy - dx
			for i := 0; i <= dx; i++ {
				if !w.check(i) {
					return
				}
				w.hline(b, x0, y0, x0)
				if e >= 0 {
					y0 += ys
					e -= 2 * dx
				}
				e += 2 * dy
				x0 += xs
			}
		} else {
			e := 2*dx - dy
			for i := 0; i <= dy; i++ {
				if !w.check(i) {
					return
				}
				w.hline(b, x0, y0, x0)
				if e >= 0 {
					x0 += xs
					e -= 2 * dy
				}
				e += 2 * dx
				y0 += ys
			}
		}
		return
	}
	if dx == 0 && dy == 0 {
		w.hline(b, x0, y0, x0)
		return
	}
	hyp := math.Hypot(float64(dx), float64(dy))
	small := float64(width-1) / 2
	maxRatio, minRatio := float64(roundUp(small))/hyp, float64(roundDown(small))/hyp
	dxmin, dxmax := roundDown(minRatio*float64(dy)), roundDown(maxRatio*float64(dy))
	dymin, dymax := roundDown(minRatio*float64(dx)), roundDown(maxRatio*float64(dx))
	w.polygon(b, [4][2]int{{x0 - dxmin, y0 + dymax}, {x1 - dxmin, y1 + dymax}, {x1 + dxmax, y1 - dymin}, {x0 + dxmax, y0 - dymin}})
}

// The native polygon intersections are float32: the positive branches round
// the +/- half before promotion to floor/ceil. Wide-line geometry uses doubles.
func roundUp32(v float32) int {
	if v >= 0 {
		return int(math.Floor(float64(v + .5)))
	}
	return roundUp(float64(v))
}
func roundDown32(v float32) int {
	if v >= 0 {
		return int(math.Ceil(float64(v - .5)))
	}
	return roundDown(float64(v))
}
