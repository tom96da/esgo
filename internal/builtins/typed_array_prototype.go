// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"math"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Properties of the %TypedArray% Prototype Object (23.2.3).

func (ta typedArrayPrototype) at(a *es.Agent, args []value.Value) value.Value {
	length := float64(ta.validateTypedArrayBounds(a))
	k := es.ToAbsoluteIndex(a, es.Argument(args, 0), length)
	if k < 0 || k >= length {
		return value.Undefined()
	}
	return ta.Element(int(k))
}

func (ta typedArrayPrototype) buffer(*es.Agent) value.Value { return ta.ViewedArrayBuffer().Value() }

func (ta typedArrayPrototype) byteLength(*es.Agent) value.Value {
	elements, _ := ta.Elements()
	return value.Number(float64(len(elements)))
}

func (ta typedArrayPrototype) byteOffset(*es.Agent) value.Value {
	if _, ok := ta.Elements(); !ok {
		return value.Number(0)
	}
	return value.Number(float64(ta.ByteOffset()))
}

func (ta typedArrayPrototype) copyWithin(a *es.Agent, args []value.Value) value.Value {
	length := ta.validateTypedArrayBounds(a)
	target := toClampedInt(a, es.Argument(args, 0), length)
	start, end := toClampedRange(a, es.Argument(args, 1), es.Argument(args, 2), length)
	count := min(end-start, length-target)
	if count <= 0 {
		return ta.Value()
	}
	length = ta.validateTypedArrayBounds(a) // The conversions may have resized the buffer.
	count = min(count, length-start, length-target)
	if count > 0 {
		elements, _ := ta.Elements()
		size := ta.ElementType().Size()
		copy(elements[target*size:], elements[start*size:(start+count)*size])
	}
	return ta.Value()
}

// toClampedInt is ToClampedIndex for a length in memory.
func toClampedInt(a *es.Agent, v value.Value, length int) int {
	return int(es.ToClampedIndex(a, v, float64(length)))
}

// toClampedRange returns the start and the end of a range, which is the length when end is undefined.
func toClampedRange(a *es.Agent, start, end value.Value, length int) (int, int) {
	return toClampedInt(a, start, length), int(toClampedEnd(a, end, float64(length)))
}

func (ta typedArrayPrototype) entries(a *es.Agent, _ []value.Value) value.Value {
	ta.validateTypedArrayBounds(a)
	return createArrayIterator(a, &ta.Object, iterateEntries)
}

func (ta typedArrayPrototype) every(a *es.Agent, args []value.Value) value.Value {
	return value.Bool(!ta.anyElement(a, args, false, "the callback of %TypedArray%.prototype.every"))
}

// anyElement reports whether the callback gives result for an element. It is called until then.
func (ta typedArrayPrototype) anyElement(a *es.Agent, args []value.Value, result bool, role string) bool {
	length := ta.validateTypedArrayBounds(a)
	callback := ta.callback(a, args, role)
	for k := range length {
		a.Safepoint()
		if es.ToBoolean(ta.callWith(a, callback, es.Argument(args, 1), k, ta.Element(k))) == result {
			return true
		}
	}
	return false
}

// callback returns the first argument of the method name, and throws TypeError when it is not callable.
func (typedArrayPrototype) callback(a *es.Agent, args []value.Value, role string) value.Value {
	return callable(a, es.Argument(args, 0), role).Value()
}

// callWith calls the callback of a method with the element v of index k.
func (ta typedArrayPrototype) callWith(a *es.Agent, callback, thisArg value.Value, k int, v value.Value) value.Value {
	return es.Call(a, callback, thisArg, v, value.Number(float64(k)), ta.Value())
}

func (ta typedArrayPrototype) fill(a *es.Agent, args []value.Value) value.Value {
	length := ta.validateTypedArrayBounds(a)
	t := ta.ElementType()
	v := t.Convert(a, es.Argument(args, 0))
	start, end := toClampedRange(a, es.Argument(args, 1), es.Argument(args, 2), length)
	end = min(end, ta.validateTypedArrayBounds(a))
	if start >= end {
		return ta.Value()
	}
	elements, _ := ta.Elements()
	filled := elements[start*t.Size() : end*t.Size()]
	t.Set(filled, v)
	for done := t.Size(); done < len(filled); done *= 2 { // Avoids storing the elements one by one.
		a.Safepoint()
		copy(filled[done:], filled[:done])
	}
	return ta.Value()
}

