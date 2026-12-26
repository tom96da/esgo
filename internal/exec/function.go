// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package exec

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/value"
)

//nolint:gochecknoglobals // a key interned once for the process
var keyPrototype = value.KeyFromGo("prototype")

// FunctionPrototype is the intrinsic that a new function object of function has as its prototype.
func FunctionPrototype(function *ir.Function) es.Intrinsic {
	switch {
	case function.Generator && function.Async:
		return es.AsyncGeneratorFunctionPrototype
	case function.Generator:
		return es.GeneratorFunctionPrototype
	case function.Async:
		return es.AsyncFunctionPrototype
	}
	return es.FunctionPrototype
}

// FinishFunction names fobj and gives it the prototype property that its kind has, after length.
func FinishFunction(a *es.Agent, fobj *es.Function, function *ir.Function, name value.Value, prefix string) {
	es.SetFunctionName(a, &fobj.Object, name, prefix)
	switch {
	case function.Generator:
		proto := es.GeneratorPrototype
		if function.Async {
			proto = es.AsyncGeneratorPrototype
		}
		p := es.OrdinaryObjectCreate(a, a.Realm().Intrinsic(proto))
		fobj.DefineOwnProperty(a, keyPrototype, es.DataDescriptor(p.Value(), es.AttrWritable))
	case function.Kind == ir.FuncNormal && !function.Async:
		es.MakeConstructor(a, &fobj.Object, true, nil)
	}
}
