package kernels

import (
	fx "github.com/goliatone/go-imagefx"
	"math"
	"math/big"
	"strconv"
)

func half(v float64) int      { return int(math.Floor(v + .5)) }
func clamp(v, lo, hi int) int { return min(hi, max(lo, v)) }
func div(a, b int64) int64 {
	q := a / b
	if a%b < 0 {
		q--
	}
	return q
}
func mod(a, b int64) int64 { return a - div(a, b)*b }
func noise(x, y int64, seed, stream uint32) uint64 {
	n := uint32(x)*0x1F123BB5 + uint32(y)*0x5F356495 + seed + stream*0x9E3779B9
	n = (n ^ (n >> 16)) * 0x45D9F3B
	n = (n ^ (n >> 16)) * 0x45D9F3B
	return uint64(n ^ (n >> 16))
}

// highlightCutoff compensates for overlapping candidates so that increasing
// candidate count does not wash out highlights. Integer arithmetic keeps native
// and guest results identical. Values are a 63-step approximation of a uniform
// distribution's union probability.
var highlightCutoff = func() [10][64]uint64 {
	var out [10][64]uint64
	for k := 1; k <= 9; k++ {
		power := func(x uint64) uint64 {
			v := uint64(1)
			for i := 0; i < k; i++ {
				v *= x
			}
			return v
		}
		total := power(63)
		for level := 1; level <= 63; level++ {
			for cutoff := uint64(1); cutoff <= 63; cutoff++ {
				if (total-power(63-cutoff))*63 >= uint64(level)*total {
					out[k][level] = cutoff
					break
				}
			}
		}
	}
	return out
}()

// highlightRank orders overlapping circular marks, each no wider than diameter.
// A half-diameter grid covers the image at full transmission. A mark's stable
// seed and radial order make highlights nested without square-cell jumps.
func highlightRank(x, y, diameter int64, seed uint32, calibrated bool) (uint64, int) {
	step := max(int64(1), diameter/2)
	gx, gy := div(x, step), div(y, step)
	offset := (diameter + 1) % 2 // half-pixel center for even diameters
	best := uint64(63)
	count := 0
	for cy := gy - 1; cy <= gy+1; cy++ {
		for cx := gx - 1; cx <= gx+1; cx++ {
			dx, dy := 2*(x-cx*step)-offset, 2*(y-cy*step)-offset
			distance := dx*dx + dy*dy
			if distance > diameter*diameter {
				continue
			}
			count++
			radial := uint64(15 * distance / (diameter * diameter))
			random := noise(cx, cy, seed, 5)
			rank := random*48/(1<<32) + radial
			if calibrated {
				// Sample the full rank range while retaining radial ordering:
				// as distance grows, a given mark can only turn on later.
				rank = radial + random*(63-radial)/(1<<32)
			}
			best = min(best, rank)
		}
	}
	return best, count
}

// highlightCovered calibrates the minimum rank against the actual radial
// distribution of its contributing marks. Q16 integer arithmetic is identical
// in native and guest builds; continuous 32-bit ranks avoid radial dead bands.
// Density scales nonwhite mark activation; pure white remains clear.
func highlightCovered(x, y, diameter int64, seed uint32, level, density uint64) bool {
	if level >= 63 {
		return true
	}
	// Zero density activates no marks below pure white.
	if density == 0 {
		return false
	}
	step := max(int64(1), diameter/2)
	gx, gy := div(x, step), div(y, step)
	offset := (diameter + 1) % 2
	best := uint64(63) << 32
	var radii [9]uint64
	count := 0
	for cy := gy - 1; cy <= gy+1; cy++ {
		for cx := gx - 1; cx <= gx+1; cx++ {
			dx, dy := 2*(x-cx*step)-offset, 2*(y-cy*step)-offset
			distance := dx*dx + dy*dy
			if distance > diameter*diameter {
				continue
			}
			radial := uint64(15 * distance / (diameter * diameter))
			radii[count] = radial
			count++
			rank := (radial << 32) + noise(cx, cy, seed, 5)*(63-radial)
			best = min(best, rank)
		}
	}
	if count == 0 {
		return false
	}
	const one = uint64(1) << 16
	full := uint64(63) << 32
	survival := one
	for _, radial := range radii[:count] {
		floor := radial << 32
		q := ((full - max(best, floor)) * one) / ((63 - radial) << 32)
		survival = (survival * q) >> 16
	}
	return (one-survival)*6300 < level*density*one
}

