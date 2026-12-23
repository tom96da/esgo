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

func arrayDefineOwnProperty(a *Agent, obj *Object, k value.Key, desc PropertyDescriptor) bool {
	if k == keyLength {
		return ArraySetLength(a, obj, desc)
	}
	if !k.IsIndex() || k.Index() == maxUint32 {
		return obj.OrdinaryDefineOwnProperty(a, k, desc)
	}
	length := ArrayLength(obj)
	index := k.Index()
	if index >= length && !arrayLengthWritable(obj) {
		return false
	}
	if !obj.OrdinaryDefineOwnProperty(a, k, desc) {
		return false
	}
	if index >= length {
		obj.slots[arrayLengthSlot] = value.Number(float64(index) + 1)
	}
	return true
}

// ThrowInvalidArrayLength throws RangeError for a length that no array can have.
func ThrowInvalidArrayLength(a *Agent) { a.ThrowRangeError("invalid array length") }

// ArrayCreate returns an Array of length with the prototype proto, or %Array.prototype% when proto is nil.
func ArrayCreate(a *Agent, length float64, proto *Object) *Object {
	if length > math.MaxUint32 {
		ThrowInvalidArrayLength(a)
	}
	if proto == nil {
		proto = a.realm.Intrinsic(ArrayPrototype)
	}
	return newArray(a, proto, length)
}

func newArray(a *Agent, proto *Object, length float64) *Object {
	array := &ordinary{}
	InitHeader(a, &array.Object, proto, arrayKind)
	array.slots = array.inline[:0:inlineSlots]
	array.store(keyLength, DataDescriptor(value.Number(length), AttrWritable), false)
	return &array.Object
}

// ArraySpeciesCreate returns a new array of length that the constructor of originalArray makes, which is an Array
// of the current realm when originalArray is not an Array or its constructor gives no other.
func ArraySpeciesCreate(a *Agent, originalArray *Object, length float64) *Object {
	if !IsArray(a, originalArray.Value()) {
		return ArrayCreate(a, length, nil)
	}
	ctor := originalArray.Get(a, keyConstructor, originalArray.Value())
	if o := ObjectOf(ctor); o != nil && o.IsConstructor() {
		if realm := GetFunctionRealm(a, o); realm != a.realm && o == realm.Intrinsic(ArrayConstructor) {
			ctor = value.Undefined()
		}
	}
	if o := ObjectOf(ctor); o != nil {
		ctor = o.Get(a, keySpecies, ctor)
		if ctor.IsNull() {
			ctor = value.Undefined()
		}
	}
	if ctor.IsUndefined() {
		return ArrayCreate(a, length, nil)
	}
	o := ObjectOf(ctor)
	if o == nil || !o.IsConstructor() {
		ThrowNotConstructor(a, "", ctor)
	}
	return ObjectOf(Construct(a, o, []value.Value{value.Number(length)}, nil))
}

// ArraySetLength is the [[DefineOwnProperty]] of an Array for its length.
//
//nolint:gocognit // the specification's steps in order, as deleting needs the length and writability the steps set
func ArraySetLength(a *Agent, array *Object, desc PropertyDescriptor) bool {
	if !desc.has(HasValue) {
		return array.OrdinaryDefineOwnProperty(a, keyLength, desc)
	}
	newLength := value.ToUint32(ToNumber(a, desc.Value))
	if float64(newLength) != ToNumber(a, desc.Value) {
		ThrowInvalidArrayLength(a)
	}
	desc.Value = value.Number(float64(newLength))
	oldLength := ArrayLength(array)
	if newLength >= oldLength {
		return array.OrdinaryDefineOwnProperty(a, keyLength, desc)
	}
	if !arrayLengthWritable(array) {
		return false
	}
	newWritable := !desc.has(HasWritable) || desc.Attrs&AttrWritable != 0
	if !newWritable {
		desc.Attrs |= AttrWritable
	}
	if !array.OrdinaryDefineOwnProperty(a, keyLength, desc) {
		return false
	}
	keys := array.indexKeys()
	for _, i := range slices.Backward(keys) {
		if i < newLength {
			break
		}
		if !array.Delete(a, value.IndexKey(i)) {
			desc.Value = value.Number(float64(i) + 1)
			if !newWritable {
				desc.Attrs &^= AttrWritable
			}
			array.OrdinaryDefineOwnProperty(a, keyLength, desc)
			return false
		}
	}
	if !newWritable {
		array.OrdinaryDefineOwnProperty(a, keyLength, PropertyDescriptor{Has: HasWritable})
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
func CreateArrayFromList(a *Agent, list []value.Value) *Object {
	array := ArrayCreate(a, 0, nil)
	array.elems.set(list)
	array.slots[arrayLengthSlot] = value.Number(float64(len(list)))
	return array
}

// IsArray reports whether v is an Array or a proxy for one, and throws TypeError for a proxy that was revoked.
func IsArray(a *Agent, v value.Value) bool {
	o := ObjectOf(v)
	for o != nil && o.shape.kind.proxy {
		o = validateNonRevokedProxy(a, o).target
	}
	return o != nil && o.shape.kind == arrayKind
}
