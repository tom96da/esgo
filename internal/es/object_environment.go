// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/value"

// Object Environment Records (9.1.1.2), for the binding object of a with statement.

// ObjectEnvironmentHasBinding is HasBinding of the Object Environment Record of a with statement whose binding object
// is obj.
func ObjectEnvironmentHasBinding(a *Agent, obj *Object, k value.Key) bool {
	if !obj.HasProperty(a, k) {
		return false
	}
	unscopables := ObjectOf(obj.Get(a, value.AtomKey(value.SymbolUnscopables.Symbol()), obj.Value()))
	return unscopables == nil || !ToBoolean(unscopables.Get(a, k, unscopables.Value()))
}

// ObjectEnvironmentSetMutableBinding is SetMutableBinding of an Object Environment Record whose binding object is obj.
func ObjectEnvironmentSetMutableBinding(a *Agent, obj *Object, name *value.Atom, val value.Value, strict bool) {
	k := value.AtomKey(name)
	if !obj.HasProperty(a, k) && strict {
		ThrowNotDefined(a, k)
	}
	Set(a, obj, k, val, strict)
}

// ObjectEnvironmentGetBindingValue is GetBindingValue of an Object Environment Record whose binding object is obj.
func ObjectEnvironmentGetBindingValue(a *Agent, obj *Object, name *value.Atom, strict bool) value.Value {
	k := value.AtomKey(name)
	if !obj.HasProperty(a, k) {
		if strict {
			ThrowNotDefined(a, k)
		}
		return value.Undefined()
	}
	return obj.Get(a, k, obj.Value())
}
