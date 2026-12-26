// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Error Objects (20.5).

var (
	keyCause      = value.KeyFromGo("cause")
	keyError      = value.KeyFromGo("error")
	keySuppressed = value.KeyFromGo("suppressed")
)

// errorConstructor is the constructor of a type of errors. Its instances have the prototype proto unless the new
// target has another.
type errorConstructor struct{ ctor, proto es.Intrinsic }

// errorPrototype is the this value of the methods of Error.prototype, which take any object.
type errorPrototype struct{ *es.Object }

func asErrorPrototype(_ *es.Agent, v value.Value) (errorPrototype, bool) {
	obj := es.ObjectOf(v)
	return errorPrototype{obj}, obj != nil
}

var errorBuiltin = es.BuiltinClass{
	Name: "Error",
	Constructor: &es.BuiltinConstructor[errorConstructor]{
		Intrinsic: es.ErrorConstructor,
		Length:    1,
		Self:      errorConstructor{es.ErrorConstructor, es.ErrorPrototype},
		Construct: errorConstructor.construct,
		Properties: []es.Property[errorConstructor]{
			{Name: "isError", Length: 1, Method: errorConstructor.isError},
			{Name: "prototype", Value: es.ErrorPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[errorPrototype]{
		Intrinsic: es.ErrorPrototype,
		This:      asErrorPrototype,
		What:      "an object",
		Properties: []es.Property[errorPrototype]{
			{Name: "constructor", Value: es.ErrorConstructor},
			{Name: "message", Value: ""},
			{Name: "name", Value: "Error"},
			{Name: "toString", Method: errorPrototype.toString},
		},
	},
}

func (ctor errorConstructor) construct(a *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	return ctor.create(a, es.Argument(args, 0), es.Argument(args, 1), newTarget).Value()
}

// create makes an error with the message msg and the cause of options, as every constructor of errors does.
func (ctor errorConstructor) create(a *es.Agent, msg, options value.Value, newTarget *es.Object) *es.Object {
	if newTarget == nil {
		newTarget = a.Realm().Intrinsic(ctor.ctor)
	}
	obj := es.NewErrorWithPrototype(a, es.GetPrototypeFromConstructor(a, newTarget, ctor.proto), "")
	if !msg.IsUndefined() {
		es.CreateNonEnumerableDataPropertyOrThrow(a, obj, keyMessage, es.ToString(a, msg).Value())
	}
	installErrorCause(a, obj, options)
	return obj
}

func (errorConstructor) isError(_ *es.Agent, args []value.Value) value.Value {
	obj := es.ObjectOf(es.Argument(args, 0))
	return value.Bool(obj != nil && es.IsError(obj))
}

func (obj errorPrototype) toString(a *es.Agent, _ []value.Value) value.Value {
	name := es.GoString("Error")
	if v := obj.Get(a, keyName, obj.Value()); !v.IsUndefined() {
		name = es.ToString(a, v)
	}
	msg := value.Empty()
	if v := obj.Get(a, keyMessage, obj.Value()); !v.IsUndefined() {
		msg = es.ToString(a, v)
	}
	switch {
	case name.Len() == 0:
		return msg.Value()
	case msg.Len() == 0:
		return name.Value()
	}
	return es.Concat(a, name, es.GoString(": "), msg).Value()
}

// The native errors (20.5.5), whose [[Prototype]] is %Error%.

var evalErrorBuiltin = es.BuiltinClass{
	Name: "EvalError",
	Constructor: &es.BuiltinConstructor[errorConstructor]{
		Intrinsic: es.EvalErrorConstructor,
		Proto:     es.ErrorConstructor,
		Length:    1,
		Self:      errorConstructor{es.EvalErrorConstructor, es.EvalErrorPrototype},
		Construct: errorConstructor.construct,
		Properties: []es.Property[errorConstructor]{
			{Name: "prototype", Value: es.EvalErrorPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[errorPrototype]{
		Intrinsic: es.EvalErrorPrototype,
		Proto:     es.ErrorPrototype,
		Properties: []es.Property[errorPrototype]{
			{Name: "constructor", Value: es.EvalErrorConstructor},
			{Name: "message", Value: ""},
			{Name: "name", Value: "EvalError"},
		},
	},
}

var rangeErrorBuiltin = es.BuiltinClass{
	Name: "RangeError",
	Constructor: &es.BuiltinConstructor[errorConstructor]{
		Intrinsic: es.RangeErrorConstructor,
		Proto:     es.ErrorConstructor,
		Length:    1,
		Self:      errorConstructor{es.RangeErrorConstructor, es.RangeErrorPrototype},
		Construct: errorConstructor.construct,
		Properties: []es.Property[errorConstructor]{
			{Name: "prototype", Value: es.RangeErrorPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[errorPrototype]{
		Intrinsic: es.RangeErrorPrototype,
		Proto:     es.ErrorPrototype,
		Properties: []es.Property[errorPrototype]{
			{Name: "constructor", Value: es.RangeErrorConstructor},
			{Name: "message", Value: ""},
			{Name: "name", Value: "RangeError"},
		},
	},
}

var referenceErrorBuiltin = es.BuiltinClass{
	Name: "ReferenceError",
	Constructor: &es.BuiltinConstructor[errorConstructor]{
		Intrinsic: es.ReferenceErrorConstructor,
		Proto:     es.ErrorConstructor,
		Length:    1,
		Self:      errorConstructor{es.ReferenceErrorConstructor, es.ReferenceErrorPrototype},
		Construct: errorConstructor.construct,
		Properties: []es.Property[errorConstructor]{
			{Name: "prototype", Value: es.ReferenceErrorPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[errorPrototype]{
		Intrinsic: es.ReferenceErrorPrototype,
		Proto:     es.ErrorPrototype,
		Properties: []es.Property[errorPrototype]{
			{Name: "constructor", Value: es.ReferenceErrorConstructor},
			{Name: "message", Value: ""},
			{Name: "name", Value: "ReferenceError"},
		},
	},
}

var syntaxErrorBuiltin = es.BuiltinClass{
	Name: "SyntaxError",
	Constructor: &es.BuiltinConstructor[errorConstructor]{
		Intrinsic: es.SyntaxErrorConstructor,
		Proto:     es.ErrorConstructor,
		Length:    1,
		Self:      errorConstructor{es.SyntaxErrorConstructor, es.SyntaxErrorPrototype},
		Construct: errorConstructor.construct,
		Properties: []es.Property[errorConstructor]{
			{Name: "prototype", Value: es.SyntaxErrorPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[errorPrototype]{
		Intrinsic: es.SyntaxErrorPrototype,
		Proto:     es.ErrorPrototype,
		Properties: []es.Property[errorPrototype]{
			{Name: "constructor", Value: es.SyntaxErrorConstructor},
			{Name: "message", Value: ""},
			{Name: "name", Value: "SyntaxError"},
		},
	},
}

var typeErrorBuiltin = es.BuiltinClass{
	Name: "TypeError",
	Constructor: &es.BuiltinConstructor[errorConstructor]{
		Intrinsic: es.TypeErrorConstructor,
		Proto:     es.ErrorConstructor,
		Length:    1,
		Self:      errorConstructor{es.TypeErrorConstructor, es.TypeErrorPrototype},
		Construct: errorConstructor.construct,
		Properties: []es.Property[errorConstructor]{
			{Name: "prototype", Value: es.TypeErrorPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[errorPrototype]{
		Intrinsic: es.TypeErrorPrototype,
		Proto:     es.ErrorPrototype,
		Properties: []es.Property[errorPrototype]{
			{Name: "constructor", Value: es.TypeErrorConstructor},
			{Name: "message", Value: ""},
			{Name: "name", Value: "TypeError"},
		},
	},
}

var uriErrorBuiltin = es.BuiltinClass{
	Name: "URIError",
	Constructor: &es.BuiltinConstructor[errorConstructor]{
		Intrinsic: es.URIErrorConstructor,
		Proto:     es.ErrorConstructor,
		Length:    1,
		Self:      errorConstructor{es.URIErrorConstructor, es.URIErrorPrototype},
		Construct: errorConstructor.construct,
		Properties: []es.Property[errorConstructor]{
			{Name: "prototype", Value: es.URIErrorPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[errorPrototype]{
		Intrinsic: es.URIErrorPrototype,
		Proto:     es.ErrorPrototype,
		Properties: []es.Property[errorPrototype]{
			{Name: "constructor", Value: es.URIErrorConstructor},
			{Name: "message", Value: ""},
			{Name: "name", Value: "URIError"},
		},
	},
}

// aggregateErrorConstructor is the AggregateError constructor (20.5.7).
type aggregateErrorConstructor struct{}

var aggregateErrorBuiltin = es.BuiltinClass{
	Name: "AggregateError",
	Constructor: &es.BuiltinConstructor[aggregateErrorConstructor]{
		Intrinsic: es.AggregateErrorConstructor,
		Proto:     es.ErrorConstructor,
		Length:    2,
		Construct: aggregateErrorConstructor.construct,
		Properties: []es.Property[aggregateErrorConstructor]{
			{Name: "prototype", Value: es.AggregateErrorPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[errorPrototype]{
		Intrinsic: es.AggregateErrorPrototype,
		Proto:     es.ErrorPrototype,
		Properties: []es.Property[errorPrototype]{
			{Name: "constructor", Value: es.AggregateErrorConstructor},
			{Name: "message", Value: ""},
			{Name: "name", Value: "AggregateError"},
		},
	},
}

func (aggregateErrorConstructor) construct(a *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	kind := errorConstructor{es.AggregateErrorConstructor, es.AggregateErrorPrototype}
	obj := kind.create(a, es.Argument(args, 1), es.Argument(args, 2), newTarget)
	rec := es.GetIterator(a, es.Argument(args, 0), es.IteratorSync, "", "the errors of AggregateError")
	errors := es.IteratorToList(a, rec)
	es.CreateNonEnumerableDataPropertyOrThrow(a, obj, keyErrors, es.CreateArrayFromList(a, errors).Value())
	return obj.Value()
}

// SuppressedError Objects (20.5.8).

var suppressedErrorBuiltin = es.BuiltinClass{
	Name: "SuppressedError",
	Constructor: &es.BuiltinConstructor[errorConstructor]{
		Intrinsic: es.SuppressedErrorConstructor,
		Proto:     es.ErrorConstructor,
		Length:    3,
		Self:      errorConstructor{es.SuppressedErrorConstructor, es.SuppressedErrorPrototype},
		Construct: errorConstructor.constructSuppressed,
		Properties: []es.Property[errorConstructor]{
			{Name: "prototype", Value: es.SuppressedErrorPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[errorPrototype]{
		Intrinsic: es.SuppressedErrorPrototype,
		Proto:     es.ErrorPrototype,
		Properties: []es.Property[errorPrototype]{
			{Name: "constructor", Value: es.SuppressedErrorConstructor},
			{Name: "message", Value: ""},
			{Name: "name", Value: "SuppressedError"},
		},
	},
}

func (ctor errorConstructor) constructSuppressed(a *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	obj := ctor.create(a, es.Argument(args, 2), value.Undefined(), newTarget)
	es.CreateNonEnumerableDataPropertyOrThrow(a, obj, keyError, es.Argument(args, 0))
	es.CreateNonEnumerableDataPropertyOrThrow(a, obj, keySuppressed, es.Argument(args, 1))
	return obj.Value()
}

// installErrorCause is InstallErrorCause.
func installErrorCause(a *es.Agent, obj *es.Object, options value.Value) {
	if opts := es.ObjectOf(options); opts != nil && opts.HasProperty(a, keyCause) {
		es.CreateNonEnumerableDataPropertyOrThrow(a, obj, keyCause, opts.Get(a, keyCause, options))
	}
}
