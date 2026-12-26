// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Generator Objects (27.8) and AsyncGenerator Objects (27.9).

// generatorPrototype is the this value of the methods of %GeneratorPrototype%, which check that it is a generator.
type generatorPrototype struct{ this value.Value }

func asGeneratorPrototype(_ *es.Agent, v value.Value) (generatorPrototype, bool) {
	return generatorPrototype{v}, true
}

var generatorPrototypeBuiltin = es.BuiltinObject[generatorPrototype]{
	Name:      "%GeneratorPrototype%",
	Intrinsic: es.GeneratorPrototype,
	Proto:     es.IteratorPrototype,
	This:      asGeneratorPrototype,
	Properties: []es.Property[generatorPrototype]{
		{Name: "constructor", Value: es.GeneratorFunctionPrototype, Attrs: es.ConfigurableAttrs},
		{Name: "next", Length: 1, Method: generatorPrototype.next},
		{Name: "return", Length: 1, Method: generatorPrototype.returnValue},
		{Name: "throw", Length: 1, Method: generatorPrototype.throw},
		{Symbol: value.SymbolToStringTag, Value: "Generator", Attrs: es.ConfigurableAttrs},
	},
}

func (recv generatorPrototype) next(a *es.Agent, args []value.Value) value.Value {
	return es.GeneratorResume(a, recv.this, es.Argument(args, 0), "")
}

// returnValue is the return method.
func (recv generatorPrototype) returnValue(a *es.Agent, args []value.Value) value.Value {
	return es.GeneratorResumeAbrupt(a, recv.this, es.CompletionReturn, es.Argument(args, 0), "")
}

func (recv generatorPrototype) throw(a *es.Agent, args []value.Value) value.Value {
	return es.GeneratorResumeAbrupt(a, recv.this, es.CompletionThrow, es.Argument(args, 0), "")
}

// asyncGeneratorPrototype is the this value of the methods of async generators, which take any value, as they reject
// the promise they return rather than throw for a wrong one.
type asyncGeneratorPrototype struct{ this value.Value }

func asAsyncGeneratorPrototype(_ *es.Agent, v value.Value) (asyncGeneratorPrototype, bool) {
	return asyncGeneratorPrototype{v}, true
}

var asyncGeneratorPrototypeBuiltin = es.BuiltinObject[asyncGeneratorPrototype]{
	Name:      "%AsyncGeneratorPrototype%",
	Intrinsic: es.AsyncGeneratorPrototype,
	Proto:     es.AsyncIteratorPrototype,
	This:      asAsyncGeneratorPrototype,
	Properties: []es.Property[asyncGeneratorPrototype]{
		{Name: "constructor", Value: es.AsyncGeneratorFunctionPrototype, Attrs: es.ConfigurableAttrs},
		{Name: "next", Length: 1, Method: asyncGeneratorPrototype.next},
		{Name: "return", Length: 1, Method: asyncGeneratorPrototype.returnValue},
		{Name: "throw", Length: 1, Method: asyncGeneratorPrototype.throw},
		{Symbol: value.SymbolToStringTag, Value: "AsyncGenerator", Attrs: es.ConfigurableAttrs},
	},
}

func (recv asyncGeneratorPrototype) next(a *es.Agent, args []value.Value) value.Value {
	capability := es.NewPromiseCapabilityIntrinsic(a)
	gen, ok := recv.asyncGeneratorValidate(a, capability)
	if !ok {
		return capability.Promise.Value()
	}
	if gen.State == es.GeneratorCompleted {
		result := es.CreateIteratorResultObject(a, value.Undefined(), true)
		es.Call(a, capability.Resolve, value.Undefined(), result.Value())
		return capability.Promise.Value()
	}
	v := es.Argument(args, 0)
	gen.AsyncGeneratorEnqueue(es.CompletionNormal, v, capability)
	if gen.State == es.GeneratorSuspendedStart || gen.State == es.GeneratorSuspendedYield {
		gen.AsyncGeneratorResume(a, es.CompletionNormal, v)
	}
	return capability.Promise.Value()
}

func (recv asyncGeneratorPrototype) returnValue(a *es.Agent, args []value.Value) value.Value {
	capability := es.NewPromiseCapabilityIntrinsic(a)
	gen, ok := recv.asyncGeneratorValidate(a, capability)
	if !ok {
		return capability.Promise.Value()
	}
	v := es.Argument(args, 0)
	gen.AsyncGeneratorEnqueue(es.CompletionReturn, v, capability)
	switch gen.State {
	case es.GeneratorSuspendedStart, es.GeneratorCompleted:
		gen.State, gen.Body = es.GeneratorDrainingQueue, nil
		gen.AsyncGeneratorAwaitReturn(a)
	case es.GeneratorSuspendedYield:
		gen.AsyncGeneratorResume(a, es.CompletionReturn, v)
	case es.GeneratorExecuting, es.GeneratorDrainingQueue:
	}
	return capability.Promise.Value()
}

func (recv asyncGeneratorPrototype) throw(a *es.Agent, args []value.Value) value.Value {
	capability := es.NewPromiseCapabilityIntrinsic(a)
	gen, ok := recv.asyncGeneratorValidate(a, capability)
	if !ok {
		return capability.Promise.Value()
	}
	exception := es.Argument(args, 0)
	if gen.State == es.GeneratorSuspendedStart {
		gen.State, gen.Body = es.GeneratorCompleted, nil
	}
	if gen.State == es.GeneratorCompleted {
		es.Call(a, capability.Reject, value.Undefined(), exception)
		return capability.Promise.Value()
	}
	gen.AsyncGeneratorEnqueue(es.CompletionThrow, exception, capability)
	if gen.State == es.GeneratorSuspendedYield {
		gen.AsyncGeneratorResume(a, es.CompletionThrow, exception)
	}
	return capability.Promise.Value()
}

// asyncGeneratorValidate is AsyncGeneratorValidate with IfAbruptRejectPromise, and reports whether the this value is
// right.
func (recv asyncGeneratorPrototype) asyncGeneratorValidate(
	a *es.Agent, capability *es.PromiseCapability,
) (*es.Generator, bool) {
	var gen *es.Generator
	ok := es.IfAbruptRejectPromise(a, capability, func() { gen = es.AsyncGeneratorValidate(a, recv.this, "") })
	return gen, ok
}