// Two-pixel marks have four candidates with the same radial value. Adjacent
// pixels share candidate cells, so two rolling noise rows avoid rehashing them.
func highlightCoveredTwo(n0, n1, n2, n3 uint32, level, density uint64) bool {
	if level >= 63 {
		return true
	}
	if density == 0 {
		return false
	}
	best := uint64(min(min(n0, n1), min(n2, n3)))
	const one = uint64(1) << 16
	// distance is 2, diameter squared is 4: radial floor is 7.
	rank := (uint64(7) << 32) + best*56
	q := (((uint64(63) << 32) - rank) * one) / (uint64(56) << 32)
	survival := one
	for range 4 {
		survival = (survival * q) >> 16
	}
	return (one-survival)*6300 < level*density*one
}
func luma(p []byte) int { return (int(p[0])*299 + int(p[1])*587 + int(p[2])*114 + 500) / 1000 }
func poster(v, levels int) byte {
	n := levels - 1
	q := (2*v*n + 255) / 510
	return byte((510*q + n) / (2 * n))
}
func applyCatalog(r fx.Request, p fx.Plan, check func() error) error {
	// Photographic transmission is the identity operation, including support and
	// padding. The host applies the final support clip after this kernel.
	if r.Operation.ID == fx.Photographic {
		return check()
	}
	f, v, c := r.Frame, r.Operation.Parameters, r.Context
	if r.Operation.ID == fx.Bayer4 {
		return bayer(r, p, check)
	}
	switch r.Operation.ID {
	case fx.Halftone, fx.ColorScreen:
		if r.Operation.ID == fx.Halftone && r.Operation.Version == 2 {
			return customScreen(r, p, check)
		}
		return screen(r, p, check)
	case fx.AdaptiveThreshold, fx.Photocopy:
		return localThreshold(r, check)
	case fx.Smoothing, fx.SpeckleCleanup:
		return smooth(r, check)
	case fx.Contour, fx.Woodcut:
		return contours(r, check)
	}
	var lut [256]byte
	switch r.Operation.ID {
	case fx.Levels:
		for i := range lut {
			lut[i] = byte(half(255 * math.Pow(math.Min(1, math.Max(0, (float64(i)-v[0])/(v[2]-v[0]))), v[1])))
		}
	case fx.Curves:
		xs, ys := []int{0, 64, 128, 192, 255}, []int{0, int(v[2]), int(v[1]), int(v[0]), 255}
		for j := range 4 {
			for x := xs[j]; x < xs[j+1]; x++ {
				d := xs[j+1] - xs[j]
				lut[x] = byte(ys[j] + (2*(x-xs[j])*(ys[j+1]-ys[j])+d)/(2*d))
			}
		}
		lut[255] = 255
	case fx.Solarize:
		// Python interprets the shortest stored decimal exactly, including half ties.
		weight, ok := new(big.Rat).SetString(strconv.FormatFloat(v[0], 'g', -1, 64))
		if !ok {
			return fx.ErrInvalid
		}
		for i := range lut {
			lut[i] = byte(i)
			if float64(i) < v[1] {
				continue
			}
			q := new(big.Rat).Mul(weight, big.NewRat(int64(255-2*i), 1))
			q.Add(q, big.NewRat(int64(i), 1))
			q.Add(q, big.NewRat(1, 2))
			lut[i] = byte(new(big.Int).Quo(q.Num(), q.Denom()).Uint64())
		}
	}
	sx, sy := int64(1), int64(1)
	if r.Operation.ID == fx.Grain || r.Operation.ID == fx.Distress {
		size := v[1]
		if r.Operation.ID == fx.Distress {
			size = v[2]
		}
		sx = int64(max(1, half(size*float64(f.Width)/c.WidthMM)))
		sy = int64(max(1, half(size*float64(f.Height)/c.HeightMM)))
	}
	type family struct{ nx, ny, phase int64 }
	families := []family{}
	var pitch, diameter int64
	var dotSizes [256]int64
	var stippleNoiseA, stippleNoiseB []uint32
	stippleNoiseY := int64(-1 << 63)
	stippleNoiseChunk := int64(-1)
	if r.Operation.ID == fx.Hatch {
		pitch = int64(max(2, half(v[3]*c.DPI/25.4)))
		diameter = int64(min(int(pitch/2), max(1, half(v[4]*c.DPI/25.4))))
		for _, offset := range []float64{0, 90, 45, 135}[:int(v[2])] {
			theta := math.Mod(v[0]+offset, 180) * math.Pi / 180
			sin, cos := math.Sincos(theta)
			nx, ny := int64(half(-sin*1e6)), int64(half(cos*1e6))
			families = append(families, family{nx, ny, mod(nx*mod(c.OriginX, pitch*1e6)+ny*mod(c.OriginY, pitch*1e6), pitch*1e6)})
		}
	}
	if r.Operation.ID == fx.Stipple {
		pitch = int64(max(2, half(v[4]*c.DPI/25.4)))
		diameter = int64(min(int(pitch/2), max(1, half(v[1]*c.DPI/25.4))))

		if r.Operation.Version >= 5 && diameter == 2 && f.Width >= 512 {
			stippleNoiseA = make([]uint32, 513)
			stippleNoiseB = make([]uint32, 513)
		}

		if r.Operation.Version >= 2 {
			// A per-request lookup bounds per-pixel work and computes the same
			// rounded, tone-dependent diameter using integer arithmetic.
			for tone := range dotSizes {
				weight := uint64(tone) * uint64(v[0])
				lo, hi := int64(0), diameter
				for lo < hi {
					mid := (lo + hi) / 2
					if 4*uint64(diameter*diameter)*weight >= uint64((2*mid+1)*(2*mid+1))*25500 {
						lo = mid + 1
					} else {
						hi = mid
					}
				}
				dotSizes[tone] = lo
			}
		}
	}
	for y := uint32(0); y < f.Height; y++ {
		if e := check(); e != nil {
			return e
		}
		for x := uint32(0); x < f.Width; x++ {
			if r.Operation.ID == fx.Stipple && r.Operation.Version >= 2 && x > 0 && x%4096 == 0 {
				if e := check(); e != nil {
					return e
				}
			}
			i := int(y*f.Stride + x*f.Format.Channels())
			b := f.Pixels[i:]
			active := len(f.Support) == 0 || f.Support[y*f.SupportStride+x] != 0
			switch r.Operation.ID {
			case fx.Levels, fx.Curves, fx.Solarize:
				b[0] = lut[b[0]]
			case fx.Photographic:
			case fx.Threshold:
				clear := (float64(b[0]) >= v[0]) != (v[1] != 0)
				b[0] = 0
				if clear {
					b[0] = 255
				}
			case fx.ChannelMixer:
				gray := byte(half((v[0]*float64(b[0]) + v[1]*float64(b[1]) + v[2]*float64(b[2])) / (v[0] + v[1] + v[2])))
				b[0], b[1], b[2] = gray, gray, gray
			case fx.Palette:
				if b[3] == 0 {
					continue
				}
				choice := 0
				n := int(v[8])
				if v[9] == 1 {
					choice = luma(b) * n / 256
				} else {
					best := 3*255*255 + 1
					for j := range n {
						color := int(v[j])
						distance := 0
						for k := range 3 {
							delta := int(b[k]) - ((color >> uint(16-8*k)) & 255)
							distance += delta * delta
						}
						if distance < best {
							best, choice = distance, j
						}
					}
				}
				color := int(v[choice])
				b[0], b[1], b[2] = byte(color>>16), byte(color>>8), byte(color)
			case fx.Grain, fx.Distress:
				if b[3] == 0 {
					continue
				}
				cx, cy := div(int64(x)+int64(c.OriginX), sx), div(int64(y)+int64(c.OriginY), sy)
				if r.Operation.ID == fx.Grain {
					delta := div((int64(noise(cx, cy, uint32(v[0]), 3)%255)-127)*int64(v[2])+50, 100)
					for k := range 3 {
						b[k] = byte(clamp(int(b[k])+int(delta), 0, 255))
					}
				} else if noise(cx, cy, uint32(v[1]), 4)*100 < uint64(v[0])*(1<<32) {
					target := 0
					if v[4] == 0 {
						target = 255
					}
					for k := range 3 {
						b[k] = byte((int(b[k])*(100-int(v[3])) + target*int(v[3]) + 50) / 100)
					}
				}
			case fx.Hatch:
				clear := b[0] == 255
				for j, a := range families {
					rr := mod(a.nx*int64(x)+mod(a.phase+a.ny*int64(y), pitch*1e6), pitch*1e6)
					line := 2*rr < diameter*1e6 || 2*rr >= 2*pitch*1e6-diameter*1e6
					clear = clear || (line && int(b[0])*(int(v[2])+1) >= 255*(j+1))
				}
				clear = (clear != (v[1] != 0)) && active
				b[0] = 0
				if clear {
					b[0] = 255
				}
			case fx.Stipple:
				xx, yy := int64(x)+int64(c.OriginX), int64(y)+int64(c.OriginY)
				cx, cy := div(xx, pitch), div(yy, pitch)
				lx, ly := mod(xx, pitch), mod(yy, pitch)
				seed := uint32(v[3])
				dx0, dy0 := int64(noise(cx, cy, seed, 1)%uint64(pitch-diameter+1)), int64(noise(cx, cy, seed, 2)%uint64(pitch-diameter+1))
				dx, dy := 2*(lx-dx0)-(diameter-1), 2*(ly-dy0)-(diameter-1)
				dot := lx >= dx0 && lx < dx0+diameter && ly >= dy0 && ly < dy0+diameter && dx*dx+dy*dy <= diameter*diameter
				clear := b[0] == 255 || (dot && noise(cx, cy, seed, 0)*255*100 < uint64(b[0])*uint64(v[0])*(1<<32))
				if r.Operation.Version >= 2 {
					actual := dotSizes[b[0]]
					// The center is fixed for the maximum diameter, independent of
					// input tone; smaller openings are nested in larger ones.
					ox := int64(noise(cx, cy, seed, 1) % uint64(pitch-diameter+1))
					oy := int64(noise(cx, cy, seed, 2) % uint64(pitch-diameter+1))
					ux, uy := 2*(lx-ox)-(diameter-1), 2*(ly-oy)-(diameter-1)
					if r.Operation.Version >= 4 && diameter%2 == 0 {
						// Use one fixed pixel center at every tone, and clip
						// to the maximum-diameter box. Odd-sized dots remain
						// visible, nested and physically bounded.
						ux--
						uy--
					}
					clear = actual > 0 && ux*ux+uy*uy <= actual*actual
					if r.Operation.Version >= 4 {
						clear = clear && lx >= ox && lx < ox+diameter && ly >= oy && ly < oy+diameter
					}
					if b[0] > 192 {
						if r.Operation.Version == 2 {
							clear = clear || noise(cx, cy, seed, 5)*63 < uint64(b[0]-192)*(1<<32)
						} else if r.Operation.Version >= 5 {
							// Rank against the actual geometry; marks remain
							// bounded and can merge as highlights brighten.
							if !clear && len(stippleNoiseA) != 0 && x/512 < f.Width/512 && b[0] < 255 && v[0] != 0 {
								chunk := int64(x) / 512
								if stippleNoiseY != yy || stippleNoiseChunk != chunk {
									base := chunk*512 + c.OriginX - 1
									if stippleNoiseY == yy-1 && stippleNoiseChunk == chunk {
										stippleNoiseA, stippleNoiseB = stippleNoiseB, stippleNoiseA
									} else {
										for i := range stippleNoiseA {
											stippleNoiseA[i] = uint32(noise(int64(i)+base, yy-1, seed, 5))
										}
									}
									for i := range stippleNoiseB {
										stippleNoiseB[i] = uint32(noise(int64(i)+base, yy, seed, 5))
									}
									stippleNoiseY, stippleNoiseChunk = yy, chunk
								}
								i := int(x % 512)
								clear = highlightCoveredTwo(stippleNoiseA[i], stippleNoiseA[i+1], stippleNoiseB[i], stippleNoiseB[i+1], uint64(b[0]-192), uint64(v[0]))
							} else {
								clear = clear || highlightCovered(xx, yy, diameter, seed, uint64(b[0]-192), uint64(v[0]))
							}
						} else {
							// Individual bounded marks can merge in highlights.
							rank, count := highlightRank(xx, yy, diameter, seed, r.Operation.Version >= 4)
							clear = clear || (count > 0 && rank < highlightCutoff[count][int(b[0])-192])
						}
					}
				}
				clear = (clear != (v[2] != 0)) && active
				b[0] = 0
				if clear {
					b[0] = 255
				}
			default:
				return fx.ErrUnsupported
			}
		}
	}
	return check()
}
func bayer(r fx.Request, p fx.Plan, check func() error) error {
	f := r.Frame
	cell := p.CellPx
	matrix := [16]int{0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5}
	for y := uint32(0); y < f.Height; y += cell {
		if e := check(); e != nil {
			return e
		}
		for x := uint32(0); x < f.Width; x += cell {
			sum, n := uint64(0), uint64(0)
			active := len(f.Support) == 0
			for yy := y; yy < min(f.Height, y+cell); yy++ {
				for xx := x; xx < min(f.Width, x+cell); xx++ {
					sum += uint64(f.Pixels[yy*f.Stride+xx])
					n++
					active = active || f.Support[yy*f.SupportStride+xx] != 0
				}
			}
			value := byte(0)
			if active && float64(sum)/float64(n*255) >= (float64(matrix[(y/cell%4)*4+x/cell%4])+.5)/16 {
				value = 255
			}
			for yy := y; yy < min(f.Height, y+cell); yy++ {
				for xx := x; xx < min(f.Width, x+cell); xx++ {
					f.Pixels[yy*f.Stride+xx] = value
				}
			}
		}
	}
	return check()
}
