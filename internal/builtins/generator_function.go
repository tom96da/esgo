// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// GeneratorFunction Objects (27.6), AsyncGeneratorFunction Objects (27.7) and AsyncFunction Objects (27.10).

var generatorFunctionBuiltin = es.BuiltinClass{
	Name: "GeneratorFunction",
	Constructor: &es.BuiltinConstructor[functionConstructor]{
		Intrinsic: es.GeneratorFunctionConstructor,
		Proto:     es.FunctionConstructor,
		Length:    1,
		Self:      functionConstructor{es.GeneratorFunctionConstructor, es.GeneratorFunction},
		Construct: functionConstructor.construct,
		Properties: []es.Property[functionConstructor]{
			{Name: "prototype", Value: es.GeneratorFunctionPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[struct{}]{
		Intrinsic: es.GeneratorFunctionPrototype,
		Proto:     es.FunctionPrototype,
		Properties: []es.Property[struct{}]{
			{Name: "constructor", Value: es.GeneratorFunctionConstructor, Attrs: es.ConfigurableAttrs},
			{Name: "prototype", Value: es.GeneratorPrototype, Attrs: es.ConfigurableAttrs},
			{Symbol: value.SymbolToStringTag, Value: "GeneratorFunction", Attrs: es.ConfigurableAttrs},
		},
	},
}

var asyncGeneratorFunctionBuiltin = es.BuiltinClass{
	Name: "AsyncGeneratorFunction",
	Constructor: &es.BuiltinConstructor[functionConstructor]{
		Intrinsic: es.AsyncGeneratorFunctionConstructor,
		Proto:     es.FunctionConstructor,
		Length:    1,
		Self:      functionConstructor{es.AsyncGeneratorFunctionConstructor, es.AsyncGeneratorFunction},
		Construct: functionConstructor.construct,
		Properties: []es.Property[functionConstructor]{
			{Name: "prototype", Value: es.AsyncGeneratorFunctionPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[struct{}]{
		Intrinsic: es.AsyncGeneratorFunctionPrototype,
		Proto:     es.FunctionPrototype,
		Properties: []es.Property[struct{}]{
			{Name: "constructor", Value: es.AsyncGeneratorFunctionConstructor, Attrs: es.ConfigurableAttrs},
			{Name: "prototype", Value: es.AsyncGeneratorPrototype, Attrs: es.ConfigurableAttrs},
			{Symbol: value.SymbolToStringTag, Value: "AsyncGeneratorFunction", Attrs: es.ConfigurableAttrs},
		},
	},
}

var asyncFunctionBuiltin = es.BuiltinClass{
	Name: "AsyncFunction",
	Constructor: &es.BuiltinConstructor[functionConstructor]{
		Intrinsic: es.AsyncFunctionConstructor,
		Proto:     es.FunctionConstructor,
		Length:    1,
		Self:      functionConstructor{es.AsyncFunctionConstructor, es.AsyncFunction},
		Construct: functionConstructor.construct,
		Properties: []es.Property[functionConstructor]{
			{Name: "prototype", Value: es.AsyncFunctionPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[struct{}]{
		Intrinsic: es.AsyncFunctionPrototype,
		Proto:     es.FunctionPrototype,
		Properties: []es.Property[struct{}]{
			{Name: "constructor", Value: es.AsyncFunctionConstructor, Attrs: es.ConfigurableAttrs},
			{Symbol: value.SymbolToStringTag, Value: "AsyncFunction", Attrs: es.ConfigurableAttrs},
		},
	},
}
