// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"math"
	"slices"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Function Objects (20.2).

// functionConstructor is a constructor of functions of the kind kind.
type functionConstructor struct {
	ctor es.Intrinsic
	kind es.DynamicFunctionKind
}

// functionPrototype is the this value of the methods of Function.prototype, which is a function.
type functionPrototype struct{ *es.Object }

func asFunctionPrototype(_ *es.Agent, v value.Value) (functionPrototype, bool) {
	obj := es.ObjectOf(v)
	return functionPrototype{obj}, obj != nil && obj.IsCallable()
}

// anyValue is the this value of a method that takes every value.
type anyValue struct{ value.Value }

func asAnyValue(_ *es.Agent, v value.Value) (anyValue, bool) { return anyValue{v}, true }

var functionBuiltin = es.BuiltinClass{
	Name: "Function",
	Constructor: &es.BuiltinConstructor[functionConstructor]{
		Intrinsic: es.FunctionConstructor,
		Length:    1,
		Self:      functionConstructor{es.FunctionConstructor, es.NormalFunction},
		Construct: functionConstructor.construct,
		Properties: []es.Property[functionConstructor]{
			{Name: "prototype", Value: es.FunctionPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[functionPrototype]{
		Intrinsic: es.FunctionPrototype,
		This:      asFunctionPrototype,
		What:      "a function",
		Properties: []es.Property[functionPrototype]{
			{Name: "length", Value: 0.0, Attrs: es.ConfigurableAttrs},
			{Name: "name", Value: "", Attrs: es.ConfigurableAttrs},
			{Name: "apply", Length: 2, Method: functionPrototype.apply},
			{Name: "bind", Length: 1, Method: functionPrototype.bind},
			{Name: "call", Length: 1, Method: functionPrototype.call},
			{Name: "constructor", Value: es.FunctionConstructor},
			{Symbol: value.SymbolHasInstance, Value: es.FunctionPrototypeHasInstance, Attrs: es.ConstantAttrs},
			{Name: "caller", Value: es.Accessor{Getter: es.ThrowTypeError, Setter: es.ThrowTypeError}},
			{Name: "arguments", Value: es.Accessor{Getter: es.ThrowTypeError, Setter: es.ThrowTypeError}},
		},
	},
}

var functionPrototypeHasInstanceBuiltin = es.BuiltinFunction[anyValue]{
	Object:    "Function.prototype",
	Intrinsic: es.FunctionPrototypeHasInstance,
	Name:      "[Symbol.hasInstance]",
	Length:    1,
	This:      asAnyValue,
	Method:    anyValue.hasInstance,
}

func (c functionConstructor) construct(a *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	return createDynamicFunction(a, c.ctor, newTarget, c.kind, args)
}

// createDynamicFunction is CreateDynamicFunction, which makes a function of the current realm from the source text
// of its parameters and body.
func createDynamicFunction(
	a *es.Agent, constructor es.Intrinsic, newTarget *es.Object, kind es.DynamicFunctionKind, args []value.Value,
) value.Value {
	if newTarget == nil {
		newTarget = a.Realm().Intrinsic(constructor)
	}
	var params value.Builder
	body := value.Empty()
	if len(args) > 0 {
		for i, param := range args[:len(args)-1] {
			if i > 0 {
				params.AddUnit(',')
			}
			addString(a, &params, es.ToString(a, param))
		}
		body = es.ToString(a, args[len(args)-1])
	}
	if a.CreateDynamicFunction == nil {
		a.ThrowTypeError("functions cannot be created from source text in this agent")
	}
	return a.CreateDynamicFunction(a, newTarget, kind, buildString(a, &params), body).Value()
}

func (obj functionPrototype) apply(a *es.Agent, args []value.Value) value.Value {
	argArray := es.Argument(args, 1)
	if argArray.IsNullish() {
		return es.Call(a, obj.Value(), es.Argument(args, 0))
	}
	argList := es.CreateListFromArrayLike(a, argArray, "the arg array of Function.prototype.apply")
	return es.Call(a, obj.Value(), es.Argument(args, 0), argList...)
}

func (obj functionPrototype) bind(a *es.Agent, args []value.Value) value.Value {
	var boundArgs []value.Value
	if len(args) > 1 {
		boundArgs = slices.Clone(args[1:])
	}
	bound := es.BoundFunctionCreate(a, obj.Object, es.Argument(args, 0), boundArgs)
	length := 0.0
	if es.HasOwnProperty(a, obj.Object, keyLength) {
		if targetLen := obj.Get(a, keyLength, obj.Value()); targetLen.IsNumber() {
			switch n := targetLen.Float(); {
			case math.IsInf(n, 1):
				length = n
			case !math.IsInf(n, -1):
				length = max(value.ToIntegerOrInfinity(n)-float64(len(boundArgs)), 0)
			}
		}
	}
	es.SetFunctionLength(a, bound, length)
	name := obj.Get(a, keyName, obj.Value())
	if !name.IsString() {
		name = value.Empty().Value()
	}
	es.SetFunctionName(a, bound, name, "bound")
	return bound.Value()
}

func (obj functionPrototype) call(a *es.Agent, args []value.Value) value.Value {
	if len(args) == 0 {
		return es.Call(a, obj.Value(), value.Undefined())
	}
	return es.Call(a, obj.Value(), args[0], args[1:]...)
}

func (v anyValue) hasInstance(a *es.Agent, args []value.Value) value.Value {
	return value.Bool(es.OrdinaryHasInstance(a, v.Value, es.Argument(args, 0), ""))
}
