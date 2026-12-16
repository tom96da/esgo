// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

// Package builtins holds the built-in objects of a realm and the properties they give its global object.
package builtins

import (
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
	},
}

// SetDefaultGlobalBindings gives the global object of the realm r the properties that the specification defines.
func SetDefaultGlobalBindings(r *es.Realm) { globalBuiltin.Extend(r, r.Global()) }

// globalFunctions has the functions of the global object as its methods.
type globalFunctions struct{}

var evalBuiltin = es.BuiltinFunction[globalFunctions]{
	Intrinsic: es.Eval, Name: "eval", Length: 1, Method: globalFunctions.eval,
}

func (globalFunctions) eval(c *es.Agent, args []value.Value) value.Value {
	if len(args) == 0 {
		return value.Undefined()
	}
	if c.PerformEval == nil {
		c.ThrowTypeError("code cannot be evaluated from source text in this agent")
	}
	return c.PerformEval(c, args[0])
}
