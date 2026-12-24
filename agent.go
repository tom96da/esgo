// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package esgo

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/tom96da/esgo/internal/engine"
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/exec"
	"github.com/tom96da/esgo/internal/feature"
	"github.com/tom96da/esgo/internal/syntax"
	"github.com/tom96da/esgo/internal/value"
)

// Agent runs JavaScript in its own realm, and the zero Agent is ready to use. Only one goroutine uses it at a time,
// except for Interrupt. Its operations and throw methods panic up to a try of the script or the end of the run.
type Agent struct {
	// Stays first for esgo to read the engine's *es.Agent as the *Agent.
	agent  es.Agent
	engine *engine.Engine
	state  exec.State
	once   sync.Once // Interrupt may come from another goroutine before the first use.
}

// CanBlock reports whether Atomics.wait may block the agent, which is true for the zero Agent.
func (a *Agent) CanBlock() bool { return a.setup().CanBlock() }

func (a *Agent) SetCanBlock(b bool) { a.setup().SetCanBlock(b) }
func (a *Agent) Realm() *Realm      { return realmOf(a.setup().Realm()) }

// SetDepthLimit limits the depth of calls. A call that needs more Go stack counts for more. A limit set too high lets
// the Go stack overflow and end the process.
func (a *Agent) SetDepthLimit(n int) { a.setup().SetDepthLimit(n) }

// Context returns the context of the current run, and outside a run one that only Interrupt ends.
func (a *Agent) Context() context.Context { return a.setup().Context() }

// Interrupt stops the agent for good. Any goroutine may call it.
func (a *Agent) Interrupt() { a.setup().Interrupt() }

// Safepoint stops a function of a host here when the agent or its run has been stopped. A long Go loop calls it.
func (a *Agent) Safepoint() { a.setup().Safepoint() }

// Script is a Script Record, which runs only on the agent that parsed it.
type Script struct {
	s *exec.Script
}

// ParseScript returns an early error as a SyntaxError.
func (a *Agent) ParseScript(text, name string) (*Script, error) {
	agent := a.setup()
	s, err := a.engine.ParseScript(text, agent.Realm(), name)
	if err != nil {
		return nil, fmt.Errorf("esgo: %w", err)
	}
	return &Script{s: s}, nil
}

// SyntaxError is an early error of a script.
type SyntaxError = syntax.Error

// ErrNesting reports code that nests deeper than esgo can read.
var ErrNesting = syntax.ErrNesting

// ErrTooLarge reports a text longer than esgo can read.
var ErrTooLarge = syntax.ErrTooLarge

// ScriptEvaluation runs s until it ends or ctx ends. It panics for a script that another agent parsed.
func (a *Agent) ScriptEvaluation(ctx context.Context, s *Script) (Value, error) {
	agent := a.setup()
	if s.s.Realm.AgentSignifier() != agent {
		//nolint:forbidigo // a misuse that a host rules out by keeping each script with its agent
		panic("esgo: call of Agent.ScriptEvaluation with a script of another agent")
	}
	var v value.Value
	err := a.run(ctx, func() { v = a.engine.ScriptEvaluation(s.s) })
	return Value{v}, err
}

// RunMicrotasks runs the queued jobs until none is left or ctx ends, and stops at one that throws with the rest queued.
// It panics when the execution context stack is not empty.
func (a *Agent) RunMicrotasks(ctx context.Context) error {
	agent := a.setup()
	if agent.Depth() > 0 {
		//nolint:forbidigo // a misuse that a host rules out by calling it only outside running code
		panic("esgo: call of Agent.RunMicrotasks while the execution context stack is not empty")
	}
	var thrown *es.Throw
	if err := a.run(ctx, func() { thrown = agent.RunMicrotasks() }); err != nil {
		return err
	}
	return throwError(agent, thrown)
}

// RunJob runs job under ctx, for Go code that calls the operations outside a host function. It panics when the
// execution context stack is not empty.
func (a *Agent) RunJob(ctx context.Context, job func()) error {
	agent := a.setup()
	if agent.Depth() > 0 {
		//nolint:forbidigo // a misuse that a host rules out by calling it only outside running code
		panic("esgo: call of Agent.RunJob while the execution context stack is not empty")
	}
	return a.run(ctx, func() {
		agent.Safepoint() // Keeps a terminated agent from running the operations of job.
		job()
	})
}

func (a *Agent) setup() *es.Agent {
	a.once.Do(func() {
		a.agent.Init()
		a.engine = engine.New(&a.agent, &a.state, feature.Set{})
		a.agent.SetRealm(a.engine.InitializeHostDefinedRealm())
	})
	return &a.agent
}

// ErrTerminated is the error of a run that Interrupt stopped.
var ErrTerminated = errors.New("esgo: the agent was terminated")

func (a *Agent) run(ctx context.Context, body func()) error {
	agent := &a.agent
	ctx, restore := agent.WithContext(ctx)
	defer restore()
	var thrown *es.Throw
	agent.CatchTerminate(func() { thrown = agent.Catch(body) })
	// The context decides the end, also when body returned.
	if ctx.Err() == nil {
		return throwError(agent, thrown)
	}
	err, cause := ctx.Err(), context.Cause(ctx)
	switch {
	case errors.Is(cause, es.ErrInterrupted):
		return ErrTerminated
	case errors.Is(err, cause):
		return fmt.Errorf("esgo: the run stopped: %w", err)
	default:
		return fmt.Errorf("esgo: the run stopped: %w: %w", err, cause)
	}
}
