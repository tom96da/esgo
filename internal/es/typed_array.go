// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"math"

	"github.com/tom96da/esgo/internal/value"
)

// TypedArray Exotic Objects (10.4.5).

type TypedArray struct {
	Object

	viewedArrayBuffer *ArrayBuffer
	elementType       ElementType
	byteOffset        int
	arrayLength       int // AutoLength for the length that its buffer gives it.
}

//nolint:gochecknoglobals // a kind is a fixed table that every agent shares
var typedArrayKind = &ObjectKind{
	Name:              "TypedArray",
	PreventExtensions: typedArrayPreventExtensions,
	GetOwnProperty:    typedArrayGetOwnProperty,
	HasProperty:       typedArrayHasProperty,
	DefineOwnProperty: typedArrayDefineOwnProperty,
	Get:               typedArrayGet,
	Set:               typedArraySet,
	Delete:            typedArrayDelete,
	OwnPropertyKeys:   typedArrayOwnPropertyKeys,
	typedArray:        true,
}

// AsTypedArray returns the TypedArray in v, and false when v is none.
func AsTypedArray(_ *Agent, v value.Value) (*TypedArray, bool) {
	return OfKind[TypedArray](v, typedArrayKind)
}

// NewTypedArray returns a TypedArray of arrayLength elements, which start at byteOffset of buffer.
func NewTypedArray(a *Agent, proto *Object, t ElementType, buffer *ArrayBuffer,
	byteOffset, arrayLength int,
) *TypedArray {
	return Create(a, proto, typedArrayKind, &TypedArray{
		viewedArrayBuffer: buffer, elementType: t, byteOffset: byteOffset, arrayLength: arrayLength,
	})
}

func typedArrayPreventExtensions(a *Agent, o *Object) bool {
	if ta := As[TypedArray](o); ta.HasAutoLength() || !ta.viewedArrayBuffer.IsFixedLengthArrayBuffer() {
		return false
	}
	o.OrdinaryPreventExtensions(a)
	return true
}

func typedArrayGetOwnProperty(a *Agent, o *Object, k value.Key) (PropertyDescriptor, bool) {
	ta := As[TypedArray](o)
	element, numeric := ta.at(k)
	if !numeric {
		return o.OrdinaryGetOwnProperty(a, k)
	}
	if element == nil {
		return PropertyDescriptor{}, false
	}
	return DataDescriptor(ta.elementType.Get(element), AttrDefault), true
}

func typedArrayHasProperty(a *Agent, o *Object, k value.Key) bool {
	if element, numeric := As[TypedArray](o).at(k); numeric {
		return element != nil
	}
	return o.OrdinaryHasProperty(a, k)
}

func typedArrayDefineOwnProperty(a *Agent, o *Object, k value.Key, desc PropertyDescriptor) bool {
	ta := As[TypedArray](o)
	element, numeric := ta.at(k)
	if !numeric {
		return o.OrdinaryDefineOwnProperty(a, k, desc)
	}
	if element == nil || desc.IsAccessor() ||
		desc.has(HasConfigurable) && desc.Attrs&AttrConfigurable == 0 ||
		desc.has(HasEnumerable) && desc.Attrs&AttrEnumerable == 0 ||
		desc.has(HasWritable) && desc.Attrs&AttrWritable == 0 {
		return false
	}
	if desc.has(HasValue) {
		ta.setElementAtKey(a, k, desc.Value)
	}
	return true
}

func typedArrayGet(a *Agent, o *Object, k value.Key, receiver value.Value) value.Value {
	ta := As[TypedArray](o)
	element, numeric := ta.at(k)
	if !numeric {
		return o.OrdinaryGet(a, k, receiver)
	}
	if element == nil {
		return value.Undefined()
	}
	return ta.elementType.Get(element)
}

func typedArraySet(a *Agent, o *Object, k value.Key, val, receiver value.Value) bool {
	ta := As[TypedArray](o)
	element, numeric := ta.at(k)
	if numeric && ObjectOf(receiver) == o {
		ta.setElementAtKey(a, k, val)
		return true
	}
	if numeric && element == nil {
		return true
	}
	return o.OrdinarySet(a, k, val, receiver)
}

