// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"cmp"

	"github.com/tom96da/esgo/internal/value"
)

// GeneratorState is the [[GeneratorState]] or [[AsyncGeneratorState]] of a generator. Only an async generator is
// ever draining its queue.
type GeneratorState uint8

const (
	GeneratorSuspendedStart GeneratorState = iota
	GeneratorSuspendedYield
	GeneratorExecuting
	GeneratorDrainingQueue
	GeneratorCompleted
)

// CompletionType is the [[Type]] of a Completion Record that resumes a generator.
type CompletionType uint8

const (
	CompletionNormal CompletionType = iota
	CompletionReturn
	CompletionThrow
)

// Continuation is the suspended body of a generator.
type Continuation interface {
	// Resume runs the body of a sync generator with the completion until it yields or ends. It returns the iterator
	// result object of a yield, or the return value with done set.
	Resume(a *Agent, t CompletionType, v value.Value) (result value.Value, done bool)
}

// AsyncGeneratorRequest is a call of next, return or throw that waits in the queue of an async generator.
type AsyncGeneratorRequest struct {
	Type       CompletionType
	Value      value.Value
	Capability *PromiseCapability
}

// Generator is a generator or an async generator object.
type Generator struct {
	ordinary

	State GeneratorState
	Body  Continuation
	Queue []AsyncGeneratorRequest // The [[AsyncGeneratorQueue]] of an async generator.
	Brand string
}

//nolint:gochecknoglobals // a kind is a fixed table that every agent shares
var (
	generatorKind      = &ObjectKind{Name: "Generator"}
	asyncGeneratorKind = &ObjectKind{Name: "AsyncGenerator"}
)

// NewGenerator returns a generator object in the state suspended-start, async when async is set.
func NewGenerator(a *Agent, proto *Object, body Continuation, async bool) *Generator {
	g := &Generator{Body: body}
	kind := generatorKind
	if async {
		kind = asyncGeneratorKind
	}
	InitHeader(a, &g.Object, proto, kind)
	g.slots = g.inline[:0:inlineSlots]
	return g
}

// GeneratorOf returns v as a generator object, and nil if it is not a sync one.
func GeneratorOf(v value.Value) *Generator {
	if o := ObjectOf(v); o != nil && o.shape.kind == generatorKind {
		return As[Generator](o)
	}
	return nil
}

// AsyncGeneratorOf returns v as an async generator object, and nil if it is not one.
func AsyncGeneratorOf(v value.Value) *Generator {
	if o := ObjectOf(v); o != nil && o.shape.kind == asyncGeneratorKind {
		return As[Generator](o)
	}
	return nil
}

// GeneratorValidate returns the generator and throws TypeError if v is no generator of the brand or is running.
func GeneratorValidate(a *Agent, v value.Value, brand string) *Generator {
	g := GeneratorOf(v)
	if g == nil || g.Brand != brand {
		a.ThrowTypeError(NotA("", v, "a generator"))
	}
	if g.State == GeneratorExecuting {
		a.ThrowTypeError("the " + cmp.Or(brand, "generator") + " is already running")
	}
	return g
}

// GeneratorResume resumes the generator v with a normal completion.
func GeneratorResume(a *Agent, v, resumption value.Value, brand string) value.Value {
	g := GeneratorValidate(a, v, brand)
	if g.State == GeneratorCompleted {
		return CreateIteratorResultObject(a, value.Undefined(), true).Value()
	}
	return g.run(a, CompletionNormal, resumption)
}

// GeneratorResumeAbrupt resumes the generator v with a return or throw completion.
func GeneratorResumeAbrupt(a *Agent, v value.Value, t CompletionType, resumption value.Value,
	brand string,
) value.Value {
	gen := GeneratorValidate(a, v, brand)
	if gen.State == GeneratorSuspendedStart {
		gen.State = GeneratorCompleted
		gen.Body = nil
	}
	if gen.State == GeneratorCompleted {
		if t == CompletionReturn {
			return CreateIteratorResultObject(a, resumption, true).Value()
		}
		a.Throw(resumption)
	}
	return gen.run(a, t, resumption)
}

// FinishAsyncBody completes an async generator whose body returned or threw, as the steps of AsyncGeneratorStart after
// the body do.
func (g *Generator) FinishAsyncBody(a *Agent, t CompletionType, v value.Value) {
	g.State, g.Body = GeneratorDrainingQueue, nil
	g.AsyncGeneratorCompleteStep(a, t, v, true, nil)
	g.AsyncGeneratorDrainQueue(a)
}

