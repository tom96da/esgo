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

// ThrowInvalidArrayLength throws RangeError for a length that no array can have.
func ThrowInvalidArrayLength(c *Agent) { c.ThrowRangeError("invalid array length") }

// ArrayCreate returns an Array of length with the prototype proto, or %Array.prototype% when proto is nil.
func ArrayCreate(c *Agent, length float64, proto *Object) *Object {
	if length > math.MaxUint32 {
		ThrowInvalidArrayLength(c)
	}
	if proto == nil {
		proto = c.realm.Intrinsic(ArrayPrototype)
	}
	return newArray(c, proto, length)
}

func newArray(c *Agent, proto *Object, length float64) *Object {
	array := &ordinary{}
	InitHeader(c, &array.Object, proto, arrayKind)
	array.slots = array.inline[:0:inlineSlots]
	array.store(keyLength, DataDescriptor(value.Number(length), AttrWritable), false)
	return &array.Object
}

// ArraySpeciesCreate returns a new array of length that the constructor of originalArray makes, which is an Array
// of the current realm when originalArray is not an Array or its constructor gives no other.
func ArraySpeciesCreate(c *Agent, originalArray *Object, length float64) *Object {
	if !IsArray(c, originalArray.Value()) {
		return ArrayCreate(c, length, nil)
	}
	ctor := originalArray.Get(c, keyConstructor, originalArray.Value())
	if o := ObjectOf(ctor); o != nil && o.IsConstructor() {
		if realm := GetFunctionRealm(c, o); realm != c.realm && o == realm.Intrinsic(ArrayConstructor) {
			ctor = value.Undefined()
		}
	}
	if o := ObjectOf(ctor); o != nil {
		ctor = o.Get(c, keySpecies, ctor)
		if ctor.IsNull() {
			ctor = value.Undefined()
		}
	}
	if ctor.IsUndefined() {
		return ArrayCreate(c, length, nil)
	}
	o := ObjectOf(ctor)
	if o == nil || !o.IsConstructor() {
		ThrowNotConstructor(c, "", ctor)
	}
	return ObjectOf(Construct(c, o, []value.Value{value.Number(length)}, nil))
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
		ThrowInvalidArrayLength(c)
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

// CreateArrayFromList returns an Array of the current realm with the elements of list, which becomes the memory of the
// array. The caller leaves list alone afterwards.
func CreateArrayFromList(c *Agent, list []value.Value) *Object {
	array := ArrayCreate(c, 0, nil)
	array.elems.set(list)
	array.slots[arrayLengthSlot] = value.Number(float64(len(list)))
	return array
}

// IsArray reports whether v is an Array or a proxy for one, and throws TypeError for a proxy that was revoked.
func IsArray(c *Agent, v value.Value) bool {
	o := ObjectOf(v)
	for o != nil && o.shape.kind.proxy {
		o = validateNonRevokedProxy(c, o).target
	}
	return o != nil && o.shape.kind == arrayKind
}
