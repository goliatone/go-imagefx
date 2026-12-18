package kernels

import (
	_ "embed"
	"encoding/binary"
	"math"
	"sort"

	fx "github.com/goliatone/go-imagefx"
)

//go:generate go run rankgen.go
//go:embed screen64.bin
var screenRanks []byte

type rankField struct{ dx, dy, sx, sy int }

func fieldFor(seed, stream uint32) rankField {
	n := noise(0, 0, seed, stream)
	return rankField{int(n & 63), int(n >> 6 & 63), 1 - 2*int(n>>12&1), 1 - 2*int(n>>13&1)}
}
func (f rankField) at(x, y int) int {
	i := ((x*f.sx + f.dx) & 63) + 64*((y*f.sy+f.dy)&63)
	return int(binary.LittleEndian.Uint16(screenRanks[2*i:]))
}

type screenSpace struct {
	w, h, cell, shape int
	co, si, norm      float64
	start, weight     float64
	samples           []uint16
	sites, gaps       rankField
}

func customScreen(r fx.Request, p fx.Plan, check func() error) error {
	f, v := r.Frame, r.Operation.Parameters
	if v[7] != 1 || v[8] != 0 {
		b, e := fx.PrepareScreen(f, v[7], v[8], false, check)
		if e != nil {
			return e
		}
		f.Pixels, f.Stride = b, f.Width
	}
	sin, cos := math.Sincos(v[2] * math.Pi / 180)
	sin, cos = math.Round(sin*65536)/65536, math.Round(cos*65536)/65536
	s := screenSpace{w: int(f.Width), h: int(f.Height), cell: int(p.CellPx), shape: int(v[1]), co: cos, si: sin, norm: 1 / (cos*cos + sin*sin), start: v[12], weight: v[13], sites: fieldFor(uint32(v[11]), 1), gaps: fieldFor(uint32(v[11]), 2)}
	if err := s.average(f, check); err != nil {
		return err
	}
	if v[0] == fx.ScreenFM {
		return s.fm(r.Frame, p.Screen, check)
	}
	return s.periodic(r, p.Screen, check)
}

// A sliding square footprint gives one mean per sampled center without
// rotating the source, a page-sized integral table or unbounded site storage.
func (s *screenSpace) average(f fx.Frame, check func() error) error {
	w, h := s.w, s.h
	s.samples = make([]uint16, w*h)
	type column struct{ sum, count int }
	cols := make([]column, w)
	update := func(y, sign int) {
		if y < 0 || y >= h {
			return
		}
		for x := 0; x < w; x++ {
			if len(f.Support) > 0 && f.Support[y*int(f.SupportStride)+x] == 0 {
				continue
			}
			cols[x].sum += sign * int(f.Pixels[y*int(f.Stride)+x])
			cols[x].count += sign
		}
	}
	left := s.cell / 2
	right := s.cell - left
	for y := 0; y < right-1; y++ {
		update(y, 1)
	}
	for y := 0; y < h; y++ {
		if err := check(); err != nil {
			return err
		}
		update(y+right-1, 1)
		update(y-left-1, -1)
		sum, count := 0, 0
		for x := 1 - right; x < w; x++ {
			if x+right <= w {
				c := cols[x+right-1]
				sum += c.sum
				count += c.count
			}
			if x > left {
				c := cols[x-left-1]
				sum -= c.sum
				count -= c.count
			}
			if x >= 0 && count > 0 {
				s.samples[y*w+x] = uint16((int64(sum)*256 + int64(count/2)) / int64(count))
			}
		}
	}
	return nil
}
func (s *screenSpace) sample(u, v float64) float64 {
	x := clamp(int(math.Floor((u*s.co-v*s.si)*s.norm)), 0, s.w-1)
	y := clamp(int(math.Floor((u*s.si+v*s.co)*s.norm)), 0, s.h-1)
	return float64(s.samples[y*s.w+x]) / 256
}
func (s *screenSpace) dose(q float64) float64 {
	return min(1., max(0., (q/255-s.start)/s.weight))
}

func (s *screenSpace) cellRanks(g fx.ScreenGeometry, hybrid bool) []int {
	c := s.cell
	ids := make([]int, c*c)
	dist := make([]float64, len(ids))
	gap := max(1, g.MinGapPx)
	if hybrid {
		gap = max(2, gap)
	}
	for i := range ids {
		ids[i] = i
		dist[i] = fx.ScreenDistance(s.shape, float64(2*(i%c)+1-c), float64(2*(i/c)+1-c))
		if s.shape == fx.ScreenSquare && (i%c+gap/2)%c < gap && (i/c+gap/2)%c < gap {
			dist[i] += float64(c * c)
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := ids[i], ids[j]
		return dist[a] < dist[b] || dist[a] == dist[b] && a < b
	})
	ranks := make([]int, len(ids))
	for rank, i := range ids {
		ranks[i] = rank
	}
	return ranks
}

