// Run from a separate temporary module to check the exported API and embedded
// resources. No Studio packages, repository data or working directory are used.
package main

import (
	"bytes"
	"context"
	"fmt"
	extension "github.com/goliatone/go-extension"
	"github.com/goliatone/go-extension/engines/wazero"
	fx "github.com/goliatone/go-imagefx"
	"github.com/goliatone/go-imagefx/codec"
	"github.com/goliatone/go-imagefx/kernels"
	guest "github.com/goliatone/go-imagefx/wasm"
	"github.com/goliatone/go-imagefx/wasm/abi"
)

func main() {
	if err := run(); err != nil {
		panic(err)
	}
}
func run() error {
	ctx := context.Background()
	limits := fx.DefaultLimits()
	r, err := extension.New(extension.Config{Engines: []extension.Engine{wazero.Engine{}}, Limits: guest.RuntimeLimits()})
	if err != nil {
		return err
	}
	defer r.Close()
	wasm, err := guest.New(ctx, r, limits)
	if err != nil {
		return err
	}
	request := fx.Request{Operation: fx.Operation{ID: fx.Posterize, Version: 1, Parameters: []float64{4}}, Frame: fx.Frame{Format: fx.Gray8, Width: 2, Height: 1, Stride: 2, Pixels: []byte{42, 213}}, Context: fx.Context{DPI: 300, WidthMM: 2 * 25.4 / 300, HeightMM: 25.4 / 300}}
	wire, err := abi.Encode(request, limits)
	if err != nil {
		return err
	}
	decoded, _, err := abi.Decode(wire, false, limits)
	if err != nil {
		return err
	}
	native, err := (kernels.Executor{Limits: limits}).Execute(ctx, decoded)
	if err != nil {
		return err
	}
	output, err := wasm.Execute(ctx, decoded)
	if err != nil {
		return err
	}
	if !bytes.Equal(native.Pixels, output.Pixels) {
		return fmt.Errorf("native/guest mismatch")
	}
	png, err := codec.PNGWithOptions(ctx, 2, 1, 1, output.Pixels, codec.PNGOptions{DPI: 300, Text: map[string]string{"consumer": "external"}})
	if err != nil {
		return err
	}
	image, err := (codec.Decoder{}).Decode(ctx, png)
	if err != nil {
		return err
	}
	want := []byte{output.Pixels[0], output.Pixels[0], output.Pixels[0], 255, output.Pixels[1], output.Pixels[1], output.Pixels[1], 255}
	if !bytes.Equal(image.Pixels.Pixels, want) {
		return fmt.Errorf("codec roundtrip mismatch")
	}
	fmt.Printf("external consumer: ABI, native/WASM, PNG roundtrip pass; guest %s %s\n", guest.Info().Version, guest.Info().SHA256)
	return nil
}
