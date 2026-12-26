// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/value"

// BaseUse is what an operation does through a property reference, which a message about its base names.
type BaseUse uint8

const (
	BaseGet    BaseUse = iota // GetValue.
	BasePut                   // PutValue.
	BaseDelete                // The delete operator.
)

func (u BaseUse) verb() string {
	switch u {
	case BaseGet:
		return "read"
	case BasePut:
		return "set"
	case BaseDelete:
		return "delete"
	}
	return "use"
}

// ReferenceBaseObject is the baseObj of GetValue, PutValue and the delete operator, ToObject of the base of a
// property reference whose key is not yet a property key. The source names the base name unless it is empty.
func ReferenceBaseObject(a *Agent, base, key value.Value, name string, use BaseUse) *Object {
	if base.IsNullish() {
		throwUseNullish(a, base, key, name, use)
	}
	return ToObject(a, base, "")
}

func throwUseNullish(a *Agent, base, key value.Value, name string, use BaseUse) {
	property := "a property"
	if key.IsString() || key.IsSymbol() || key.IsNumber() {
		property = "the property " + DescribeValue(key)
	}
	a.ThrowTypeError("cannot " + use.verb() + " " + property + " of " + Described(name, base))
}

// ThrowReadOnly throws TypeError for a strict assignment that the property k refused.
func ThrowReadOnly(a *Agent, k value.Key) {
	a.ThrowTypeError("cannot assign to the read-only property " + QuoteKey(k))
}

// ThrowNotDeletable throws TypeError for a strict delete that the property k refused.
func ThrowNotDeletable(a *Agent, k value.Key) {
	a.ThrowTypeError("cannot delete the property " + QuoteKey(k))
}

// ThrowNotReference throws ReferenceError for an assignment to an expression that is not a reference.
func ThrowNotReference(a *Agent) {
	a.ThrowReferenceError("the expression is not a reference")
}
