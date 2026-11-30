package kernels

import "testing"

func TestStippleTwoPixelHighlightMatchesPublishedFormula(t *testing.T) {
	var state uint32 = 0x13579bdf
	next := func() uint32 { state ^= state << 13; state ^= state >> 17; state ^= state << 5; return state }
	for i := 0; i < 100000; i++ {
		x, y := int64(int32(next())), int64(int32(next()))
		seed := next()
		level := uint64(next() % 64)
		density := uint64(next() % 101)
		n0 := uint32(noise(x-1, y-1, seed, 5))
		n1 := uint32(noise(x, y-1, seed, 5))
		n2 := uint32(noise(x-1, y, seed, 5))
		n3 := uint32(noise(x, y, seed, 5))
		want := highlightCovered(x, y, 2, seed, level, density)
		got := highlightCoveredTwo(n0, n1, n2, n3, level, density)
		if got != want {
			t.Fatalf("x=%d y=%d seed=%d level=%d density=%d: got %v want %v", x, y, seed, level, density, got, want)
		}
	}
}
