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

// ReferenceBaseObject is the baseObj of GetValue, PutValue and the delete operator, ToObject of the base of a property
// reference whose key is not yet a property key. A message names the base by its source name when name is not empty.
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

func ThrowReadOnly(a *Agent, k value.Key) {
	a.ThrowTypeError("cannot assign to the read-only property " + QuoteKey(k))
}

// ThrowNotAssignable throws the TypeError of a strict assignment of the property k that [[Set]] of o refused for the
// receiver. A message names a receiver that is not an object by its source name when name is not empty.
func ThrowNotAssignable(a *Agent, o *Object, receiver value.Value, k value.Key, name string) {
	ownSet, readOnly := refusedBy(a, o, k, false)
	r := ObjectOf(receiver)
	if r != nil && r != o && !ownSet && !readOnly {
		ownSet, readOnly = refusedBy(a, r, k, true)
	}
	switch {
	case readOnly:
		ThrowReadOnly(a, k)
	case ownSet || r != nil && r.IsExtensible(a):
		a.ThrowTypeError("cannot assign to the property " + QuoteKey(k))
	case r != nil:
		a.ThrowTypeError("cannot add the property " + QuoteKey(k) + " to an object that is not extensible")
	}
	a.ThrowTypeError("cannot set the property " + QuoteKey(k) + " of " + Described(name, receiver))
}

// refusedBy reports whether an object whose [[Set]] is its own refused the assignment of k, and whether a property
// that cannot be written did, looking at o and its prototypes, or at o alone with own.
func refusedBy(a *Agent, o *Object, k value.Key, own bool) (bool, bool) {
	for p := o; p != nil; p = p.GetPrototypeOf(a) {
		if p.shape.kind.Set != nil {
			return true, false // Avoids reading the properties of an object whose [[Set]] is its own, such as a proxy.
		}
		if d, ok := p.GetOwnProperty(a, k); ok {
			return false, d.IsAccessor() && d.Setter.IsUndefined() || d.IsData() && d.Attrs&AttrWritable == 0
		}
		if own {
			break
		}
	}
	return false, false
}

func ThrowNotDeletable(a *Agent, k value.Key) {
	a.ThrowTypeError("cannot delete the property " + QuoteKey(k))
}

func ThrowNotReference(a *Agent) {
	a.ThrowReferenceError("the expression is not a reference")
}
