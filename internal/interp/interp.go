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
	lent   []*frame // The frames of the pool that frames of running calls took the places of, by depth.
}

// New returns the interpreter of an agent, whose hooks it sets. Eval code and dynamic
// functions are parsed with the proposals of features.
func New(a *es.Agent, state *exec.State, features feature.Set) *Interp {
	in := &Interp{agent: a, state: state, features: features}
	a.ActiveScriptOrModule = in.activeScriptOrModule
	a.PerformEval = func(a *es.Agent, x value.Value) value.Value {
		return in.performEval(x, &evalCall{ctx: lower.IndirectEvalContext(), referrer: activeReferrer(a)})
	}
	a.CreateDynamicFunction = in.createDynamicFunction
	a.ReleaseFrames = in.releaseFrames
	return in
}

func (in *Interp) frameAt(d int) *frame {
	for len(in.frames) <= d {
		in.frames = append(in.frames, &frame{agent: in.agent})
	}
	return in.frames[d]
}

// place puts frm in the pool at the depth d of the running call while code runs on it. The pool then holds the frame
// of every running call.
func (in *Interp) place(d int, frm *frame) {
	if d >= len(in.lent) {
		in.growLent(d)
	}
	in.lent[d] = in.frameAt(d)
	in.frames[d] = frm // Keeps this write after the pool has grown.
}

// growLent keeps the rare growth out of the code that places a frame.
//
//go:noinline
func (in *Interp) growLent(d int) {
	for len(in.lent) <= d {
		in.lent = append(in.lent, nil)
	}
}

func (in *Interp) restore(d int) {
	in.frames[d] = in.lent[d]
}

// activeScriptOrModule is GetActiveScriptOrModule over the frames of the running calls. The frames of the calls that
// ended, and those at the depths of built-in functions, have no function.
func (in *Interp) activeScriptOrModule(a *es.Agent) es.ScriptOrModule {
	for d := min(a.Depth(), len(in.frames)-1); d >= 0; d-- {
		if fn := in.frames[d].fn; fn != nil {
			if r := &fn.unit.referrer; r.Script != nil || r.Module != nil {
				return r
			}
		}
	}
	return nil
}

// activeReferrer is the referrer of what GetActiveScriptOrModule gives, and none for null.
func activeReferrer(a *es.Agent) exec.Referrer {
	if r, ok := a.GetActiveScriptOrModule().(*exec.Referrer); ok {
		return *r
	}
	return exec.Referrer{}
}

// releaseFrames releases the frames of the calls at the depths after d up to last.
func (in *Interp) releaseFrames(d, last int) {
	for d++; d <= last && d < len(in.frames); d++ {
		if d < len(in.lent) && in.lent[d] != nil && in.frames[d] != in.lent[d] {
			in.restore(d) // A throw skipped the restore of the code that took the place.
		}
		in.frames[d].release()
	}
}
