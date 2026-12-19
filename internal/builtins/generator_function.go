// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import "github.com/tom96da/esgo/internal/es"

// GeneratorFunction Objects (27.6), AsyncGeneratorFunction Objects (27.7) and AsyncFunction Objects (27.10).

var generatorFunctionPrototypeBuiltin = es.BuiltinObject[struct{}]{
	Name:      "%GeneratorFunction.prototype%",
	Intrinsic: es.GeneratorFunctionPrototype,
	Proto:     es.FunctionPrototype,
}

var asyncGeneratorFunctionPrototypeBuiltin = es.BuiltinObject[struct{}]{
	Name:      "%AsyncGeneratorFunction.prototype%",
	Intrinsic: es.AsyncGeneratorFunctionPrototype,
	Proto:     es.FunctionPrototype,
	Properties: []es.Property[struct{}]{
		{Name: "prototype", Value: es.AsyncGeneratorPrototype, Attrs: es.ConfigurableOnly},
	},
}

var asyncFunctionPrototypeBuiltin = es.BuiltinObject[struct{}]{
	Name:      "%AsyncFunction.prototype%",
	Intrinsic: es.AsyncFunctionPrototype,
	Proto:     es.FunctionPrototype,
}
