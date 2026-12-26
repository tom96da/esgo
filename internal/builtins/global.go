// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

// Package builtins holds the built-in objects of a realm and the properties they give its global object.
package builtins

import (
	"math"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// globalBuiltin has no methods, as the functions of the global object are intrinsics with definitions of their own.
var globalBuiltin = es.BuiltinObject[struct{}]{
	Properties: []es.Property[struct{}]{
		{Name: "globalThis", Value: es.GlobalThis},
		{Name: "Infinity", Value: es.InfinityValue, Attrs: es.ConstantAttrs},
		{Name: "NaN", Value: es.NaNValue, Attrs: es.ConstantAttrs},
		{Name: "undefined", Value: es.UndefinedValue, Attrs: es.ConstantAttrs},
		{Name: "eval", Value: es.Eval},
		{Name: "isFinite", Value: es.IsFinite},
		{Name: "isNaN", Value: es.IsNaN},
		{Name: "parseFloat", Value: es.ParseFloat},
		{Name: "parseInt", Value: es.ParseInt},
		{Name: "decodeURI", Value: es.DecodeURI},
		{Name: "decodeURIComponent", Value: es.DecodeURIComponent},
		{Name: "encodeURI", Value: es.EncodeURI},
		{Name: "encodeURIComponent", Value: es.EncodeURIComponent},
		{Name: "escape", Value: es.Escape},
		{Name: "unescape", Value: es.Unescape},
		{Name: "AggregateError", Value: es.AggregateErrorConstructor},
		{Name: "Array", Value: es.ArrayConstructor},
		{Name: "ArrayBuffer", Value: es.ArrayBufferConstructor},
		{Name: "BigInt", Value: es.BigIntConstructor},
		{Name: "BigInt64Array", Value: es.BigInt64ArrayConstructor},
		{Name: "BigUint64Array", Value: es.BigUint64ArrayConstructor},
		{Name: "Boolean", Value: es.BooleanConstructor},
		{Name: "DataView", Value: es.DataViewConstructor},
		{Name: "Date", Value: es.DateConstructor},
		{Name: "Error", Value: es.ErrorConstructor},
		{Name: "EvalError", Value: es.EvalErrorConstructor},
		{Name: "Float16Array", Value: es.Float16ArrayConstructor},
		{Name: "Float32Array", Value: es.Float32ArrayConstructor},
		{Name: "Float64Array", Value: es.Float64ArrayConstructor},
		{Name: "Function", Value: es.FunctionConstructor},
		{Name: "Int8Array", Value: es.Int8ArrayConstructor},
		{Name: "Int16Array", Value: es.Int16ArrayConstructor},
		{Name: "Int32Array", Value: es.Int32ArrayConstructor},
		{Name: "Iterator", Value: es.IteratorConstructor},
		{Name: "Map", Value: es.MapConstructor},
		{Name: "Number", Value: es.NumberConstructor},
		{Name: "Object", Value: es.ObjectConstructor},
		{Name: "Promise", Value: es.PromiseConstructor},
		{Name: "Proxy", Value: es.ProxyConstructor},
		{Name: "RangeError", Value: es.RangeErrorConstructor},
		{Name: "ReferenceError", Value: es.ReferenceErrorConstructor},
		{Name: "RegExp", Value: es.RegExpConstructor},
		{Name: "Set", Value: es.SetConstructor},
		{Name: "String", Value: es.StringConstructor},
		{Name: "SuppressedError", Value: es.SuppressedErrorConstructor},
		{Name: "Symbol", Value: es.SymbolConstructor},
		{Name: "SyntaxError", Value: es.SyntaxErrorConstructor},
		{Name: "TypeError", Value: es.TypeErrorConstructor},
		{Name: "Uint8Array", Value: es.Uint8ArrayConstructor},
		{Name: "Uint8ClampedArray", Value: es.Uint8ClampedArrayConstructor},
		{Name: "Uint16Array", Value: es.Uint16ArrayConstructor},
		{Name: "Uint32Array", Value: es.Uint32ArrayConstructor},
		{Name: "URIError", Value: es.URIErrorConstructor},
		{Name: "WeakMap", Value: es.WeakMapConstructor},
		{Name: "WeakSet", Value: es.WeakSetConstructor},
		{Name: "JSON", Value: es.JSON},
		{Name: "Math", Value: es.Math},
		{Name: "Reflect", Value: es.Reflect},
	},
}

// SetDefaultGlobalBindings gives the global object of the realm r the properties that the specification defines.
func SetDefaultGlobalBindings(r *es.Realm) { globalBuiltin.Extend(r, r.GlobalObject()) }

// globalFunctions has the functions of the global object as its methods.
type globalFunctions struct{}

var evalBuiltin = es.BuiltinFunction[globalFunctions]{
	Intrinsic: es.Eval, Name: "eval", Length: 1, Method: globalFunctions.eval,
}

func (globalFunctions) eval(a *es.Agent, args []value.Value) value.Value {
	if len(args) == 0 {
		return value.Undefined()
	}
	if a.PerformEval == nil {
		a.ThrowTypeError("code cannot be evaluated from source text in this agent")
	}
	return a.PerformEval(a, args[0])
}

var isFiniteBuiltin = es.BuiltinFunction[globalFunctions]{
	Intrinsic: es.IsFinite, Name: "isFinite", Length: 1, Method: globalFunctions.isFinite,
}

func (globalFunctions) isFinite(a *es.Agent, args []value.Value) value.Value {
	return value.Bool(isFinite(es.ToNumber(a, es.Argument(args, 0))))
}

// isFinite reports whether num is a finite Number.
func isFinite(num float64) bool { return !math.IsInf(num, 0) && !math.IsNaN(num) }

var isNaNBuiltin = es.BuiltinFunction[globalFunctions]{
	Intrinsic: es.IsNaN, Name: "isNaN", Length: 1, Method: globalFunctions.isNaN,
}

func (globalFunctions) isNaN(a *es.Agent, args []value.Value) value.Value {
	return value.Bool(math.IsNaN(es.ToNumber(a, es.Argument(args, 0))))
}

var parseFloatBuiltin = es.BuiltinFunction[globalFunctions]{
	Intrinsic: es.ParseFloat, Name: "parseFloat", Length: 1, Method: globalFunctions.parseFloat,
}

func (globalFunctions) parseFloat(a *es.Agent, args []value.Value) value.Value {
	return value.Number(value.ParseFloat(es.ToString(a, es.Argument(args, 0))))
}

var parseIntBuiltin = es.BuiltinFunction[globalFunctions]{
	Intrinsic: es.ParseInt, Name: "parseInt", Length: 2, Method: globalFunctions.parseInt,
}

func (globalFunctions) parseInt(a *es.Agent, args []value.Value) value.Value {
	s := es.ToString(a, es.Argument(args, 0))
	radix := value.ToInt32(es.ToNumber(a, es.Argument(args, 1)))
	return value.Number(value.ParseInt(s, int(radix)))
}
