package kernels

import fx "github.com/goliatone/go-imagefx"

// Keep stipple in its own loop. In the shared catalog loop, wazero v1.12
// on arm64 compiled the same guest to different pixels than its interpreter.
func stipple(r fx.Request, check func() error) error {
	f, v, c := r.Frame, r.Operation.Parameters, r.Context
	pitch := int64(max(2, half(v[4]*c.DPI/25.4)))
	s := stippleScreen{
		version:  r.Operation.Version,
		seed:     uint32(v[3]),
		density:  uint64(v[0]),
		pitch:    pitch,
		diameter: int64(min(int(pitch/2), max(1, half(v[1]*c.DPI/25.4)))),
	}
	if s.version >= 2 {
		s.initSizes(int64(v[0]))
	}
	if s.version >= 5 && s.diameter == 2 && f.Width >= 512 {
		s.rows = &stippleRows{chunk: -1, a: make([]uint32, 513), b: make([]uint32, 513)}
	}
	for y := uint32(0); y < f.Height; y++ {
		if err := check(); err != nil {
			return err
		}
		for x := uint32(0); x < f.Width; x++ {
			if s.version >= 2 && x > 0 && x%4096 == 0 {
				if err := check(); err != nil {
					return err
				}
			}
			i := y*f.Stride + x
			clear := s.clear(int64(x)+c.OriginX, int64(y)+c.OriginY, x, f.Width, f.Pixels[i])
			active := len(f.Support) == 0 || f.Support[y*f.SupportStride+x] != 0
			f.Pixels[i] = 0
			if active && clear != (v[2] != 0) {
				f.Pixels[i] = 255
			}
		}
	}
	return check()
}

type stippleScreen struct {
	version, seed   uint32
	density         uint64
	pitch, diameter int64
	sizes           [256]int64
	rows            *stippleRows
}

// Round the tone-dependent diameter once per request using integer math.
// At 9600 DPI the largest allowed diameter (2 mm) is 756 pixels.
func (s *stippleScreen) initSizes(density int64) {
	for tone := range s.sizes {
		weight := int64(tone) * density
		lo, hi := int64(0), s.diameter
		for lo < hi {
			mid := (lo + hi) / 2
			if 4*s.diameter*s.diameter*weight >= (2*mid+1)*(2*mid+1)*25500 {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		s.sizes[tone] = lo
	}
}

func (s *stippleScreen) clear(x, y int64, column, width uint32, tone byte) bool {
	cx, cy := div(x, s.pitch), div(y, s.pitch)
	span := s.pitch - s.diameter + 1
	lx := x - cx*s.pitch - int64(noise32(cx, cy, s.seed, 1))%span
	ly := y - cy*s.pitch - int64(noise32(cx, cy, s.seed, 2))%span
	if s.version == 1 {
		return tone == 255 || (s.dot(lx, ly, s.diameter) && noise(cx, cy, s.seed, 0)*25500 < uint64(tone)*s.density*(1<<32))
	}
	if s.dot(lx, ly, s.sizes[tone]) {
		return true
	}
	if tone <= 192 {
		return false
	}
	level := uint64(tone - 192)
	switch s.version {
	case 2:
		return noise(cx, cy, s.seed, 5)*63 < level*(1<<32)
	case 3, 4:
		rank, count := highlightRank(x, y, s.diameter, s.seed, s.version >= 4)
		return count > 0 && rank < highlightCutoff[count][level]
	default:
		if s.rows != nil && column/512 < width/512 && tone < 255 && s.density != 0 {
			return s.rows.covered(x, y, column, s.seed, level, s.density)
		}
		return highlightCovered(x, y, s.diameter, s.seed, level, s.density)
	}
}

// Keep a fixed center across tones. V2 and v3 retain their original
// half-pixel centers and unclipped circles.
func (s *stippleScreen) dot(x, y, actual int64) bool {
	if actual == 0 {
		return false
	}
	if s.version == 1 || s.version >= 4 {
		if x < 0 || y < 0 || x >= s.diameter || y >= s.diameter {
			return false
		}
	}
	dx, dy := 2*x-(s.diameter-1), 2*y-(s.diameter-1)
	if s.version >= 4 && s.diameter%2 == 0 {
		dx--
		dy--
	}
	return dx*dx+dy*dy <= actual*actual
}

// Cache two rows of noise for full 512-column chunks of two-pixel marks.
type stippleRows struct {
	y, chunk int64
	a, b     []uint32
}

func (r *stippleRows) covered(x, y int64, column, seed uint32, level, density uint64) bool {
	chunk := int64(column / 512)
	i := column % 512
	if r.y != y || r.chunk != chunk {
		base := x - int64(i) - 1
		if r.y == y-1 && r.chunk == chunk {
			r.a, r.b = r.b, r.a
		} else {
			for j := range r.a {
				r.a[j] = noise32(int64(j)+base, y-1, seed, 5)
			}
		}
		for j := range r.b {
			r.b[j] = noise32(int64(j)+base, y, seed, 5)
		}
		r.y, r.chunk = y, chunk
	}
	return highlightCoveredTwo(r.a[i], r.a[i+1], r.b[i], r.b[i+1], level, density)
}
