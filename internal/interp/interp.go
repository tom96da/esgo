// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

// Package interp runs the Core IR by compiling each function to Go closures on its first call.
package interp

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/exec"
	"github.com/tom96da/esgo/internal/feature"
	"github.com/tom96da/esgo/internal/lower"
	"github.com/tom96da/esgo/internal/value"
)

// Interp is the interpreter of one agent. Only the agent's goroutine uses it.
type Interp struct {
	agent    *es.Agent
	state    *exec.State
	features feature.Set

	frames []*frame // The frames of calls by their depth, reused from call to call.
}

// New returns the interpreter of an agent, whose hooks and code slots in state it fills. Eval code and dynamic
// functions are parsed with the proposals of features.
func New(a *es.Agent, state *exec.State, features feature.Set) *Interp {
	in := &Interp{agent: a, state: state, features: features}
	a.PerformEval = func(_ *es.Agent, x value.Value) value.Value {
		return in.performEval(x, &evalCall{ctx: lower.IndirectEvalContext()})
	}
	a.CreateDynamicFunction = in.createDynamicFunction
	a.ReleaseFrames = in.releaseFrames
	return in
}

// frameAt returns the frame of a call at depth d.
func (in *Interp) frameAt(d int) *frame {
	for len(in.frames) <= d {
		in.frames = append(in.frames, &frame{agent: in.agent})
	}
	return in.frames[d]
}

// releaseFrames releases the frames of the calls at the depths after d up to last.
func (in *Interp) releaseFrames(d, last int) {
	for d++; d <= last && d < len(in.frames); d++ {
		in.frames[d].release()
	}
}