func (ta typedArrayPrototype) filter(a *es.Agent, args []value.Value) value.Value {
	length := ta.validateTypedArrayBounds(a)
	callback := ta.callback(a, args, "the callback of %TypedArray%.prototype.filter")
	var kept []value.Value
	for k := range length {
		a.Safepoint()
		if v := ta.Element(k); es.ToBoolean(ta.callWith(a, callback, es.Argument(args, 1), k, v)) {
			kept = append(kept, v)
		}
	}
	result := ta.typedArraySpeciesCreate(a, value.Number(float64(len(kept))))
	for n, v := range kept {
		a.Safepoint()
		result.SetElement(a, n, v)
	}
	return result.Value()
}

func (ta typedArrayPrototype) find(a *es.Agent, args []value.Value) value.Value {
	_, v := ta.findViaPredicate(a, args, ascending, "the predicate of %TypedArray%.prototype.find")
	return v
}

func (ta typedArrayPrototype) findIndex(a *es.Agent, args []value.Value) value.Value {
	k, _ := ta.findViaPredicate(a, args, ascending, "the predicate of %TypedArray%.prototype.findIndex")
	return k
}

func (ta typedArrayPrototype) findLast(a *es.Agent, args []value.Value) value.Value {
	_, v := ta.findViaPredicate(a, args, descending, "the predicate of %TypedArray%.prototype.findLast")
	return v
}

func (ta typedArrayPrototype) findLastIndex(a *es.Agent, args []value.Value) value.Value {
	k, _ := ta.findViaPredicate(a, args, descending, "the predicate of %TypedArray%.prototype.findLastIndex")
	return k
}

// generic returns the TypedArray as the object of a method that works on every object.
func (ta typedArrayPrototype) generic() arrayPrototype { return arrayPrototype{&ta.Object} }

func (ta typedArrayPrototype) findViaPredicate(a *es.Agent, args []value.Value, direction float64,
	role string,
) (value.Value, value.Value) {
	length := float64(ta.validateTypedArrayBounds(a))
	return ta.generic().findViaPredicate(a, args, length, direction, role)
}

func (ta typedArrayPrototype) forEach(a *es.Agent, args []value.Value) value.Value {
	length := ta.validateTypedArrayBounds(a)
	callback := ta.callback(a, args, "the callback of %TypedArray%.prototype.forEach")
	for k := range length {
		a.Safepoint()
		ta.callWith(a, callback, es.Argument(args, 1), k, ta.Element(k))
	}
	return value.Undefined()
}

func (ta typedArrayPrototype) includes(a *es.Agent, args []value.Value) value.Value {
	length := ta.validateTypedArrayBounds(a)
	if length == 0 {
		return value.False()
	}
	searchElement := es.Argument(args, 0)
	k := toClampedInt(a, es.Argument(args, 1), length)
	current, _ := ta.Length()
	if searchElement.IsUndefined() {
		return value.Bool(max(k, current) < length) // The conversion may have shortened it, and then an element is undefined.
	}
	return value.Bool(ta.findElement(a, searchElement, k, min(length, current), ascending, value.SameValueZero) >= 0)
}

func (ta typedArrayPrototype) indexOf(a *es.Agent, args []value.Value) value.Value {
	length := ta.validateTypedArrayBounds(a)
	if length == 0 {
		return value.Number(-1)
	}
	k := toClampedInt(a, es.Argument(args, 1), length)
	current, _ := ta.Length() // The conversion may have shortened it, and an absent element equals nothing.
	index := ta.findElement(a, es.Argument(args, 0), k, min(length, current), ascending, value.IsStrictlyEqual)
	return value.Number(float64(index))
}

// findElement returns the first index from k on in direction, below length, whose element is equal to val, and -1
// when there is none.
func (ta typedArrayPrototype) findElement(a *es.Agent, val value.Value, k, length, direction int,
	equal func(x, y value.Value) bool,
) int {
	t := ta.ElementType()
	if !val.IsNumber() && !val.IsBigInt() || val.IsBigInt() != t.IsBigInt() {
		return -1
	}
	var found [maxElementSize]byte
	t.Set(found[:], val)
	if !equal(val, t.Get(found[:])) {
		return -1 // No element can have the value.
	}
	// Avoids a Value for each element, which is an allocation for a BigInt. Zero and NaN are equal to other bits too.
	sameBits := !t.IsFloat() || val.Float() != 0 && !math.IsNaN(val.Float())
	elements, _ := ta.Elements()
	for bits, size := t.Bits(found[:]), t.Size(); k >= 0 && k < length; k += direction {
		a.Safepoint()
		if element := elements[k*size:]; sameBits && t.Bits(element) == bits || !sameBits && equal(val, t.Get(element)) {
			return k
		}
	}
	return -1
}

