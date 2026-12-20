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
	Resume(c *Agent, t CompletionType, v value.Value) (result value.Value, done bool)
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
	Brand string
	Queue []AsyncGeneratorRequest // The [[AsyncGeneratorQueue]] of an async generator.
}

//nolint:gochecknoglobals // a kind is a fixed table that every agent shares
var (
	generatorKind      = &ObjectKind{Name: "Generator"}
	asyncGeneratorKind = &ObjectKind{Name: "AsyncGenerator"}
)

// NewGenerator returns a generator object in the state suspended-start, async when async is set.
func NewGenerator(c *Agent, proto *Object, body Continuation, async bool) *Generator {
	g := &Generator{Body: body}
	kind := generatorKind
	if async {
		kind = asyncGeneratorKind
	}
	InitHeader(c, &g.Object, proto, kind)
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
func GeneratorValidate(c *Agent, v value.Value, brand string) *Generator {
	g := GeneratorOf(v)
	if g == nil || g.Brand != brand {
		c.ThrowTypeError(NotA("", v, "a generator"))
	}
	if g.State == GeneratorExecuting {
		c.ThrowTypeError("the " + cmp.Or(brand, "generator") + " is already running")
	}
	return g
}

// GeneratorResume resumes the generator v with a normal completion.
func GeneratorResume(c *Agent, v, resumption value.Value, brand string) value.Value {
	g := GeneratorValidate(c, v, brand)
	if g.State == GeneratorCompleted {
		return CreateIteratorResultObject(c, value.Undefined(), true).Value()
	}
	return g.run(c, CompletionNormal, resumption)
}

// GeneratorResumeAbrupt resumes the generator v with a return or throw completion.
func GeneratorResumeAbrupt(c *Agent, v value.Value, t CompletionType, resumption value.Value,
	brand string,
) value.Value {
	gen := GeneratorValidate(c, v, brand)
	if gen.State == GeneratorSuspendedStart {
		gen.State = GeneratorCompleted
		gen.Body = nil
	}
	if gen.State == GeneratorCompleted {
		if t == CompletionReturn {
			return CreateIteratorResultObject(c, resumption, true).Value()
		}
		c.Throw(resumption)
	}
	return gen.run(c, t, resumption)
}

// FinishAsyncBody completes an async generator whose body returned or threw, as the steps of AsyncGeneratorStart after
// the body do.
func (g *Generator) FinishAsyncBody(c *Agent, t CompletionType, v value.Value) {
	g.State, g.Body = GeneratorDrainingQueue, nil
	g.AsyncGeneratorCompleteStep(c, t, v, true, nil)
	g.AsyncGeneratorDrainQueue(c)
}

// AsyncGeneratorValidate returns the async generator and throws TypeError if v is no async generator of the brand.
func AsyncGeneratorValidate(c *Agent, v value.Value, brand string) *Generator {
	g := AsyncGeneratorOf(v)
	if g == nil || g.Brand != brand {
		c.ThrowTypeError(NotA("", v, "an async generator"))
	}
	return g
}

// AsyncGeneratorEnqueue appends a request to the queue of g.
func (g *Generator) AsyncGeneratorEnqueue(t CompletionType, v value.Value, capability *PromiseCapability) {
	g.Queue = append(g.Queue, AsyncGeneratorRequest{Type: t, Value: v, Capability: capability})
}

// AsyncGeneratorCompleteStep settles the first request, making its iterator result in realm unless realm is nil.
func (g *Generator) AsyncGeneratorCompleteStep(c *Agent, t CompletionType, val value.Value, done bool, realm *Realm) {
	next := g.Queue[0]
	g.Queue[0] = AsyncGeneratorRequest{}
	g.Queue = g.Queue[1:]
	if t == CompletionThrow {
		Call(c, next.Capability.Reject, value.Undefined(), val)
		return
	}
	saved := c.realm
	if realm != nil {
		c.realm = realm
	}
	result := CreateIteratorResultObject(c, val, done)
	c.realm = saved
	Call(c, next.Capability.Resolve, value.Undefined(), result.Value())
}

// AsyncGeneratorResume runs the body with the completion. The body suspends at an await or a yield and settles the
// requests itself.
func (g *Generator) AsyncGeneratorResume(c *Agent, t CompletionType, v value.Value) {
	g.State = GeneratorExecuting
	g.Body.Resume(c, t, v)
}

// AsyncGeneratorYield completes the first request with v. It returns the completion of the next request, which
// resumes the body at once, or false after suspending the generator when no request waits.
func (g *Generator) AsyncGeneratorYield(c *Agent, v value.Value, previousRealm *Realm) (AsyncGeneratorRequest, bool) {
	g.AsyncGeneratorCompleteStep(c, CompletionNormal, v, false, previousRealm)
	if len(g.Queue) > 0 {
		return g.Queue[0], true
	}
	g.State = GeneratorSuspendedYield
	return AsyncGeneratorRequest{}, false
}

// AsyncGeneratorAwaitReturn awaits the value of the return request at the front of the queue, then settles it.
func (g *Generator) AsyncGeneratorAwaitReturn(c *Agent) {
	if !g.awaitReturn(c) {
		g.AsyncGeneratorDrainQueue(c)
	}
}

// AsyncGeneratorDrainQueue settles the requests that the completed generator g answers without running.
func (g *Generator) AsyncGeneratorDrainQueue(c *Agent) {
	for len(g.Queue) > 0 {
		c.Safepoint()
		next := g.Queue[0]
		if next.Type == CompletionReturn {
			if g.awaitReturn(c) {
				return
			}
			continue // Keeps the Go stack from growing with each request, as the specification's recursion would.
		}
		v := next.Value
		if next.Type == CompletionNormal {
			v = value.Undefined()
		}
		g.AsyncGeneratorCompleteStep(c, next.Type, v, true, nil)
	}
	g.State = GeneratorCompleted
}

// awaitReturn is AsyncGeneratorAwaitReturn up to where it drains the queue, and reports whether it waits for the value.
func (g *Generator) awaitReturn(c *Agent) bool {
	next := g.Queue[0]
	var promise *Object
	if thrown := c.Catch(func() { promise = PromiseResolveIntrinsic(c, next.Value) }); thrown != nil {
		g.AsyncGeneratorCompleteStep(c, CompletionThrow, thrown.Value, true, nil)
		return false
	}
	PerformPromiseThenNative(c, promise,
		func(c *Agent, v value.Value) {
			g.AsyncGeneratorCompleteStep(c, CompletionNormal, v, true, nil)
			g.AsyncGeneratorDrainQueue(c)
		},
		func(c *Agent, reason value.Value) {
			g.AsyncGeneratorCompleteStep(c, CompletionThrow, reason, true, nil)
			g.AsyncGeneratorDrainQueue(c)
		})
	return true
}

// run resumes the body, which completes the generator when it ends or throws.
func (g *Generator) run(c *Agent, t CompletionType, v value.Value) value.Value {
	g.State = GeneratorExecuting
	ok := false
	defer func() {
		if !ok {
			g.State, g.Body = GeneratorCompleted, nil
		}
	}()
	result, done := g.Body.Resume(c, t, v)
	ok = true
	if !done {
		g.State = GeneratorSuspendedYield
		return result
	}
	g.State, g.Body = GeneratorCompleted, nil
	return CreateIteratorResultObject(c, result, true).Value()
}
