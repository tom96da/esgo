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

// FunctionPrototype is the intrinsic that a new function object of src has as its prototype.
func FunctionPrototype(src *ir.Function) es.Intrinsic {
	switch {
	case src.Generator && src.Async:
		return es.AsyncGeneratorFunctionPrototype
	case src.Generator:
		return es.GeneratorFunctionPrototype
	case src.Async:
		return es.AsyncFunctionPrototype
	}
	return es.FunctionPrototype
}

// FinishFunction names fobj and gives it the prototype property that its kind has, after length.
func FinishFunction(c *es.Agent, fobj *es.Function, src *ir.Function, name value.Value, prefix string) {
	es.SetFunctionName(c, &fobj.Object, name, prefix)
	switch {
	case src.Generator:
		proto := es.GeneratorPrototype
		if src.Async {
			proto = es.AsyncGeneratorPrototype
		}
		p := es.NewObject(c, c.Realm().Intrinsic(proto))
		fobj.DefineOwnProperty(c, keyPrototype, es.DataDescriptor(p.Value(), es.AttrWritable))
	case src.Kind == ir.FuncNormal && !src.Async:
		es.MakeConstructor(c, &fobj.Object, true, nil)
	}
}
