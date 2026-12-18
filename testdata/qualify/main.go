// Run separately per workload to measure component peak RSS, not full rendering.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	extension "github.com/goliatone/go-extension"
	"github.com/goliatone/go-extension/engines/wazero"
	fx "github.com/goliatone/go-imagefx"
	"github.com/goliatone/go-imagefx/kernels"
	guest "github.com/goliatone/go-imagefx/wasm"
	"os"
	"runtime"
	"sync"
	"syscall"
	"time"
)

func main() {
	width := flag.Uint("width", 4000, "pixels")
	height := flag.Uint("height", 3000, "pixels")
	concurrency := flag.Int("concurrency", 1, "simultaneous requests")
	engine := flag.String("engine", "wasm", "native or wasm")
	stripeBytes := flag.Uint64("stripe-bytes", 0, "opt-in qualified stripe wire bound")
	op := flag.Uint("operation", 2, "1 posterize; 2 Floyd-Steinberg")
	flag.Parse()
	if *width == 0 || *height == 0 || uint64(*width)*uint64(*height) > 40_000_000 || *concurrency < 1 || *concurrency > 2 || (*op != 1 && *op != 2 && *op != 18 && *op != 20) {
		panic("invalid qualification arguments")
	}
	ctx := context.Background()
	var executor fx.Executor = kernels.Executor{Limits: fx.DefaultLimits()}
	if *engine == "wasm" {
		r, e := extension.New(extension.Config{Engines: []extension.Engine{wazero.Engine{}}, Limits: guest.RuntimeLimits()})
		must(e)
		defer r.Close()
		executor, e = guest.New(ctx, r, fx.DefaultLimits())
		must(e)
	} else if *engine != "native" {
		panic("unknown engine")
	}
	if *stripeBytes > 0 {
		executor = fx.Striped{Executor: executor, MaxBytes: *stripeBytes, Limits: fx.DefaultLimits()}
	}
	requests := make([]fx.Request, *concurrency)
	for i := range requests {
		w, h := uint32(*width), uint32(*height)
		f := fx.Frame{Format: fx.Transmission8, Width: w, Height: h, Stride: w, Pixels: make([]byte, w*h), SupportStride: w, Support: make([]byte, w*h)}
		for j := range f.Pixels {
			f.Pixels[j] = byte((j*73 + j/int(w)*29) % 256)
			f.Support[j] = 255
		}
		param := .05
		if *op == 1 {
			f.Format = fx.Gray8
			param = 4
		}
		if *op == 18 || *op == 20 {
			f.Format = fx.RGBA8
			f.Stride = w * 4
			f.Pixels = make([]byte, w*h*4)
			for j := range f.Pixels {
				f.Pixels[j] = byte((j*73 + j/int(w)*29) % 256)
			}
		}
		requests[i] = fx.Request{Operation: fx.Operation{ID: uint32(*op), Version: 1, Parameters: []float64{param}}, Frame: f, Context: fx.Context{DPI: 600, WidthMM: float64(w) * 25.4 / 600, HeightMM: float64(h) * 25.4 / 600, Seed: 137}}
		if *op == 18 {
			requests[i].Operation.Parameters = []float64{0, 32, .2}
		}
		if *op == 20 {
			requests[i].Operation.Parameters = []float64{1, .2, 20}
		}
	}
	plan, e := fx.PlanRequest(requests[0], fx.DefaultLimits())
	must(e)
	samples := []float64{}
	hashes := make([]string, *concurrency)
	for run := 0; run < 3; run++ {
		start := time.Now()
		var wg sync.WaitGroup
		for i := range requests {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				f, e := executor.Execute(ctx, requests[i])
				must(e)
				hash := fmt.Sprintf("%x", sha256.Sum256(f.Pixels))
				if run > 0 && hashes[i] != hash {
					panic("unstable pixels")
				}
				hashes[i] = hash
			}(i)
		}
		wg.Wait()
		samples = append(samples, float64(time.Since(start).Microseconds())/1000)
	}
	var usage syscall.Rusage
	must(syscall.Getrusage(syscall.RUSAGE_SELF, &usage))
	rss := uint64(usage.Maxrss)
	if runtime.GOOS == "linux" {
		rss *= 1024
	}
	must(json.NewEncoder(os.Stdout).Encode(map[string]any{"engine": *engine, "operation": *op, "width": *width, "height": *height, "concurrency": *concurrency, "milliseconds": samples, "peakRssBytes": rss, "planWorkingBytesPerRequest": plan.WorkingBytes, "planGuestBytes": plan.GuestBytes, "hashes": hashes, "artifact": guest.Info().SHA256}))
}
func must(e error) {
	if e != nil {
		panic(e)
	}
}