func typedArrayDelete(a *Agent, o *Object, k value.Key) bool {
	if element, numeric := As[TypedArray](o).at(k); numeric {
		return element == nil
	}
	return o.OrdinaryDelete(a, k)
}

func typedArrayOwnPropertyKeys(a *Agent, o *Object) []value.Key {
	named := o.OrdinaryOwnPropertyKeys(a)
	length, _ := As[TypedArray](o).Length()
	keys := make([]value.Key, 0, length+len(named))
	for i := range length {
		a.Safepoint()
		keys = append(keys, value.KeyFromNumber(float64(i)))
	}
	return append(keys, named...)
}

// Elements returns the bytes of the elements, until the buffer is resized or detached. It reports false when
// IsTypedArrayOutOfBounds.
func (ta *TypedArray) Elements() ([]byte, bool) {
	return ta.viewedArrayBuffer.viewed(ta.byteOffset, ta.arrayLength, ta.elementType.shift())
}

// Length is TypedArrayLength. It is 0 and false when IsTypedArrayOutOfBounds.
func (ta *TypedArray) Length() (int, bool) {
	elements, ok := ta.Elements()
	return len(elements) >> ta.elementType.shift(), ok
}

// HasAutoLength reports whether the length follows that of the buffer.
func (ta *TypedArray) HasAutoLength() bool { return ta.arrayLength == AutoLength }

// ViewedArrayBuffer returns [[ViewedArrayBuffer]].
func (ta *TypedArray) ViewedArrayBuffer() *ArrayBuffer { return ta.viewedArrayBuffer }

// ElementType is TypedArrayElementType.
func (ta *TypedArray) ElementType() ElementType { return ta.elementType }

// ByteOffset returns [[ByteOffset]].
func (ta *TypedArray) ByteOffset() int { return ta.byteOffset }

// Element is TypedArrayGetElement for an index that is not negative.
func (ta *TypedArray) Element(i int) value.Value {
	element := ta.from(i)
	if element == nil {
		return value.Undefined()
	}
	return ta.elementType.Get(element)
}

// SetElement is TypedArraySetElement for an index that is not negative.
func (ta *TypedArray) SetElement(a *Agent, i int, v value.Value) {
	converted := ta.elementType.Convert(a, v)
	if element := ta.from(i); element != nil { // The conversion may have resized the buffer.
		ta.elementType.Set(element, converted)
	}
}

// at returns the bytes from the element k on, which are nil when k is no valid integer index. It reports false for a
// key that is not numeric.
func (ta *TypedArray) at(k value.Key) ([]byte, bool) {
	if k.IsIndex() {
		return ta.from(int(k.Index())), true
	}
	index, numeric := k.Atom().CanonicalNumericIndexString()
	if !numeric {
		return nil, false
	}
	if !(index >= 0 && index <= value.MaxSafeInteger) || index != math.Trunc(index) || math.Signbit(index) {
		return nil, true
	}
	return ta.from(int(index)), true
}

// from returns the bytes from the element i on, and nil when i is no valid integer index.
func (ta *TypedArray) from(i int) []byte {
	elements, _ := ta.Elements()
	if start := i << ta.elementType.shift(); start < len(elements) {
		return elements[start:]
	}
	return nil
}

// setElementAtKey is TypedArraySetElement for a numeric key.
func (ta *TypedArray) setElementAtKey(a *Agent, k value.Key, v value.Value) {
	converted := ta.elementType.Convert(a, v)
	if element, _ := ta.at(k); element != nil { // The conversion may have resized the buffer.
		ta.elementType.Set(element, converted)
	}
}

// HasViewedArrayBuffer reports whether v is an object with a [[ViewedArrayBuffer]] internal slot.
func HasViewedArrayBuffer(v value.Value) bool {
	obj := ObjectOf(v)
	return obj != nil && (obj.shape.kind == typedArrayKind || obj.shape.kind == dataViewKind)
}
