package kernels

import (
	fx "github.com/goliatone/go-imagefx"
	"math"
)

func physical(mm float64, pixels uint32, extent float64) int {
	return max(1, half(math.Min(float64(2*pixels+2), mm*float64(pixels)/extent)))
}
func localThreshold(r fx.Request, check func() error) error {
	f, v := r.Frame, r.Operation.Parameters
	w, h := int(f.Width), int(f.Height)
	radiusParam := v[2]
	if r.Operation.ID == fx.Photocopy {
		radiusParam = v[3]
	}
	radius := max(1, half(radiusParam*r.Context.DPI/25.4))
	src := append([]byte{}, f.Pixels...)
	sums, counts := make([]int64, w), make([]int64, w)
	totals, numbers := make([]int64, w+1), make([]int64, w+1)
	add := func(y, sign int) {
		for x := 0; x < w; x++ {
			if len(f.Support) == 0 || f.Support[y*int(f.SupportStride)+x] != 0 {
				sums[x] += int64(sign) * int64(src[y*int(f.Stride)+x])
				counts[x] += int64(sign)
			}
		}
	}
	for y := 0; y < min(h, radius+1); y++ {
		if e := check(); e != nil {
			return e
		}
		add(y, 1)
	}
	for y := 0; y < h; y++ {
		if e := check(); e != nil {
			return e
		}
		if y > 0 {
			if y-radius-1 >= 0 {
				add(y-radius-1, -1)
			}
			if y+radius < h {
				add(y+radius, 1)
			}
		}
		for x := 0; x < w; x++ {
			totals[x+1] = totals[x] + sums[x]
			numbers[x+1] = numbers[x] + counts[x]
		}
		for x := 0; x < w; x++ {
			left, right := max(0, x-radius), min(w, x+radius+1)
			total, count := totals[right]-totals[left], numbers[right]-numbers[left]
			i := y*int(f.Stride) + x
			value := int64(src[i])
			invert := v[1] != 0
			clear := (value+int64(v[0]))*count >= total
			clear = value == 255 || (value != 0 && clear)
			if r.Operation.ID == fx.Photocopy {
				clear = ((100+int64(v[1]))*value-100*int64(v[0]))*count >= int64(v[1])*total
				invert = v[2] != 0
			}
			active := len(f.Support) == 0 || f.Support[y*int(f.SupportStride)+x] != 0
			f.Pixels[i] = 0
			if active && (clear != invert) {
				f.Pixels[i] = 255
			}
		}
	}
	return check()
}
func smooth(r fx.Request, check func() error) error {
	f, v := r.Frame, r.Operation.Parameters
	w, h := int(f.Width), int(f.Height)
	strength := v[2]
	if strength == 0 {
		return check()
	}
	if r.Operation.ID == fx.Smoothing && v[1] == 0 {
		return check()
	}
	src := append([]byte{}, f.Pixels...)
	blend := func(i int, mean [3]float64) {
		for k := 0; k < 3; k++ {
			f.Pixels[i+k] = byte(clamp(half(float64(float64(src[i+k])*(1-strength))+float64(mean[k]*strength)), 0, 255))
		}
	}
	if r.Operation.ID == fx.Smoothing {
		radius := int(v[1])
		for y := 0; y < h; y++ {
			if e := check(); e != nil {
				return e
			}
			for x := 0; x < w; x++ {
				i := y*int(f.Stride) + 4*x
				if src[i+3] == 0 {
					continue
				}
				total := [3]float64{}
				weight := float64(0)
				for yy := max(0, y-radius); yy < min(h, y+radius+1); yy++ {
					for xx := max(0, x-radius); xx < min(w, x+radius+1); xx++ {
						j := yy*int(f.Stride) + 4*xx
						close := true
						for k := 0; k < 3; k++ {
							if math.Abs(float64(src[j+k])-float64(src[i+k])) > v[0] {
								close = false
							}
						}
						if close {
							a := float64(src[j+3])
							weight += a
							for k := 0; k < 3; k++ {
								total[k] += float64(src[j+k]) * a
							}
						}
					}
				}
				for k := range total {
					total[k] /= math.Max(1, weight)
				}
				blend(i, total)
			}
		}
		return check()
	}
	rx, ry := physical(v[1], f.Width, r.Context.WidthMM), physical(v[1], f.Height, r.Context.HeightMM)
	sums := make([][3]float64, w)
	weights := make([]float64, w)
	totals := make([][3]float64, w+1)
	counts := make([]float64, w+1)
	add := func(y, sign int) {
		for x := 0; x < w; x++ {
			i := y*int(f.Stride) + 4*x
			a := float64(src[i+3]) * float64(sign)
			weights[x] += a
			for k := 0; k < 3; k++ {
				sums[x][k] += a * float64(src[i+k])
			}
		}
	}
	for y := 0; y < min(h, ry+1); y++ {
		if e := check(); e != nil {
			return e
		}
		add(y, 1)
	}
	for y := 0; y < h; y++ {
		if e := check(); e != nil {
			return e
		}
		if y > 0 {
			if y-ry-1 >= 0 {
				add(y-ry-1, -1)
			}
			if y+ry < h {
				add(y+ry, 1)
			}
		}
		for x := 0; x < w; x++ {
			counts[x+1] = counts[x] + weights[x]
			for k := 0; k < 3; k++ {
				totals[x+1][k] = totals[x][k] + sums[x][k]
			}
		}
		for x := 0; x < w; x++ {
			i := y*int(f.Stride) + 4*x
			if src[i+3] == 0 {
				continue
			}
			left, right := max(0, x-rx), min(w, x+rx+1)
			weight := math.Max(1, counts[right]-counts[left])
			mean := [3]float64{}
			delta := float64(0)
			for k, m := range []float64{299, 587, 114} {
				mean[k] = (totals[right][k] - totals[left][k]) / weight
				delta += float64((float64(src[i+k]) - mean[k]) * m)
			}
			if math.Abs(delta/1000) >= v[0] {
				blend(i, mean)
			}
		}
	}
	return check()
}

