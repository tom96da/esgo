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

var asyncGeneratorPrototypeBuiltin = es.BuiltinObject[struct{}]{
	Name:      "%AsyncGeneratorPrototype%",
	Intrinsic: es.AsyncGeneratorPrototype,
	Proto:     es.AsyncIteratorPrototype,
}
