// Package abi defines the engine-independent imagefx-binary-v1 envelope.
package abi

import (
	"encoding/binary"
	"errors"
	"fmt"
	fx "github.com/goliatone/go-imagefx"
	"math"
)

const Magic uint32 = 0x31584649
const Version uint32 = 1
const MaxWireBytes = 256<<20 + 128 + fx.MaxParameters*8

func u(b []byte, o int) uint32      { return binary.LittleEndian.Uint32(b[o:]) }
func put(b []byte, o int, v uint32) { binary.LittleEndian.PutUint32(b[o:], v) }
func Encode(r fx.Request, l fx.Limits) ([]byte, error) {
	p, e := fx.PlanRequest(r, l)
	if e != nil {
		return nil, e
	}
	b := make([]byte, p.WireBytes)
	f, c := r.Frame, r.Context
	header := uint32(fx.WireHeader(c))
	version := Version
	if header == 128 {
		version = 2
	}
	fields := []uint32{Magic, version, header, 0, r.Operation.ID, r.Operation.Version, uint32(f.Format), f.Width, f.Height, f.Stride, f.SupportStride, uint32(len(f.Pixels)), uint32(len(f.Support)), uint32(len(r.Operation.Parameters))}
	for i, v := range fields {
		put(b, i*4, v)
	}
	binary.LittleEndian.PutUint64(b[56:], c.Seed)
	put(b, 64, uint32(c.OriginX))
	put(b, 68, uint32(c.OriginY))
	if header == 128 {
		put(b, 64, 0)
		put(b, 68, 0)
		binary.LittleEndian.PutUint64(b[112:], uint64(c.OriginX))
		binary.LittleEndian.PutUint64(b[120:], uint64(c.OriginY))
	}
	for i, v := range []float64{c.DPI, c.WidthMM, c.HeightMM} {
		binary.LittleEndian.PutUint64(b[72+8*i:], math.Float64bits(v))
	}
	put(b, 96, c.Channel)
	put(b, 100, c.Pass)
	at := int(header)
	for _, v := range r.Operation.Parameters {
		binary.LittleEndian.PutUint64(b[at:], math.Float64bits(v))
		at += 8
	}
	copy(b[at:], f.Pixels)
	copy(b[at+len(f.Pixels):], f.Support)
	return b, nil
}

// Decode borrows the envelope bytes. The owner must keep them alive and immutable
// except when a validated guest intentionally executes in place.
func Decode(b []byte, response bool, l fx.Limits) (fx.Request, uint32, error) {
	if len(b) < fx.HeaderBytes || len(b) > MaxWireBytes || u(b, 0) != Magic {
		return fx.Request{}, 0, fmt.Errorf("%w: wire header", fx.ErrInvalid)
	}
	header := u(b, 8)
	if !((u(b, 4) == 1 && header == 112) || (u(b, 4) == 2 && header == 128)) || len(b) < int(header) {
		return fx.Request{}, 0, fx.ErrInvalid
	}
	flag := uint32(0)
	if response {
		flag = 1
	}
	if u(b, 12) != flag {
		return fx.Request{}, 0, fmt.Errorf("%w: wire direction", fx.ErrInvalid)
	}
	if response && u(b, 104) != 0 {
		switch u(b, 104) {
		case 1:
			return fx.Request{}, 0, fx.ErrInvalid
		case 2:
			return fx.Request{}, 0, fx.ErrUnsupported
		case 3:
			return fx.Request{}, 0, fx.ErrBudget
		default:
			return fx.Request{}, 0, fmt.Errorf("%w: unknown guest status", fx.ErrInvalid)
		}
	}
	if !response && (u(b, 104) != 0 || u(b, 108) != 0) {
		return fx.Request{}, 0, fx.ErrInvalid
	}
	count, pixelLen, supportLen := u(b, 52), u(b, 44), u(b, 48)
	if count > fx.MaxParameters || uint64(header)+uint64(count)*8+uint64(pixelLen)+uint64(supportLen) != uint64(len(b)) {
		return fx.Request{}, 0, fmt.Errorf("%w: wire lengths", fx.ErrInvalid)
	}
	r := fx.Request{Operation: fx.Operation{ID: u(b, 16), Version: u(b, 20)}, Frame: fx.Frame{Format: fx.Format(u(b, 24)), Width: u(b, 28), Height: u(b, 32), Stride: u(b, 36), SupportStride: u(b, 40)}, Context: fx.Context{Seed: binary.LittleEndian.Uint64(b[56:]), OriginX: int64(int32(u(b, 64))), OriginY: int64(int32(u(b, 68))), Channel: u(b, 96), Pass: u(b, 100)}}
	if header == 128 {
		if u(b, 64) != 0 || u(b, 68) != 0 {
			return fx.Request{}, 0, fx.ErrInvalid
		}
		r.Context.OriginX = int64(binary.LittleEndian.Uint64(b[112:]))
		r.Context.OriginY = int64(binary.LittleEndian.Uint64(b[120:]))
	}
	r.Context.DPI = math.Float64frombits(binary.LittleEndian.Uint64(b[72:]))
	r.Context.WidthMM = math.Float64frombits(binary.LittleEndian.Uint64(b[80:]))
	r.Context.HeightMM = math.Float64frombits(binary.LittleEndian.Uint64(b[88:]))
	at := int(header)
	r.Operation.Parameters = make([]float64, count)
	for i := range r.Operation.Parameters {
		r.Operation.Parameters[i] = math.Float64frombits(binary.LittleEndian.Uint64(b[at:]))
		at += 8
	}
	r.Frame.Pixels = b[at : at+int(pixelLen)]
	r.Frame.Support = b[at+int(pixelLen):]
	if e := r.Frame.Validate(l); e != nil {
		return fx.Request{}, 0, e
	}
	return r, u(b, 108), nil
}
func Success(b []byte, p fx.Plan) {
	put(b, 12, 1)
	put(b, 24, uint32(p.Descriptor.Output))
	put(b, 108, p.CellPx)
}
func Failure(err error) []byte {
	b := make([]byte, fx.HeaderBytes)
	put(b, 0, Magic)
	put(b, 4, Version)
	put(b, 8, fx.HeaderBytes)
	put(b, 12, 1)
	code := uint32(1)
	if errors.Is(err, fx.ErrUnsupported) {
		code = 2
	} else if errors.Is(err, fx.ErrBudget) {
		code = 3
	}
	put(b, 104, code)
	return b
}
