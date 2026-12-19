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

// functionConstructor is the Function constructor.
type functionConstructor struct{}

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
			{Name: "length", Value: 0.0, Attrs: es.ConfigurableOnly},
			{Name: "name", Value: "", Attrs: es.ConfigurableOnly},
			{Name: "apply", Length: 2, Method: functionPrototype.apply},
			{Name: "bind", Length: 1, Method: functionPrototype.bind},
			{Name: "call", Length: 1, Method: functionPrototype.call},
			{Name: "constructor", Value: es.FunctionConstructor},
			{Symbol: value.SymbolHasInstance, Value: es.FunctionPrototypeHasInstance, Attrs: es.ConstantAttrs},
			{Name: "caller", Value: es.Accessor{Get: es.ThrowTypeError, Set: es.ThrowTypeError}},
			{Name: "arguments", Value: es.Accessor{Get: es.ThrowTypeError, Set: es.ThrowTypeError}},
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

// construct is the Function constructor, which makes a function of the current realm from the source text
// of its parameters and body.
func (functionConstructor) construct(c *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget == nil {
		newTarget = c.Realm().Intrinsic(es.FunctionConstructor)
	}
	var params value.Builder
	body := value.Empty()
	if len(args) > 0 {
		for i, param := range args[:len(args)-1] {
			if i > 0 {
				params.AddUnit(',')
			}
			addString(c, &params, es.ToString(c, param))
		}
		body = es.ToString(c, args[len(args)-1])
	}
	if c.CreateDynamicFunction == nil {
		c.ThrowTypeError("functions cannot be created from source text in this agent")
	}
	return c.CreateDynamicFunction(c, buildString(c, &params), body, newTarget).Value()
}

func (obj functionPrototype) apply(c *es.Agent, args []value.Value) value.Value {
	argArray := es.Argument(args, 1)
	if argArray.IsNullish() {
		return es.Call(c, obj.Value(), es.Argument(args, 0))
	}
	return es.Call(c, obj.Value(), es.Argument(args, 0), es.CreateListFromArrayLike(c, argArray)...)
}

func (obj functionPrototype) bind(c *es.Agent, args []value.Value) value.Value {
	var boundArgs []value.Value
	if len(args) > 1 {
		boundArgs = slices.Clone(args[1:])
	}
	bound := es.BoundFunctionCreate(c, obj.Object, es.Argument(args, 0), boundArgs)
	length := 0.0
	if es.HasOwnProperty(c, obj.Object, keyLength) {
		if targetLen := obj.Get(c, keyLength, obj.Value()); targetLen.IsNumber() {
			switch n := targetLen.Float(); {
			case math.IsInf(n, 1):
				length = n
			case !math.IsInf(n, -1):
				length = max(value.IntegerOrInfinity(n)-float64(len(boundArgs)), 0)
			}
		}
	}
	es.SetFunctionLength(c, bound, length)
	name := obj.Get(c, keyName, obj.Value())
	if !name.IsString() {
		name = value.Empty().Value()
	}
	es.SetFunctionName(c, bound, name, "bound")
	return bound.Value()
}

func (obj functionPrototype) call(c *es.Agent, args []value.Value) value.Value {
	if len(args) == 0 {
		return es.Call(c, obj.Value(), value.Undefined())
	}
	return es.Call(c, obj.Value(), args[0], args[1:]...)
}

func (v anyValue) hasInstance(c *es.Agent, args []value.Value) value.Value {
	return value.Bool(es.OrdinaryHasInstance(c, v.Value, es.Argument(args, 0), ""))
}
