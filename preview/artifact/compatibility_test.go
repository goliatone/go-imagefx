package artifact

import (
	guest "github.com/goliatone/go-imagefx/wasm"
	"strings"
	"testing"
)

func TestCompatibilityBindsBothGuests(t *testing.T) {
	if !Compatible(guest.Info().SHA256) {
		t.Fatal("built guests do not match")
	}
	if Compatible(strings.Repeat("0", 64)) {
		t.Fatal("wrong effect guest accepted")
	}
}