const maxElementSize = 8

func (ta typedArrayPrototype) join(a *es.Agent, args []value.Value) value.Value {
	length := float64(ta.validateTypedArrayBounds(a))
	sep := value.FromUnit(',')
	if s := es.Argument(args, 0); !s.IsUndefined() {
		sep = es.ToString(a, s)
	}
	return ta.generic().joinIndexedProperties(a, length, sep, nil)
}

func (ta typedArrayPrototype) keys(a *es.Agent, _ []value.Value) value.Value {
	ta.validateTypedArrayBounds(a)
	return createArrayIterator(a, &ta.Object, iterateKeys)
}

func (ta typedArrayPrototype) lastIndexOf(a *es.Agent, args []value.Value) value.Value {
	length := ta.validateTypedArrayBounds(a)
	if length == 0 {
		return value.Number(-1)
	}
	k := length - 1
	if len(args) > 1 {
		k = int(max(min(es.ToAbsoluteIndex(a, args[1], float64(length)), float64(k)), -1))
	}
	current, _ := ta.Length() // The conversion may have shortened it, and an absent element equals nothing.
	index := ta.findElement(a, es.Argument(args, 0), min(k, current-1), length, descending, value.IsStrictlyEqual)
	return value.Number(float64(index))
}

func (ta typedArrayPrototype) length(*es.Agent) value.Value {
	length, _ := ta.Length()
	return value.Number(float64(length))
}

// mapElements is the map method.
func (ta typedArrayPrototype) mapElements(a *es.Agent, args []value.Value) value.Value {
	length := ta.validateTypedArrayBounds(a)
	callback := ta.callback(a, args, "the callback of %TypedArray%.prototype.map")
	result := ta.typedArraySpeciesCreate(a, value.Number(float64(length)))
	for k := range length {
		a.Safepoint()
		result.SetElement(a, k, ta.callWith(a, callback, es.Argument(args, 1), k, ta.Element(k)))
	}
	return result.Value()
}

func (ta typedArrayPrototype) reduce(a *es.Agent, args []value.Value) value.Value {
	return ta.reduceElements(a, args, ascending, "the callback of %TypedArray%.prototype.reduce")
}

func (ta typedArrayPrototype) reduceRight(a *es.Agent, args []value.Value) value.Value {
	return ta.reduceElements(a, args, descending, "the callback of %TypedArray%.prototype.reduceRight")
}

// reduceElements is the method called name, which reduces the elements in direction.
func (ta typedArrayPrototype) reduceElements(a *es.Agent, args []value.Value, direction int, role string) value.Value {
	length := ta.validateTypedArrayBounds(a)
	callback := ta.callback(a, args, role)
	k := int(firstIndex(float64(length), float64(direction)))
	accumulator := es.Argument(args, 1)
	if len(args) <= 1 {
		if length == 0 {
			a.ThrowTypeError("a TypedArray without elements cannot be reduced without an initial value")
		}
		accumulator = ta.Element(k)
		k += direction
	}
	for ; k >= 0 && k < length; k += direction {
		a.Safepoint()
		index := value.Number(float64(k))
		accumulator = es.Call(a, callback, value.Undefined(), accumulator, ta.Element(k), index, ta.Value())
	}
	return accumulator
}

func (ta typedArrayPrototype) reverse(a *es.Agent, _ []value.Value) value.Value {
	ta.validateTypedArrayBounds(a)
	elements, _ := ta.Elements()
	reverseElements(a, ta.ElementType(), elements, elements)
	return ta.Value()
}

// reverseElements stores the elements of source in target in the opposite order. The two are the same or do not
// overlap.
func reverseElements(a *es.Agent, t es.ElementType, target, source []byte) {
	size := t.Size()
	for lower, upper := 0, len(source)-size; lower <= upper; lower, upper = lower+size, upper-size {
		a.Safepoint()
		lowerBits, upperBits := t.Bits(source[lower:]), t.Bits(source[upper:])
		t.PutBits(target[lower:], upperBits)
		t.PutBits(target[upper:], lowerBits)
	}
}

