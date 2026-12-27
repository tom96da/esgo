// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package esgo

import (
	"unsafe"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// valuesOf avoids copying the arguments.
//
//nolint:gosec // a Value holds only the engine's value
func valuesOf(args []Value) []value.Value { return *(*[]value.Value)(unsafe.Pointer(&args)) }

// Argument returns undefined for a missing argument.
func Argument(args []Value, i int) Value { return Value{es.Argument(valuesOf(args), i)} }

func ToBoolean(v Value) bool { return es.ToBoolean(v.v) }

// ToNumber may call the conversion methods of an object.
func (a *Agent) ToNumber(v Value) float64 { return es.ToNumber(a.setup(), v.v) }

// ToString may call the conversion methods of an object.
func (a *Agent) ToString(v Value) String { return String{es.ToString(a.setup(), v.v)} }

// Get reads the property key of v. The value v may be a primitive.
func (a *Agent) Get(v Value, key string) Value {
	return Value{es.GetV(a.setup(), v.v, value.KeyFromGo(key), "")}
}

// Set writes the property key of v by the rules of a strict assignment. The value v may be a primitive.
func (a *Agent) Set(v Value, key string, w Value) {
	agent := a.setup()
	k := value.KeyFromGo(key)
	if obj := es.ReferenceBaseObject(agent, v.v, k.Value(), "", es.BasePut); !obj.Set(agent, k, w.v, v.v) {
		es.ThrowNotAssignable(agent, obj, v.v, k, "")
	}
}

func (a *Agent) Call(f, this Value, args ...Value) Value {
	return Value{es.Call(a.setup(), f.v, this.v, valuesOf(args)...)}
}