// AsyncGeneratorValidate returns the async generator and throws TypeError if v is no async generator of the brand.
func AsyncGeneratorValidate(a *Agent, v value.Value, brand string) *Generator {
	g := AsyncGeneratorOf(v)
	if g == nil || g.Brand != brand {
		a.ThrowTypeError(NotA("", v, "an async generator"))
	}
	return g
}

// AsyncGeneratorEnqueue appends a request to the queue of g.
func (g *Generator) AsyncGeneratorEnqueue(t CompletionType, v value.Value, capability *PromiseCapability) {
	g.Queue = append(g.Queue, AsyncGeneratorRequest{Type: t, Value: v, Capability: capability})
}

// AsyncGeneratorCompleteStep settles the first request, making its iterator result in realm unless realm is nil.
func (g *Generator) AsyncGeneratorCompleteStep(a *Agent, t CompletionType, val value.Value, done bool, realm *Realm) {
	next := g.Queue[0]
	g.Queue[0] = AsyncGeneratorRequest{}
	g.Queue = g.Queue[1:]
	if t == CompletionThrow {
		Call(a, next.Capability.Reject, value.Undefined(), val)
		return
	}
	saved := a.realm
	if realm != nil {
		a.realm = realm
	}
	result := CreateIteratorResultObject(a, val, done)
	a.realm = saved
	Call(a, next.Capability.Resolve, value.Undefined(), result.Value())
}

// AsyncGeneratorResume runs the body with the completion. The body suspends at an await or a yield and settles the
// requests itself.
func (g *Generator) AsyncGeneratorResume(a *Agent, t CompletionType, v value.Value) {
	g.State = GeneratorExecuting
	g.Body.Resume(a, t, v)
}

// AsyncGeneratorYield completes the first request with v. It returns the completion of the next request, which
// resumes the body at once, or false after suspending the generator when no request waits.
func (g *Generator) AsyncGeneratorYield(a *Agent, v value.Value, previousRealm *Realm) (AsyncGeneratorRequest, bool) {
	g.AsyncGeneratorCompleteStep(a, CompletionNormal, v, false, previousRealm)
	if len(g.Queue) > 0 {
		return g.Queue[0], true
	}
	g.State = GeneratorSuspendedYield
	return AsyncGeneratorRequest{}, false
}

// AsyncGeneratorAwaitReturn awaits the value of the return request at the front of the queue, then settles it.
func (g *Generator) AsyncGeneratorAwaitReturn(a *Agent) {
	if !g.awaitReturn(a) {
		g.AsyncGeneratorDrainQueue(a)
	}
}

// AsyncGeneratorDrainQueue settles the requests that the completed generator g answers without running.
func (g *Generator) AsyncGeneratorDrainQueue(a *Agent) {
	for len(g.Queue) > 0 {
		a.Safepoint()
		next := g.Queue[0]
		if next.Type == CompletionReturn {
			if g.awaitReturn(a) {
				return
			}
			continue // Keeps the Go stack from growing with each request, as the specification's recursion would.
		}
		v := next.Value
		if next.Type == CompletionNormal {
			v = value.Undefined()
		}
		g.AsyncGeneratorCompleteStep(a, next.Type, v, true, nil)
	}
	g.State = GeneratorCompleted
}

// awaitReturn is AsyncGeneratorAwaitReturn up to where it drains the queue, and reports whether it waits for the value.
func (g *Generator) awaitReturn(a *Agent) bool {
	next := g.Queue[0]
	var promise *Object
	if thrown := a.Catch(func() { promise = PromiseResolveIntrinsic(a, next.Value) }); thrown != nil {
		g.AsyncGeneratorCompleteStep(a, CompletionThrow, thrown.Value, true, nil)
		return false
	}
	PerformPromiseThenNative(a, promise,
		func(a *Agent, v value.Value) {
			g.AsyncGeneratorCompleteStep(a, CompletionNormal, v, true, nil)
			g.AsyncGeneratorDrainQueue(a)
		},
		func(a *Agent, reason value.Value) {
			g.AsyncGeneratorCompleteStep(a, CompletionThrow, reason, true, nil)
			g.AsyncGeneratorDrainQueue(a)
		})
	return true
}

// run resumes the body, which completes the generator when it ends or throws.
func (g *Generator) run(a *Agent, t CompletionType, v value.Value) value.Value {
	g.State = GeneratorExecuting
	ok := false
	defer func() {
		if !ok {
			g.State, g.Body = GeneratorCompleted, nil
		}
	}()
	result, done := g.Body.Resume(a, t, v)
	ok = true
	if !done {
		g.State = GeneratorSuspendedYield
		return result
	}
	g.State, g.Body = GeneratorCompleted, nil
	return CreateIteratorResultObject(a, result, true).Value()
}
