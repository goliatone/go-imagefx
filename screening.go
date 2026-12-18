package imagefx

import "math"

// ParameterError identifies the control that can resolve a relationship error.
type ParameterError struct{ Key, Reason string }

func (e *ParameterError) Error() string {
	return ErrInvalid.Error() + ": parameter " + e.Key + ": " + e.Reason
}
func (e *ParameterError) Unwrap() error { return ErrInvalid }

const (
	ScreenAM = iota
	ScreenFM
	ScreenHybrid
)
const (
	ScreenRound = iota
	ScreenEllipse
	ScreenSquare
	ScreenDiamond
	ScreenCross
	ScreenLine
)

// ScreenGeometry is independent of phase, support and page crop. FirstTone
// and LastTone are measured on a full reference cell before support clipping.
type ScreenGeometry struct {
	MinMarkPx, MinGapPx int
	FirstTone, LastTone float64
	WorkUnits           uint64
}

// HybridPivot is the coverage at which all marks and openings meet
// on the same mask in progressive Hybrid screens. Asymmetric minimums move this point.
func (g ScreenGeometry) HybridPivot() float64 {
	return (g.FirstTone + g.LastTone) / 2
}

// ScreenDistance uses half-width units. The squared value avoids square
// roots in the per-pixel loop. Lines are infinite except for FM stamps.
func ScreenDistance(shape int, x, y float64) float64 {
	x, y = math.Abs(x), math.Abs(y)
	switch shape {
	case ScreenEllipse:
		return x*x + 4*y*y
	case ScreenSquare:
		return max(x*x, y*y)
	case ScreenDiamond:
		return (x + y) * (x + y)
	case ScreenCross:
		return max(x*x, y*y, 9*min(x*x, y*y))
	case ScreenLine:
		return y * y
	}
	return x*x + y*y
}

func planScreen(r Request, p *Plan) error {
	v, dpi := r.Operation.Parameters, r.Context.DPI
	if v[13] <= 0 || v[12]+v[13] > 1+1e-12 {
		return &ParameterError{"phaseWeight", "Invalid exposure interval."}
	}
	// Contrast is a whole percentage on the normalized wire, even when dormant.
	if r.Operation.Version == 6 && v[19] != math.Round(v[19]*100)/100 {
		return &ParameterError{"densityContrast", "Use whole percentage points."}
	}
	mode, shape := int(v[0]), int(v[1])
	g := &p.Screen
	g.MinMarkPx = int(math.Ceil(v[5] * dpi / 25.4))
	g.MinGapPx = int(math.Ceil(v[6] * dpi / 25.4))
	floor := 1
	if mode == ScreenHybrid {
		floor = 2
	}
	m, hole := max(floor, g.MinMarkPx), max(floor, g.MinGapPx)
	envelope := m
	switch shape {
	case ScreenEllipse:
		envelope = 2 * m
	case ScreenDiamond:
		envelope = int(math.Ceil(float64(m) * math.Sqrt2))
	case ScreenCross:
		envelope = 3 * m
	}
	n := uint64(r.Frame.Width) * uint64(r.Frame.Height)
	g.WorkUnits = n * 2
	// Tight source, destination, optional detail plane and strip accumulators.
	p.ScratchBytes = n*3 + uint64(r.Frame.Width)*32 + 256*1024
	if mode == ScreenFM {
		width := int(math.Floor(v[4]*dpi/25.4 + .5))
		if width < envelope || width < hole {
			return &ParameterError{"markMm", "Enlarge the stamp or reduce the minimum stroke or gap."}
		}
		p.CellPx = uint32(width)
		g.LastTone = 1
		if g.MinGapPx > 0 {
			span := min(24, int(math.Ceil(8*StampRadius(shape)*float64(g.MinGapPx)/float64(width))))
			g.LastTone = float64(gapAreas[shape][span-1]) / 65536
		}
		// Screen-space candidate boxes, including both boundaries.
		tests := uint64([6]int{16, 36, 9, 25, 49, 27}[shape])
		g.WorkUnits += (n + 256*256) * ((tests + 7) / 8)
		return nil
	}
	raw := dpi / v[3]
	if raw < 4 || raw > 256 {
		return &ParameterError{"lpi", "Choose a frequency giving 4 to 256 pixels per period."}
	}
	cell := int(math.RoundToEven(raw))
	if envelope+hole > cell {
		return &ParameterError{"lpi", "Lower the frequency or reduce the minimum stroke or gap."}
	}
	p.CellPx = uint32(cell)
	p.ScratchBytes += uint64(cell*cell) * 64
	// The first mask fits the specified envelope. The terminal mask stops
	// before reaching the reserved corner opening (a strip for lines).
	if shape == ScreenLine {
		g.FirstTone = float64(m) / float64(cell)
		g.LastTone = 1 - float64(hole)/float64(cell)
	} else {
		low := float64(envelope * envelope)
		edge := float64(cell - hole)
		high := ScreenDistance(shape, edge, edge)
		first, last := 0, 0
		for y := 0; y < cell; y++ {
			for x := 0; x < cell; x++ {
				d := ScreenDistance(shape, float64(2*x+1-cell), float64(2*y+1-cell))
				if d <= low {
					first++
				}
				if d < high {
					last++
				}
			}
		}
		area := cell * cell
		if shape == ScreenSquare {
			// Square edges tie along the whole perimeter. Reserve only
			// the corner opening, not an entire ring at the same rank.
			last = area - hole*hole
		}
		g.FirstTone = float64(max(1, first)) / float64(area)
		g.LastTone = float64(min(area-1, last)) / float64(area)
	}
	if g.FirstTone >= g.LastTone {
		return &ParameterError{"lpi", "Lower the frequency to leave room for tonal growth."}
	}
	return nil
}

// StampRadius is the nominal half-width measured in lattice steps.
func StampRadius(shape int) float64 {
	return [6]float64{math.Sqrt2, math.Sqrt(5), 1, 2, 3, 1}[shape]
}

const StampOffsetX, StampOffsetY = .131, .347
