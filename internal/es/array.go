// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"math"
	"slices"

	"github.com/tom96da/esgo/internal/value"
)

// An Array keeps its length as the ordinary property in its first slot, which ArrayCreate defines first and which
// is never configurable, so it stays there.
const arrayLengthSlot = 0

//nolint:gochecknoglobals // a kind is a fixed table that every agent shares
var arrayKind = &ObjectKind{Name: "Array", DefineOwnProperty: arrayDefineOwnProperty}

func arrayDefineOwnProperty(c *Agent, obj *Object, k value.Key, desc PropertyDescriptor) bool {
	if k == keyLength {
		return ArraySetLength(c, obj, desc)
	}
	if !k.IsIndex() || k.Index() == maxUint32 {
		return obj.OrdinaryDefineOwnProperty(c, k, desc)
	}
	length := ArrayLength(obj)
	index := k.Index()
	if index >= length && !arrayLengthWritable(obj) {
		return false
	}
	if !obj.OrdinaryDefineOwnProperty(c, k, desc) {
		return false
	}
	if index >= length {
		obj.slots[arrayLengthSlot] = value.Number(float64(index) + 1)
	}
	return true
}

// ArrayCreate returns an Array of length with the prototype proto, or %Array.prototype% when proto is nil.
func ArrayCreate(c *Agent, length float64, proto *Object) *Object {
	if length > math.MaxUint32 {
		c.ThrowRangeError("invalid array length")
	}
	if proto == nil {
		proto = c.realm.Intrinsic(ArrayPrototype)
	}
	return newArray(c, proto, length)
}

func newArray(c *Agent, proto *Object, length float64) *Object {
	a := &ordinary{}
	InitHeader(c, &a.Object, proto, arrayKind)
	a.slots = a.inline[:0:inlineSlots]
	a.store(keyLength, DataDescriptor(value.Number(length), AttrWritable), false)
	return &a.Object
}

// ArraySetLength is the [[DefineOwnProperty]] of an Array for its length.
//
//nolint:gocognit // the specification's steps in order, as deleting needs the length and writability the steps set
func ArraySetLength(c *Agent, array *Object, desc PropertyDescriptor) bool {
	if !desc.has(HasValue) {
		return array.OrdinaryDefineOwnProperty(c, keyLength, desc)
	}
	newLength := value.ToUint32(ToNumber(c, desc.Value))
	if float64(newLength) != ToNumber(c, desc.Value) {
		c.ThrowRangeError("invalid array length")
	}
	desc.Value = value.Number(float64(newLength))
	oldLength := ArrayLength(array)
	if newLength >= oldLength {
		return array.OrdinaryDefineOwnProperty(c, keyLength, desc)
	}
	if !arrayLengthWritable(array) {
		return false
	}
	newWritable := !desc.has(HasWritable) || desc.Attrs&AttrWritable != 0
	if !newWritable {
		desc.Attrs |= AttrWritable
	}
	if !array.OrdinaryDefineOwnProperty(c, keyLength, desc) {
		return false
	}
	keys := array.indexKeys()
	for _, i := range slices.Backward(keys) {
		if i < newLength {
			break
		}
		if !array.Delete(c, value.IndexKey(i)) {
			desc.Value = value.Number(float64(i) + 1)
			if !newWritable {
				desc.Attrs &^= AttrWritable
			}
			array.OrdinaryDefineOwnProperty(c, keyLength, desc)
			return false
		}
	}
	if !newWritable {
		array.OrdinaryDefineOwnProperty(c, keyLength, PropertyDescriptor{Has: HasWritable})
	}
	return true
}

// ArrayLength returns the length of the Array o.
func ArrayLength(o *Object) uint32 {
	return uint32(o.slots[arrayLengthSlot].Float())
}

func arrayLengthWritable(o *Object) bool {
	return o.shape.props[arrayLengthSlot].attrs&AttrWritable != 0
}

// CreateArrayFromList returns an Array of the current realm with the elements of list.
func CreateArrayFromList(c *Agent, list []value.Value) *Object {
	a := ArrayCreate(c, 0, nil)
	dense := make([]value.Value, len(list))
	copy(dense, list)
	a.elems.set(dense)
	a.slots[arrayLengthSlot] = value.Number(float64(len(list)))
	return a
}

// IsArray reports whether v is an Array.
func IsArray(v value.Value) bool {
	o := ObjectOf(v)
	return o != nil && o.shape.kind == arrayKind
}
