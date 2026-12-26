// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package esgo

import (
	"errors"
	"unsafe"

	"github.com/tom96da/esgo/internal/es"
)

// Property is a method, an accessor or a value that a definition gives an object under a name or a symbol.
type Property[T any] = es.PropertyBase[T, *Agent, Value]

// PropertyAttrs says which attributes a property has.
type PropertyAttrs = es.PropertyAttrs

const (
	DefaultAttrs      = es.DefaultAttrs      // Writable and configurable, or configurable for an accessor.
	ConstantAttrs     = es.ConstantAttrs     // None.
	ConfigurableAttrs = es.ConfigurableAttrs // Configurable.
	AllAttrs          = es.AllAttrs          // Writable, enumerable and configurable.
)

// BuiltinObject defines properties for an object. The methods it defines take a receiver of type T.
type BuiltinObject[T any] es.BuiltinObjectBase[T, *Agent, Value]

// ErrNotObject is the error of Extend for a value that is not an object.
var ErrNotObject = errors.New("esgo: not an object")

// Extend adds the properties of the definition to obj, an object of r, and returns a throw of their definition as an
// UncaughtError. It panics for a wrong definition.
func (b *BuiltinObject[T]) Extend(r *Realm, obj Value) error {
	//nolint:gosec // the two types have one memory layout
	def := (*es.BuiltinObject[T])(unsafe.Pointer(b))
	def.Check()
	target := es.ObjectOf(obj.v)
	if target == nil {
		return ErrNotObject
	}
	agent := r.r.AgentSignifier()
	return throwError(agent, agent.Catch(func() { def.Extend(&r.r, target) }))
}
