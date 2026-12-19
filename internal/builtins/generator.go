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
		{Name: "constructor", Value: es.GeneratorFunctionPrototype, Attrs: es.ConfigurableOnly},
		{Name: "next", Length: 1, Method: generatorPrototype.next},
		{Name: "return", Length: 1, Method: generatorPrototype.returnValue},
		{Name: "throw", Length: 1, Method: generatorPrototype.throw},
		{Symbol: value.SymbolToStringTag, Value: "Generator", Attrs: es.ConfigurableOnly},
	},
}

func (recv generatorPrototype) next(c *es.Agent, args []value.Value) value.Value {
	return es.GeneratorResume(c, recv.this, es.Argument(args, 0), "")
}

// returnValue is the return method.
func (recv generatorPrototype) returnValue(c *es.Agent, args []value.Value) value.Value {
	return es.GeneratorResumeAbrupt(c, recv.this, es.CompletionReturn, es.Argument(args, 0), "")
}

func (recv generatorPrototype) throw(c *es.Agent, args []value.Value) value.Value {
	return es.GeneratorResumeAbrupt(c, recv.this, es.CompletionThrow, es.Argument(args, 0), "")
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
		{Name: "constructor", Value: es.AsyncGeneratorFunctionPrototype, Attrs: es.ConfigurableOnly},
		{Name: "next", Length: 1, Method: asyncGeneratorPrototype.next},
		{Name: "return", Length: 1, Method: asyncGeneratorPrototype.returnValue},
		{Name: "throw", Length: 1, Method: asyncGeneratorPrototype.throw},
		{Symbol: value.SymbolToStringTag, Value: "AsyncGenerator", Attrs: es.ConfigurableOnly},
	},
}

func (recv asyncGeneratorPrototype) next(c *es.Agent, args []value.Value) value.Value {
	capability := es.NewPromiseCapabilityIntrinsic(c)
	gen, ok := recv.validate(c, capability)
	if !ok {
		return capability.Promise.Value()
	}
	if gen.State == es.GeneratorCompleted {
		result := es.CreateIteratorResultObject(c, value.Undefined(), true)
		es.Call(c, capability.Resolve, value.Undefined(), result.Value())
		return capability.Promise.Value()
	}
	v := es.Argument(args, 0)
	gen.AsyncGeneratorEnqueue(es.CompletionNormal, v, capability)
	if gen.State == es.GeneratorSuspendedStart || gen.State == es.GeneratorSuspendedYield {
		gen.AsyncGeneratorResume(c, es.CompletionNormal, v)
	}
	return capability.Promise.Value()
}

func (recv asyncGeneratorPrototype) returnValue(c *es.Agent, args []value.Value) value.Value {
	capability := es.NewPromiseCapabilityIntrinsic(c)
	gen, ok := recv.validate(c, capability)
	if !ok {
		return capability.Promise.Value()
	}
	v := es.Argument(args, 0)
	gen.AsyncGeneratorEnqueue(es.CompletionReturn, v, capability)
	switch gen.State {
	case es.GeneratorSuspendedStart, es.GeneratorCompleted:
		gen.State, gen.Body = es.GeneratorDrainingQueue, nil
		gen.AsyncGeneratorAwaitReturn(c)
	case es.GeneratorSuspendedYield:
		gen.AsyncGeneratorResume(c, es.CompletionReturn, v)
	case es.GeneratorExecuting, es.GeneratorDrainingQueue:
	}
	return capability.Promise.Value()
}

func (recv asyncGeneratorPrototype) throw(c *es.Agent, args []value.Value) value.Value {
	capability := es.NewPromiseCapabilityIntrinsic(c)
	gen, ok := recv.validate(c, capability)
	if !ok {
		return capability.Promise.Value()
	}
	exception := es.Argument(args, 0)
	if gen.State == es.GeneratorSuspendedStart {
		gen.State, gen.Body = es.GeneratorCompleted, nil
	}
	if gen.State == es.GeneratorCompleted {
		es.Call(c, capability.Reject, value.Undefined(), exception)
		return capability.Promise.Value()
	}
	gen.AsyncGeneratorEnqueue(es.CompletionThrow, exception, capability)
	if gen.State == es.GeneratorSuspendedYield {
		gen.AsyncGeneratorResume(c, es.CompletionThrow, exception)
	}
	return capability.Promise.Value()
}

// validate is AsyncGeneratorValidate with IfAbruptRejectPromise, and reports whether the this value is right.
func (recv asyncGeneratorPrototype) validate(c *es.Agent, capability *es.PromiseCapability) (*es.Generator, bool) {
	var gen *es.Generator
	ok := es.IfAbruptRejectPromise(c, capability, func() { gen = es.AsyncGeneratorValidate(c, recv.this, "") })
	return gen, ok
}
