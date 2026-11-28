package imagefx

import (
	"context"
)

// Executor implementations return owned data; the pipeline revalidates results.
type Executor interface {
	Execute(context.Context, Request) (Frame, error)
}

// Pipeline is deliberately sequential/full-frame. No locality implies permission
// to tile, reorder, convert representation or drop an unavailable operation.
func Pipeline(ctx context.Context, executor Executor, frame Frame, c Context, ops []Operation, l Limits) (Frame, error) {
	if e := frame.Validate(l); e != nil {
		return Frame{}, e
	}
	if uint32(len(ops)) > l.MaxSteps {
		return Frame{}, ErrBudget
	}
	// Plan every stage before execution; avoid partially running a malformed chain.
	check := frame
	for _, op := range ops {
		p, e := PlanRequest(Request{op, check, c}, l)
		if e != nil {
			return Frame{}, e
		}
		check.Format = p.Descriptor.Output
	}
	current := frame.Clone()
	for _, op := range ops {
		if e := ctx.Err(); e != nil {
			return Frame{}, e
		}
		p, e := PlanRequest(Request{op, current, c}, l)
		if e != nil {
			return Frame{}, e
		}
		next, e := executor.Execute(ctx, Request{op, current, c})
		if e != nil {
			return Frame{}, e
		}
		if e = ValidateOutput(current, next, p.Descriptor.Output, l); e != nil {
			return Frame{}, e
		}
		current = next
	}
	if e := ctx.Err(); e != nil {
		return Frame{}, e
	}
	return current, nil
}
