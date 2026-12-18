package imagefx

import "fmt"

type Locality uint32

const (
	Point        Locality = 1
	Scanline     Locality = 2
	Neighborhood Locality = 3
	WholeFrame   Locality = 4
)

type Parameter struct {
	Name     string
	Min, Max float64
	Integer  bool
}

// Descriptor describes a reusable kernel, not a Studio plugin or print schedule.
type Descriptor struct {
	ID            uint32
	Version       uint32
	Name          string
	Input, Output Format
	Locality      Locality
	Parameters    []Parameter
}

const (
	Posterize      uint32 = 1
	FloydSteinberg uint32 = 2
)

// Descriptors returns independent metadata. No application alias/default is stored.
func Descriptors() []Descriptor {
	descriptors := append([]Descriptor{
		{Posterize, 1, "posterize", Gray8, Gray8, Point, []Parameter{{"levels", 2, 16, true}}},
		{FloydSteinberg, 1, "floyd-steinberg", Transmission8, Transmission1, Scanline, []Parameter{{"grainMm", .05, 2, false}}},
	}, catalogDescriptors()...)
	// Version two retains the explicit parameters and legacy v1, while lifting
	// shadow tones for woodcut and two-level posterization.
	for _, d := range descriptors {
		if (d.ID == Woodcut || d.ID == Posterize) && d.Version == 1 {
			d.Version = 2
			descriptors = append(descriptors, d)
		}
	}
	for _, d := range descriptors {
		if (d.ID == Woodcut || d.ID == Posterize) && d.Version == 2 {
			d.Version = 3
			if d.ID == Posterize {
				d.Locality = WholeFrame
			}
			descriptors = append(descriptors, d)
		}
		if d.ID == Halftone && d.Version == 2 {
			// Same wire format. V3 spreads Hybrid activation across the tonal range.
			d.Version = 3
			d.Parameters = append([]Parameter(nil), d.Parameters...)
			descriptors = append(descriptors, d)
			d.Version = 4
			d.Parameters = append(append([]Parameter(nil), d.Parameters...), Parameter{"hybridStrength", 0, 1.5, false})
			descriptors = append(descriptors, d)
			// V5 retains the v4 activation curve and adds independent area spread.
			d.Version = 5
			d.Parameters = append(append([]Parameter(nil), d.Parameters...), Parameter{"sizeVariation", 0, 1.5, false})
			descriptors = append(descriptors, d)
			// V6 keeps the v5 prefix, including the pass interval and both Hybrid controls.
			d.Version = 6
			d.Parameters = append(append([]Parameter(nil), d.Parameters...),
				Parameter{"rendering", 0, 1, true},
				Parameter{"sizeResponse", 0, 2, false},
				Parameter{"sizeOffsetMm", -.5, .5, false},
				Parameter{"densityContrast", -1, 1, false})
			descriptors = append(descriptors, d)
		}
		if d.ID == Stipple && d.Version == 1 {
			d.Version = 2
			descriptors = append(descriptors, d)
			d.Version = 3
			descriptors = append(descriptors, d)
			d.Version = 4
			descriptors = append(descriptors, d)
			d.Version = 5
			descriptors = append(descriptors, d)
		}
	}
	return descriptors
}
func Describe(id, version uint32) (Descriptor, error) {
	for _, d := range Descriptors() {
		if d.ID == id && d.Version == version {
			return d, nil
		}
	}
	return Descriptor{}, fmt.Errorf("%w: operation %d version %d", ErrUnsupported, id, version)
}

type Operation struct {
	ID, Version uint32
	Parameters  []float64
}
