// Package kernels contains deterministic portable Go implementations shared by
// the native executor and TinyGo guest. No host services or global state are used.
package kernels

import (
	"context"
	fx "github.com/goliatone/go-imagefx"
	"math"
)

type Executor struct{ Limits fx.Limits }

func (e Executor) Execute(ctx context.Context, r fx.Request) (fx.Frame, error) {
	if err := ctx.Err(); err != nil {
		return fx.Frame{}, err
	}
	p, err := fx.PlanRequest(r, e.Limits)
	if err != nil {
		return fx.Frame{}, err
	}
	r.Frame = r.Frame.Clone()
	if err = Apply(r, p, func() error { return ctx.Err() }); err != nil {
		return fx.Frame{}, err
	}
	r.Frame.Format = p.Descriptor.Output
	return r.Frame, nil
}

// Apply mutates only the owned frame pixels. The caller must validate with
// PlanRequest first. Support and row padding are retained exactly.
func Apply(r fx.Request, p fx.Plan, checkpoint func() error) error {
	if r.Operation.ID != fx.Posterize && r.Operation.ID != fx.FloydSteinberg {
		return applyCatalog(r, p, checkpoint)
	}
	f := r.Frame
	if r.Operation.ID == fx.Posterize {
		levels := int(r.Operation.Parameters[0])
		threshold := 128
		if r.Operation.Version == 3 && levels == 2 {
			var hist [256]uint64
			var count, sum uint64
			for y := uint32(0); y < f.Height; y++ {
				if e := checkpoint(); e != nil {
					return e
				}
				for x := uint32(0); x < f.Width; x++ {
					if len(f.Support) != 0 && f.Support[y*f.SupportStride+x] == 0 {
						continue
					}
					v := f.Pixels[y*f.Stride+x]
					hist[v]++
					count++
					sum += uint64(v)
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
					threshold = t + 1
				}
			}
		}
		var lut [256]byte
		for v := 0; v < 256; v++ {
			tone := v
			if r.Operation.Version == 2 && levels == 2 {
				tone = int(math.Floor(255*math.Pow(float64(v)/255, 0.75) + 0.5))
			}
			q := (2*tone*(levels-1) + 255) / (2 * 255)
			if r.Operation.Version == 3 && levels == 2 {
				q = 0
				if v >= threshold {
					q = 1
				}
			}
			lut[v] = byte((2*255*q + levels - 1) / (2 * (levels - 1)))
		}
		for y := uint32(0); y < f.Height; y++ {
			if e := checkpoint(); e != nil {
				return e
			}
			for x := uint32(0); x < f.Width; x++ {
				i := y*f.Stride + x
				f.Pixels[i] = lut[f.Pixels[i]]
			}
		}
	} else {
		cell := p.CellPx
		columns := (f.Width + cell - 1) / cell
		rows := (f.Height + cell - 1) / cell
		values, nextValues := make([]float64, columns), make([]float64, columns)
		active, nextActive := make([]bool, columns), make([]bool, columns)
		errors, below := make([]float64, columns), make([]float64, columns)
		row := func(index uint32, v []float64, a []bool) {
			for x := uint32(0); x < columns; x++ {
				v[x] = 0
				a[x] = false
			}
			if index >= rows {
				return
			}
			top, bottom := index*cell, min(f.Height, (index+1)*cell)
			for x := uint32(0); x < columns; x++ {
				left, right := x*cell, min(f.Width, (x+1)*cell)
				sum := uint64(0)
				a[x] = len(f.Support) == 0
				for y := top; y < bottom; y++ {
					for xx := left; xx < right; xx++ {
						sum += uint64(f.Pixels[y*f.Stride+xx])
						if len(f.Support) > 0 && f.Support[y*f.SupportStride+xx] > 0 {
							a[x] = true
						}
					}
				}
				v[x] = float64(sum) / float64((bottom-top)*(right-left)*255)
			}
		}
		row(0, values, active)
		for y := uint32(0); y < rows; y++ {
			if e := checkpoint(); e != nil {
				return e
			}
			row(y+1, nextValues, nextActive)
			clear(below)
			for x := uint32(0); x < columns; x++ {
				value := byte(0)
				if active[x] {
					v := values[x] + errors[x]
					q := 0.
					if v >= .5 {
						value = 255
						q = 1
					}
					err := v - q
					if x+1 < columns && active[x+1] {
						errors[x+1] += float64(err * 7 / 16)
					}
					if x > 0 && nextActive[x-1] {
						below[x-1] += float64(err * 3 / 16)
					}
					if nextActive[x] {
						below[x] += float64(err * 5 / 16)
					}
					if x+1 < columns && nextActive[x+1] {
						below[x+1] += float64(err / 16)
					}
				}
				for yy := y * cell; yy < min(f.Height, (y+1)*cell); yy++ {
					for xx := x * cell; xx < min(f.Width, (x+1)*cell); xx++ {
						f.Pixels[yy*f.Stride+xx] = value
					}
				}
			}
			values, nextValues = nextValues, values
			active, nextActive = nextActive, active
			errors, below = below, errors
		}
	}
	return checkpoint()
}