type gradientRow struct{ mag, gx, gy []int }

func contours(r fx.Request, check func() error) error {
	f, v, c := r.Frame, r.Operation.Parameters, r.Context
	w, h := int(f.Width), int(f.Height)
	wood := r.Operation.ID == fx.Woodcut
	threshold, width, invert := int(v[1]), v[2], v[0] != 0
	if wood {
		threshold, width, invert = int(v[3]), v[4], v[1] != 0
	}
	src := append([]byte{}, f.Pixels...)
	thresholdTone := 128
	if wood && r.Operation.Version == 3 && int(v[2]) == 2 {
		var hist [256]uint64
		var count, sum uint64
		for y := 0; y < h; y++ {
			if e := check(); e != nil {
				return e
			}
			for x := 0; x < w; x++ {
				i := y*int(f.Stride) + 4*x
				if src[i+3] == 0 || (len(f.Support) != 0 && f.Support[y*int(f.SupportStride)+x] == 0) {
					continue
				}
				tone := luma(src[i:])
				hist[tone]++
				count++
				sum += uint64(tone)
			}
		}
		var n, total uint64
		best := 0.0
		for t := 0; t < 255; t++ {
			n += hist[t]
			total += uint64(t) * hist[t]
			if n == 0 || n == count {
				continue
			}
			delta := float64(total)/float64(n) - float64(sum-total)/float64(count-n)
			score := float64(n) * float64(count-n) * delta * delta
			if score > best {
				best = score
				thresholdTone = t + 1
			}
		}
		// Retain v2's lifted threshold for dark subjects; increase it only
		// when a bright distribution provides strong evidence for doing so.
		thresholdTone = 64 + max(0, thresholdTone-100)/4
	}
	seeds := make([]byte, w*h)
	rows := [3]gradientRow{}
	keys := [3]int{-1, -1, -1}
	for i := range rows {
		rows[i] = gradientRow{make([]int, w), make([]int, w), make([]int, w)}
	}
	gradient := func(y int) gradientRow {
		if keys[y%3] == y {
			return rows[y%3]
		}
		g := rows[y%3]
		clear(g.mag)
		clear(g.gx)
		clear(g.gy)
		for x := 0; x < w; x++ {
			i := y*int(f.Stride) + 4*x
			if src[i+3] == 0 {
				continue
			}
			center := luma(src[i:])
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if dx == 0 && dy == 0 {
						continue
					}
					j := clamp(y+dy, 0, h-1)*int(f.Stride) + 4*clamp(x+dx, 0, w-1)
					delta := (luma(src[j:]) - center) * int(src[j+3])
					wx, wy := 1, 1
					if dy == 0 {
						wx = 2
					}
					if dx == 0 {
						wy = 2
					}
					g.gx[x] += dx * wx * delta
					g.gy[x] += dy * wy * delta
				}
			}
			g.mag[x] = min(255, (abs(g.gx[x])+abs(g.gy[x])+510)/1020)
		}
		keys[y%3] = y
		return g
	}
	if !wood || v[0] != 0 {
		for y := 0; y < h; y++ {
			if e := check(); e != nil {
				return e
			}
			above, here, below := gradient(max(0, y-1)), gradient(y), gradient(min(h-1, y+1))
			for x := 0; x < w; x++ {
				prev, next := max(0, x-1), min(w-1, x+1)
				before, after := 0, 0
				if abs(here.gx[x]) >= 2*abs(here.gy[x]) {
					before, after = here.mag[prev], here.mag[next]
				} else if abs(here.gy[x]) >= 2*abs(here.gx[x]) {
					before, after = above.mag[x], below.mag[x]
				} else if (here.gx[x] >= 0) == (here.gy[x] >= 0) {
					before, after = above.mag[prev], below.mag[next]
				} else {
					before, after = below.mag[prev], above.mag[next]
				}
				if here.mag[x] >= threshold && here.mag[x] > before && here.mag[x] >= after {
					seeds[y*w+x] = 1
				}
			}

		}
	}
	sx, sy := physical(width, f.Width, c.WidthMM), physical(width, f.Height, c.HeightMM)
	left, right, top, bottom := (sx-1)/2, sx/2, (sy-1)/2, sy/2
	sums := make([]int, w)
	totals := make([]int, w+1)
	add := func(y, sign int) {
		for x := 0; x < w; x++ {
			sums[x] += int(seeds[y*w+x]) * sign
		}
	}
	for y := 0; y < min(h, bottom+1); y++ {
		if e := check(); e != nil {
			return e
		}
		add(y, 1)
	}
	for y := 0; y < h; y++ {
		if e := check(); e != nil {
			return e
		}
		if y > 0 {
			if y-top-1 >= 0 {
				add(y-top-1, -1)
			}
			if y+bottom < h {
				add(y+bottom, 1)
			}
		}
		for x := 0; x < w; x++ {
			totals[x+1] = totals[x] + sums[x]
		}
		for x := 0; x < w; x++ {
			i := y*int(f.Stride) + 4*x
			if src[i+3] == 0 {
				continue
			}
			ink := totals[min(w, x+right+1)]-totals[max(0, x-left)] > 0
			value := byte(255)
			if ink != invert {
				value = 0
			}
			if wood {
				tone := luma(src[i:])
				if r.Operation.Version == 2 {
					// Preserve endpoints while making shadow detail available to
					// the same small number of carved tonal bands.
					tone = half(255 * math.Sqrt(float64(tone)/255))
				}
				if r.Operation.Version == 3 {
					tone = half(255 * math.Pow(float64(tone)/255, 0.8))
				}
				value = poster(tone, int(v[2]))
				if r.Operation.Version == 3 && int(v[2]) == 2 {
					value = 0
					if luma(src[i:]) >= thresholdTone {
						value = 255
					}
				}
				if ink {
					value = byte(half(float64(value) * (1 - v[0])))
				}
				if invert {
					value = 255 - value
				}
			}
			for k := 0; k < 3; k++ {
				f.Pixels[i+k] = value
			}
		}
	}
	return check()
}
func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
