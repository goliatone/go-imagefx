package geometry_test

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	fx "github.com/goliatone/go-imagefx"
	g "github.com/goliatone/go-imagefx/geometry"
)

// Pause at a work checkpoint, then deliver cancellation from another goroutine.
type gatedContext struct {
	context.Context
	remaining int
	entered   chan struct{}
}

func (c *gatedContext) Err() error {
	c.remaining--
	if c.remaining == 0 {
		close(c.entered)
		<-c.Done()
	}
	return c.Context.Err()
}
func TestInFlightCancellation(t *testing.T) {
	b := testFrame(127, 257)
	before := bytes.Clone(b.Pixels)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	gate := &gatedContext{ctx, 150, make(chan struct{})}
	done := make(chan error, 1)
	go func() {
		out, e := g.Resize(gate, b, 91, 67, g.Lanczos, fx.DefaultLimits())
		if len(out.Pixels) != 0 {
			done <- errors.New("cancelled output published")
		} else {
			done <- e
		}
	}()
	select {
	case <-gate.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("work checkpoint not reached")
	}
	cancel()
	select {
	case e := <-done:
		if !errors.Is(e, context.Canceled) {
			t.Fatal(e)
		}
	case <-time.After(time.Second):
		t.Fatal("cancellation did not stop work")
	}
	if !bytes.Equal(before, b.Pixels) {
		t.Fatal("input changed")
	}
}
func TestConcurrentOwnership(t *testing.T) {
	b := testFrame(31, 47)
	before := bytes.Clone(b.Pixels)
	ctx := context.Background()
	l := fx.DefaultLimits()
	want, e := g.Resize(ctx, b, 63, 19, g.Lanczos, l)
	if e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	for n := 0; n < 16; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, e := g.Resize(ctx, b, 63, 19, g.Lanczos, l)
			if e != nil || !bytes.Equal(got.Pixels, want.Pixels) {
				t.Error("concurrent output mismatch", e)
				return
			}
			got.Pixels[0] ^= 255
		}()
	}
	wg.Wait()
	if !bytes.Equal(before, b.Pixels) {
		t.Fatal("input changed")
	}
}