func (ta typedArrayPrototype) set(a *es.Agent, args []value.Value) value.Value {
	offset := es.ToIntegerOrInfinity(a, es.Argument(args, 1))
	if offset < 0 {
		a.ThrowRangeError("the offset of %TypedArray%.prototype.set must not be negative")
	}
	if source, ok := es.AsTypedArray(a, es.Argument(args, 0)); ok {
		ta.setTypedArrayFromTypedArray(a, offset, typedArrayPrototype{source})
	} else {
		ta.setTypedArrayFromArrayLike(a, offset, es.Argument(args, 0))
	}
	return value.Undefined()
}

func (ta typedArrayPrototype) setTypedArrayFromArrayLike(a *es.Agent, offset float64, source value.Value) {
	length := ta.validateTypedArrayBounds(a)
	arrayLike := es.ToObject(a, source, "the source of %TypedArray%.prototype.set")
	elements := sourceElements{arrayLike: arrayLike, length: es.LengthOfArrayLike(a, arrayLike)}
	requireRoom(a, offset, elements.length, length)
	for k := 0; float64(k) < elements.length; k++ {
		a.Safepoint()
		ta.SetElement(a, int(offset)+k, elements.get(a, k))
	}
}

// requireRoom throws RangeError when count elements from offset on do not fit in length elements.
func requireRoom(a *es.Agent, offset, count float64, length int) {
	if offset+count > float64(length) {
		a.ThrowRangeError("the source of %TypedArray%.prototype.set does not fit in the TypedArray at the offset")
	}
}

func (ta typedArrayPrototype) setTypedArrayFromTypedArray(a *es.Agent, offset float64, source typedArrayPrototype) {
	length := ta.validateTypedArrayBounds(a)
	requireRoom(a, offset, float64(source.validateTypedArrayBounds(a)), length)
	t, sourceType := ta.ElementType(), source.ElementType()
	requireSameContent(a, t, sourceType)
	target, _ := ta.Elements()
	elements, _ := source.Elements()
	if source.ViewedArrayBuffer() == ta.ViewedArrayBuffer() && sourceType != t {
		clone := es.CreateByteDataBlock(a, float64(len(elements)))
		copy(clone, elements)
		elements = clone // Keeps elements that are still to be read from being overwritten.
	}
	convertElements(a, t, target[int(offset)*t.Size():], sourceType, elements)
}

func (ta typedArrayPrototype) slice(a *es.Agent, args []value.Value) value.Value {
	start, end := toClampedRange(a, es.Argument(args, 0), es.Argument(args, 1), ta.validateTypedArrayBounds(a))
	result := ta.typedArraySpeciesCreate(a, value.Number(float64(max(end-start, 0))))
	if start >= end {
		return result.Value()
	}
	end = min(end, ta.validateTypedArrayBounds(a)) // The calls of the program may have shortened it.
	start = min(start, end)
	t, resultType := ta.ElementType(), result.ElementType()
	source, _ := ta.Elements()
	source = source[start*t.Size() : end*t.Size()]
	target, _ := result.Elements()
	if result.ViewedArrayBuffer() != ta.ViewedArrayBuffer() {
		convertElements(a, resultType, target, t, source)
		return result.Value()
	}
	size, resultSize := t.Size(), resultType.Size()
	if resultType == t {
		t, resultType, size, resultSize = es.Uint8, es.Uint8, 1, 1
	}
	for len(source) > 0 { // What is written to the shared bytes may be read again, which a copy would not do.
		a.Safepoint()
		resultType.Set(target, t.Get(source))
		target, source = target[resultSize:], source[size:]
	}
	return result.Value()
}

func (ta typedArrayPrototype) some(a *es.Agent, args []value.Value) value.Value {
	return value.Bool(ta.anyElement(a, args, true, "the callback of %TypedArray%.prototype.some"))
}

func (ta typedArrayPrototype) sort(a *es.Agent, args []value.Value) value.Value {
	comparator := ta.comparator(a, args, "the comparator of %TypedArray%.prototype.sort")
	ta.validateTypedArrayBounds(a)
	ta.sortInto(a, ta, comparator)
	return ta.Value()
}

