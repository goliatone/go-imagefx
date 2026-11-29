package main

import (
	"bytes"
	"testing"
)

func TestStripNamePreservesOtherSections(t *testing.T) {
	custom := []byte{0, 5, 4, 'n', 'a', 'm', 'e'}
	other := []byte{0, 4, 3, 'f', 'o', 'o'}
	standard := []byte{1, 1, 0}
	input := append(append(append(append([]byte{}, wasmHeader...), custom...), standard...), other...)
	want := append(append(append([]byte{}, wasmHeader...), standard...), other...)
	got, err := stripName(input)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("got %x, want %x; error: %v", got, want, err)
	}
}

func TestStripNameRejectsMalformedInput(t *testing.T) {
	for _, suffix := range [][]byte{{0}, {0, 4, 1}, {0, 1, 2}, {0, 1, 0x80}} {
		if _, err := stripName(append(bytes.Clone(wasmHeader), suffix...)); err == nil {
			t.Fatalf("accepted malformed section %x", suffix)
		}
	}
	if _, err := stripName([]byte("bad")); err == nil {
		t.Fatal("accepted invalid header")
	}
}
