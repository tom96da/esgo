// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"unsafe"

	"github.com/tom96da/esgo/internal/value"
)

// wrapper is an object with a primitive value in an internal slot, such as [[BooleanData]].
type wrapper struct {
	ordinary

	primitive value.Value
}

//nolint:gochecknoglobals // a kind is a fixed table that every agent shares
var (
	booleanKind = &ObjectKind{Name: "Boolean"}
	stringKind  = &ObjectKind{
		Name:              "String",
		GetOwnProperty:    stringGetOwnProperty,
		DefineOwnProperty: stringDefineOwnProperty,
		OwnPropertyKeys:   stringOwnPropertyKeys,
	}
	symbolKind = &ObjectKind{Name: "Symbol"}
	numberKind = &ObjectKind{Name: "Number"}
	bigintKind = &ObjectKind{Name: "BigInt"}
)

func newWrapper(a *Agent, proto *Object, kind *ObjectKind, primitive value.Value) *Object {
	w := &wrapper{primitive: primitive}
	InitHeader(a, &w.Object, proto, kind)
	w.slots = w.inline[:0:inlineSlots]
	return &w.Object
}

// NewPrimitiveObject returns a Boolean, Number, String, Symbol or BigInt object with the prototype proto that holds
// primitive.
func NewPrimitiveObject(a *Agent, proto *Object, primitive value.Value) *Object {
	switch primitive.Kind() {
	case value.KindBoolean:
		return newWrapper(a, proto, booleanKind, primitive)
	case value.KindNumber:
		return newWrapper(a, proto, numberKind, primitive)
	case value.KindString:
		return newStringObject(a, proto, primitive.Str())
	case value.KindSymbol:
		return newWrapper(a, proto, symbolKind, primitive)
	case value.KindBigInt:
		return newWrapper(a, proto, bigintKind, primitive)
	case value.KindUndefined, value.KindNull, value.KindObject, value.KindHole, value.KindUninitialized,
		value.KindInternal:
	}
	a.ThrowTypeError(NotA("", primitive, "a Boolean, Number, String, Symbol or BigInt value"))
	return nil
}

// PrimitiveOf returns the primitive in the internal slot of a Boolean, String, Symbol, Number or BigInt object, and
// false for any other object.
func PrimitiveOf(o *Object) (value.Value, bool) {
	switch o.shape.kind {
	case booleanKind, stringKind, symbolKind, numberKind, bigintKind:
		return (*wrapper)(unsafe.Pointer(o)).primitive, true
	}
	return value.Value{}, false
}

// newStringObject is StringCreate.
func newStringObject(a *Agent, proto *Object, s value.String) *Object {
	o := newWrapper(a, proto, stringKind, s.Value())
	length := value.Number(float64(s.Len()))
	o.OrdinaryDefineOwnProperty(a, keyLength, DataDescriptor(length, 0))
	return o
}

func stringOf(o *Object) value.String { return (*wrapper)(unsafe.Pointer(o)).primitive.Str() }

// stringIndexProperty is StringGetOwnProperty.
func stringIndexProperty(o *Object, k value.Key) (PropertyDescriptor, bool) {
	s := stringOf(o)
	if !k.IsIndex() || int64(k.Index()) >= int64(s.Len()) {
		return PropertyDescriptor{}, false
	}
	unit := s.Sub(int(k.Index()), int(k.Index())+1)
	return DataDescriptor(unit.Value(), AttrEnumerable), true
}

func stringGetOwnProperty(a *Agent, o *Object, k value.Key) (PropertyDescriptor, bool) {
	if d, ok := o.OrdinaryGetOwnProperty(a, k); ok {
		return d, true
	}
	return stringIndexProperty(o, k)
}

func stringDefineOwnProperty(a *Agent, o *Object, k value.Key, d PropertyDescriptor) bool {
	if current, ok := stringIndexProperty(o, k); ok {
		return compatible(d, current)
	}
	return o.OrdinaryDefineOwnProperty(a, k, d)
}

func stringOwnPropertyKeys(a *Agent, o *Object) []value.Key {
	n := stringOf(o).Len()
	own := o.OrdinaryOwnPropertyKeys(a)
	keys := make([]value.Key, 0, n+len(own))
	for i := range n {
		keys = append(keys, value.IndexKey(uint32(i&maxUint32)))
	}
	return append(keys, own...)
}