// comparator returns the first argument of the method name, and throws TypeError when it is neither undefined nor
// callable.
func (typedArrayPrototype) comparator(a *es.Agent, args []value.Value, role string) value.Value {
	comparator := es.Argument(args, 0)
	if !comparator.IsUndefined() {
		callable(a, comparator, role)
	}
	return comparator
}

// sortInto stores the elements in target in the order of SortIndexedProperties with CompareTypedArrayElements. The
// target has the same type and length.
func (ta typedArrayPrototype) sortInto(a *es.Agent, target typedArrayPrototype, comparator value.Value) {
	t := ta.ElementType()
	source, _ := ta.Elements()
	if comparator.IsUndefined() {
		sorted, _ := target.Elements()
		copy(sorted, source)
		t.Sort(a, sorted)
		return
	}
	length := float64(len(source) / t.Size())
	for j, v := range ta.generic().sortIndexedProperties(a, length, comparator, throughHoles) {
		a.Safepoint()
		target.SetElement(a, j, v)
	}
}

func (ta typedArrayPrototype) subarray(a *es.Agent, args []value.Value) value.Value {
	length, _ := ta.Length()
	start, end := es.Argument(args, 0), es.Argument(args, 1)
	first := toClampedInt(a, start, length)
	byteOffset := value.Number(float64(ta.ByteOffset() + first*ta.ElementType().Size()))
	if ta.HasAutoLength() && end.IsUndefined() {
		return ta.typedArraySpeciesCreate(a, ta.ViewedArrayBuffer().Value(), byteOffset).Value()
	}
	newLength := max(int(toClampedEnd(a, end, float64(length)))-first, 0)
	buffer := ta.ViewedArrayBuffer().Value()
	return ta.typedArraySpeciesCreate(a, buffer, byteOffset, value.Number(float64(newLength))).Value()
}

func (ta typedArrayPrototype) toLocaleString(a *es.Agent, _ []value.Value) value.Value {
	length := float64(ta.validateTypedArrayBounds(a))
	return ta.generic().joinIndexedProperties(a, length, value.FromUnit(','), toLocaleStringOf)
}

func (ta typedArrayPrototype) toReversed(a *es.Agent, _ []value.Value) value.Value {
	result := ta.typedArrayCreateSameType(a, ta.validateTypedArrayBounds(a))
	source, _ := ta.Elements()
	target, _ := result.Elements()
	reverseElements(a, ta.ElementType(), target, source)
	return result.Value()
}

func (ta typedArrayPrototype) toSorted(a *es.Agent, args []value.Value) value.Value {
	comparator := ta.comparator(a, args, "the comparator of %TypedArray%.prototype.toSorted")
	result := ta.typedArrayCreateSameType(a, ta.validateTypedArrayBounds(a))
	ta.sortInto(a, result, comparator)
	return result.Value()
}

func (ta typedArrayPrototype) values(a *es.Agent, _ []value.Value) value.Value {
	ta.validateTypedArrayBounds(a)
	return createArrayIterator(a, &ta.Object, iterateValues)
}

func (ta typedArrayPrototype) with(a *es.Agent, args []value.Value) value.Value {
	length := ta.validateTypedArrayBounds(a)
	index := es.ToAbsoluteIndex(a, es.Argument(args, 0), float64(length))
	numericValue := ta.ElementType().Convert(a, es.Argument(args, 1))
	if current, _ := ta.Length(); index < 0 || index >= float64(current) {
		a.ThrowRangeError("the index of %TypedArray%.prototype.with is outside the TypedArray")
	}
	result := ta.typedArrayCreateSameType(a, length)
	source, _ := ta.Elements()
	target, _ := result.Elements()
	copy(target, source)                                              // Avoids a Value for each element.
	for k := len(source) / ta.ElementType().Size(); k < length; k++ { // The conversions may have shortened the source.
		a.Safepoint()
		result.SetElement(a, k, value.Undefined()) // Throws for BigInts.
	}
	result.SetElement(a, int(index), numericValue)
	return result.Value()
}

// typedArrayName is the getter of %TypedArray.prototype%[%Symbol.toStringTag%].
func (v anyValue) typedArrayName(a *es.Agent) value.Value {
	ta, ok := es.AsTypedArray(a, v.Value)
	if !ok {
		return value.Undefined()
	}
	return goValue(typedArrayConstructors[ta.ElementType()].name)
}