// hybridArea distributes demand across a fraction a of the ranked sites.
// Solve demand = a*(floor + (pivot-floor)*a) for a, then spread area
// around the active mean. Earlier sites grow larger. The spread averages
// to zero, shrinks to zero at the pivot and never shrinks an active mark.
func hybridArea(demand, floor, pivot, strength, sizeVariation float64, rank int) float64 {
	span := pivot - floor
	a := 2 * demand / (floor + math.Sqrt(floor*floor+4*span*demand))
	u := (float64(rank) + .5) / 4096
	// Retain v3 arithmetic at the default, including mask rounding ties.
	if strength == 1 && sizeVariation == 1 {
		if u >= a {
			return 0
		}
		return floor + span*(a+(1-a)*(a-2*u))
	}

	// Interpolate occupancy toward the v2 minimum masks or, above
	// 100%, toward fewer sites filled to the pivot. Compensate in
	// area so occupancy * mean stays equal to demand.
	active := a
	if strength < 1 {
		active += (1 - strength) * (min(1., demand/floor) - a)
	} else {
		active += (strength - 1) * (demand/pivot - a)
	}
	if u >= active {
		return 0
	}
	mean := demand / active
	// Limit the symmetric spread by the nearer physical bound.
	spread := min((mean-floor)*(1-a), (pivot-mean)*a)
	// Occupancy is fixed above. Vary only the area around its mean.
	// At 150% the smallest mark reaches the floor or the largest
	// reaches the pivot. Both limiting masks remain nested as tone rises.
	if sizeVariation <= 1 {
		spread *= sizeVariation
	} else {
		limit := min(mean-floor, pivot-mean)
		spread += 2 * (sizeVariation - 1) * (limit - spread)
	}
	return mean + spread*(1-2*u/active)
}

// Adjacent quadrants share one opening. Lines use one segment per period.
func (s *screenSpace) gapRank(i, j, dx, dy int) int {
	if s.shape != fx.ScreenLine {
		if dx >= s.cell/2 {
			i++
		}
		if dy >= s.cell/2 {
			j++
		}
	}
	return s.gaps.at(i, j)
}

func (s *screenSpace) periodic(r fx.Request, g fx.ScreenGeometry, check func() error) error {
	f, v := r.Frame, r.Operation.Parameters
	hybrid, line := v[0] == fx.ScreenHybrid, s.shape == fx.ScreenLine
	ranks := s.cellRanks(g, hybrid)
	c := float64(s.cell)
	lo, hi := g.FirstTone, g.LastTone
	strength, sizeVariation := 0., 0.
	switch r.Operation.Version {
	case 3:
		strength, sizeVariation = 1, 1
	case 4:
		strength = v[14]
		if strength > 0 {
			sizeVariation = 1
		}
	case 5:
		strength, sizeVariation = v[14], v[15]
	}
	progressive := hybrid && (strength > 0 || sizeVariation > 0)
	pivot := g.HybridPivot()
	jitter := 0
	if hybrid && !line {
		// Translate the complete nested mask within the periodic reference cell.
		jitter = int(math.Floor(c * v[10] / 8))
	}
	for y := 0; y < s.h; y++ {
		if e := check(); e != nil {
			return e
		}
		for x := 0; x < s.w; x++ {
			dst := y*int(f.Stride) + x
			f.Pixels[dst] = 0
			if len(f.Support) > 0 && f.Support[y*int(f.SupportStride)+x] == 0 {
				continue
			}
			px, py := float64(x)+.5, float64(y)+.5
			u, w := px*s.co+py*s.si, py*s.co-px*s.si
			j := int(math.Floor(w / c))
			shift := 0.
			if !line && v[9] == 1 && j&1 != 0 {
				shift = c / 2
			}
			i := int(math.Floor((u - shift) / c))
			a, b := float64(i)*c+shift, float64(j)*c
			dx, dy := int(u-a), int(w-b)
			center := a + c/2
			if line {
				center = u
			}
			q := s.dose(s.sample(center, b+c/2))
			// At full density use the original whole-core rule outside
			// the printable range, including exact rank ties.
			if progressive && (strength > 0 || (q >= lo && q <= hi)) {
				if q < pivot {
					q = hybridArea(q, lo, pivot, strength, sizeVariation, s.sites.at(i, j))
				} else if q > pivot {
					q = 1 - hybridArea(1-q, 1-hi, 1-pivot, strength, sizeVariation, s.gapRank(i, j, dx, dy))
				}
			} else if q < lo {
				if hybrid {
					if s.sites.at(i, j) >= half(4096*q/lo) {
						continue
					}
				} else if q <= lo/2 {
					continue
				}
				q = lo
			} else if q > hi {
				fill := q > (1+hi)/2
				if hybrid {
					fill = s.gapRank(i, j, dx, dy) >= half(4096*(1-q)/(1-hi))
				}
				if fill {
					f.Pixels[dst] = 255
					continue
				}
				q = hi
			}
			if jitter > 0 {
				n := noise(int64(i), int64(j), uint32(v[11]), 3)
				dx = (dx + s.cell + int(n&65535)%(2*jitter+1) - jitter) % s.cell
				dy = (dy + s.cell + int(n>>16)%(2*jitter+1) - jitter) % s.cell
			}
			// Rank ties are resolved by row and column. Keep line rows whole.
			count := int(math.Ceil(q*c*c - .5))
			if line {
				count = int(math.Ceil(q*c-.5)) * s.cell
			}
			if ranks[dy*s.cell+dx] < count {
				f.Pixels[dst] = 255
			}
		}
	}
	return nil
}
