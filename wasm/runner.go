// Package wasm supplies the qualified guest and an adapter over go-extension.
// The caller owns the runtime; this package neither creates nor closes it.
package wasm

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	extension "github.com/goliatone/go-extension"
	fx "github.com/goliatone/go-imagefx"
	"github.com/goliatone/go-imagefx/wasm/abi"
	"slices"
)

//go:embed imagefx.wasm
var guest []byte

//go:embed artifact.json
var artifactJSON []byte

// ArtifactInfo is the immutable browser/server artifact delivery contract.
type ArtifactInfo struct {
	ID          string `json:"id"`
	Version     string `json:"version"`
	SHA256      string `json:"sha256"`
	Bytes       int    `json:"bytes"`
	ABI         string `json:"abi"`
	EngineABI   string `json:"engineABI"`
	EntryPoint  string `json:"entryPoint"`
	MemoryBytes uint64 `json:"memoryBytes"`
}

func Info() ArtifactInfo {
	var m ArtifactInfo
	if e := json.Unmarshal(artifactJSON, &m); e != nil {
		panic(e)
	}
	return m
}
func Artifact() extension.Artifact {
	m := Info()
	return extension.Artifact{Manifest: extension.Manifest{Ref: extension.Ref{ID: m.ID, Version: m.Version, Digest: m.SHA256}, Engine: "wazero", ABI: m.EngineABI, EntryPoints: []string{m.EntryPoint}}, Bytes: append([]byte{}, guest...)}
}

// RuntimeLimits supports the full buffer envelope. Consumer concurrency and total
// admission budgets must also account for Plan.WorkingBytes per active request.
func RuntimeLimits() extension.Limits {
	l := extension.DefaultLimits()
	l.MemoryBytes = Info().MemoryBytes
	l.InputBytes = abi.MaxWireBytes
	l.OutputBytes = abi.MaxWireBytes
	return l
}

type Runner struct {
	runtime *extension.Runtime
	ref     extension.Ref
	limits  fx.Limits
}

func New(ctx context.Context, runtime *extension.Runtime, limits fx.Limits) (*Runner, error) {
	if runtime == nil {
		return nil, fx.ErrInvalid
	}
	if e := limits.Validate(); e != nil {
		return nil, e
	}
	a := Artifact()
	if len(a.Bytes) != Info().Bytes {
		return nil, fx.ErrInvalid
	}
	ref, e := runtime.Load(ctx, a)
	if e != nil {
		return nil, e
	}
	return &Runner{runtime, ref, limits}, nil
}
func (r *Runner) Execute(ctx context.Context, request fx.Request) (fx.Frame, error) {
	p, e := fx.PlanRequest(request, r.limits)
	if e != nil {
		return fx.Frame{}, e
	}
	if p.GuestBytes > Info().MemoryBytes {
		return fx.Frame{}, fx.ErrBudget
	}
	b, e := abi.Encode(request, r.limits)
	if e != nil {
		return fx.Frame{}, e
	}
	result, e := r.runtime.Invoke(ctx, r.ref, extension.Invocation{EntryPoint: Info().EntryPoint, Payload: b})
	if e != nil {
		return fx.Frame{}, e
	}
	response, cell, e := abi.Decode(result.Payload, true, r.limits)
	if e != nil {
		return fx.Frame{}, e
	}
	if cell != p.CellPx || response.Context != request.Context || response.Operation.ID != request.Operation.ID || response.Operation.Version != request.Operation.Version || !slices.Equal(response.Operation.Parameters, request.Operation.Parameters) {
		return fx.Frame{}, fmt.Errorf("%w: response identity", fx.ErrInvalid)
	}
	if e = fx.ValidateOutput(request.Frame, response.Frame, p.Descriptor.Output, r.limits); e != nil {
		return fx.Frame{}, e
	}
	// The runtime returns owned bytes; frame views retain that allocation safely.
	return response.Frame, nil
}
