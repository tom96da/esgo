// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"unsafe"

	"github.com/tom96da/esgo/internal/value"
)

// PrivateName is a Private Name, whose identity is the pointer.
type PrivateName struct {
	Description value.String // The source text of the name, with the leading #.
}

// Value returns the name as an internal value, which a frame slot of a private name binding holds.
func (n *PrivateName) Value() value.Value { return value.FromInternal(unsafe.Pointer(n)) }

// PrivateNameOf requires that v holds a private name.
func PrivateNameOf(v value.Value) *PrivateName { return (*PrivateName)(v.Pointer()) }

// PrivateElementKind is the [[Kind]] of a PrivateElement.
type PrivateElementKind uint8

const (
	PrivateField PrivateElementKind = iota
	PrivateMethod
	PrivateAccessor
)

// PrivateElement is a PrivateElement record. Value is for a field or a method, and Getter and Setter, undefined when
// absent, for an accessor.
type PrivateElement struct {
	Key    *PrivateName
	Kind   PrivateElementKind
	Value  value.Value
	Getter value.Value
	Setter value.Value
}

// PrivateElementFind returns the element of o named name, and nil when o has none.
func PrivateElementFind(o *Object, name *PrivateName) *PrivateElement {
	if o.ext == nil {
		return nil
	}
	for i := range o.ext.private {
		if o.ext.private[i].Key == name {
			return &o.ext.private[i]
		}
	}
	return nil
}

// PrivateFieldAdd adds the private field name to o, and throws TypeError when o has it already.
func PrivateFieldAdd(a *Agent, o *Object, name *PrivateName, v value.Value) {
	if PrivateElementFind(o, name) != nil {
		a.ThrowTypeError("the object already has the private field " + Quote(name.Description))
	}
	ext := o.extension()
	ext.private = append(ext.private, PrivateElement{Key: name, Kind: PrivateField, Value: v})
}

// PrivateMethodOrAccessorAdd adds a private method or accessor to o, and throws TypeError when o has it already.
func PrivateMethodOrAccessorAdd(a *Agent, o *Object, method *PrivateElement) {
	if PrivateElementFind(o, method.Key) != nil {
		a.ThrowTypeError("the object already has the private method " + Quote(method.Key.Description))
	}
	ext := o.extension()
	ext.private = append(ext.private, *method)
}

// PrivateGet reads the private member name of obj through the getter of an accessor, and throws TypeError when
// obj lacks it.
func PrivateGet(a *Agent, obj *Object, name *PrivateName) value.Value {
	entry := PrivateElementFind(obj, name)
	if entry == nil {
		a.ThrowTypeError("the object has no private member " + Quote(name.Description))
	}
	switch entry.Kind {
	case PrivateField, PrivateMethod:
		return entry.Value
	case PrivateAccessor:
	}
	if entry.Getter.IsUndefined() {
		a.ThrowTypeError("the private accessor " + Quote(name.Description) + " has no getter")
	}
	return Call(a, entry.Getter, obj.Value())
}

// PrivateSet writes the private member name of obj through the setter of an accessor, and throws TypeError when
// obj lacks it or it is a method.
func PrivateSet(a *Agent, obj *Object, name *PrivateName, val value.Value) {
	entry := PrivateElementFind(obj, name)
	if entry == nil {
		a.ThrowTypeError("the object has no private member " + Quote(name.Description))
	}
	switch entry.Kind {
	case PrivateField:
		entry.Value = val
		return
	case PrivateMethod:
		a.ThrowTypeError("cannot assign to the private method " + Quote(name.Description))
	case PrivateAccessor:
	}
	if entry.Setter.IsUndefined() {
		a.ThrowTypeError("the private accessor " + Quote(name.Description) + " has no setter")
	}
	Call(a, entry.Setter, obj.Value(), val)
}

// InitializeInstanceElements adds the private methods and the fields of the class constructor f to o.
func InitializeInstanceElements(a *Agent, o *Object, f *Function) {
	if f.Class == nil {
		return
	}
	for i := range f.Class.PrivateMethods {
		PrivateMethodOrAccessorAdd(a, o, &f.Class.PrivateMethods[i])
	}
	if f.Class.Init != nil {
		Call(a, f.Class.Init.Value(), o.Value())
	}
}
