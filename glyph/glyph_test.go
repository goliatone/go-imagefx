//go:build !tinygo

package glyph

import (
	"bytes"
	"context"
	"errors"
	fx "github.com/goliatone/go-imagefx"
	"math"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func fixture(t *testing.T) Request {
	t.Helper()
	b, e := os.ReadFile("testdata/aileron-regular.ttf")
	if e != nil {
		t.Fatal(e)
	}
	return Request{Font: b, Text: "AVATAR jgy Ω", Size: 23.5, Mode: 2, X: .25, Y: .75}
}
func TestBudgetAndOwnership(t *testing.T) {
	r := fixture(t)
	l := fx.DefaultLimits()
	ctx := context.Background()
	before := bytes.Clone(r.Font)
	want, e := Render(ctx, r, l)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(before, r.Font) {
		t.Fatal("font mutated")
	}
	l.MaxWorkingBytes = want.WorkingBytes
	exact, e := Render(ctx, r, l)
	if e != nil || !reflect.DeepEqual(exact, want) {
		t.Fatal("exact working budget", e)
	}
	l.MaxWorkingBytes--
	if v, e := Render(ctx, r, l); !errors.Is(e, fx.ErrBudget) || !reflect.DeepEqual(v, Result{}) {
		t.Fatal("working budget", e)
	}
	for _, change := range []func(*fx.Limits){func(l *fx.Limits) { l.MaxPixels = 1 }, func(l *fx.Limits) { l.MaxBufferBytes = uint64(len(r.Font) - 1) }, func(l *fx.Limits) { l.MaxWorkingBytes = uint64(len(r.Font)) }} {
		l = fx.DefaultLimits()
		change(&l)
		if v, e := Render(ctx, r, l); !errors.Is(e, fx.ErrBudget) || !reflect.DeepEqual(v, Result{}) {
			t.Fatal("admission", e)
		}
	}
	want.Pixels[0] ^= 255
	again, e := Render(ctx, r, fx.DefaultLimits())
	if e != nil || bytes.Equal(want.Pixels, again.Pixels) {
		t.Fatal("output ownership", e)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := Render(ctx, r, fx.DefaultLimits())
			if e != nil || !reflect.DeepEqual(v, again) {
				t.Error("concurrent instance", e)
			}
		}()
	}
	wg.Wait()
}
func TestCancellationAndRecovery(t *testing.T) {
	r := fixture(t)
	l := fx.DefaultLimits()
	if _, e := Render(context.Background(), r, l); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if v, e := Render(ctx, r, l); !errors.Is(e, context.Canceled) || !reflect.DeepEqual(v, Result{}) {
		t.Fatal(e)
	}
	long := r
	long.Text = strings.Repeat("W", 4096)
	long.Size = 48
	long.Mode = 0
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	timer := time.AfterFunc(10*time.Millisecond, cancel)
	defer timer.Stop()
	started := time.Now()
	v, e := Render(ctx, long, l)
	if !errors.Is(e, context.Canceled) || !reflect.DeepEqual(v, Result{}) || time.Since(started) > 2*time.Second {
		t.Fatal("executing cancellation", e, time.Since(started))
	}
	if _, e = Render(context.Background(), r, l); e != nil {
		t.Fatal("fresh recovery", e)
	}
}
func TestInvalidFontAndRequests(t *testing.T) {
	r := fixture(t)
	l := fx.DefaultLimits()
	for _, mutate := range []func(*Request){func(r *Request) { r.Font = nil }, func(r *Request) { r.Font = []byte("bad font") }, func(r *Request) { r.Font = r.Font[:64] }, func(r *Request) { r.Text = "\xff" }, func(r *Request) { r.Text = strings.Repeat("x", 4097) }, func(r *Request) { r.Size = math.NaN() }, func(r *Request) { r.Size = 2049 }, func(r *Request) { r.X = 1 }, func(r *Request) { r.Y = math.Inf(-1) }, func(r *Request) { r.Mode = 3 }} {
		q := r
		mutate(&q)
		if v, e := Render(context.Background(), q, l); !errors.Is(e, fx.ErrInvalid) || !reflect.DeepEqual(v, Result{}) {
			t.Fatal("invalid accepted", e)
		}
	}
	v, e := Render(context.Background(), r, l)
	if e != nil {
		t.Fatal("recovery", e)
	}
	for _, mutate := range []func(*Result){func(v *Result) { v.Pixels = v.Pixels[:1] }, func(v *Result) { v.Width = -1 }, func(v *Result) { v.WorkingBytes = 0 }, func(v *Result) { v.WorkingBytes = l.MaxWorkingBytes + 1 }, func(v *Result) { v.Metrics.Advance = math.NaN() }, func(v *Result) { v.Metrics.Left = 1 << 25 }} {
		q := v
		mutate(&q)
		if ValidateResult(r, q, l) == nil {
			t.Fatal("invalid result accepted")
		}
	}
}
