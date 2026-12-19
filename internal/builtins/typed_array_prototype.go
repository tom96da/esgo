// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"math"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Properties of the %TypedArray% Prototype Object (23.2.3).

func (ta typedArray) at(c *es.Agent, args []value.Value) value.Value {
	length := float64(ta.validate(c))
	k := es.ToAbsoluteIndex(c, es.Argument(args, 0), length)
	if k < 0 || k >= length {
		return value.Undefined()
	}
	return ta.Element(int(k))
}

func (ta typedArray) buffer(*es.Agent) value.Value { return ta.Buffer().Value() }

func (ta typedArray) byteLength(*es.Agent) value.Value {
	elements, _ := ta.Elements()
	return value.Number(float64(len(elements)))
}

func (ta typedArray) byteOffset(*es.Agent) value.Value {
	if _, ok := ta.Elements(); !ok {
		return value.Number(0)
	}
	return value.Number(float64(ta.ByteOffset()))
}

func (ta typedArray) copyWithin(c *es.Agent, args []value.Value) value.Value {
	length := ta.validate(c)
	target := toClampedInt(c, es.Argument(args, 0), length)
	start, end := toClampedRange(c, es.Argument(args, 1), es.Argument(args, 2), length)
	count := min(end-start, length-target)
	if count <= 0 {
		return ta.Value()
	}
	length = ta.validate(c) // The conversions may have resized the buffer.
	count = min(count, length-start, length-target)
	if count > 0 {
		elements, _ := ta.Elements()
		size := ta.ElementType().Size()
		copy(elements[target*size:], elements[start*size:(start+count)*size])
	}
	return ta.Value()
}

// toClampedInt is ToClampedIndex for a length in memory.
func toClampedInt(c *es.Agent, v value.Value, length int) int {
	return int(es.ToClampedIndex(c, v, float64(length)))
}

// toClampedRange returns the start and the end of a range, which is the length when end is undefined.
func toClampedRange(c *es.Agent, start, end value.Value, length int) (int, int) {
	return toClampedInt(c, start, length), int(toClampedEnd(c, end, float64(length)))
}

func (ta typedArray) entries(c *es.Agent, _ []value.Value) value.Value {
	ta.validate(c)
	return createArrayIterator(c, &ta.Object, iterateEntries)
}

func (ta typedArray) every(c *es.Agent, args []value.Value) value.Value {
	return value.Bool(!ta.anyElement(c, args, false, "every"))
}

// anyElement reports whether the callback gives result for an element. It is called until then.
func (ta typedArray) anyElement(c *es.Agent, args []value.Value, result bool, name string) bool {
	length := ta.validate(c)
	callback := ta.callback(c, args, name)
	for k := range length {
		c.Safepoint()
		if es.ToBoolean(ta.callWith(c, callback, es.Argument(args, 1), k, ta.Element(k))) == result {
			return true
		}
	}
	return false
}

// callback returns the first argument of the method name, and throws TypeError when it is not callable.
func (typedArray) callback(c *es.Agent, args []value.Value, name string) value.Value {
	return callable(c, es.Argument(args, 0), "the callback of TypedArray.prototype."+name).Value()
}

// callWith calls the callback of a method with the element v of index k.
func (ta typedArray) callWith(c *es.Agent, callback, thisArg value.Value, k int, v value.Value) value.Value {
	return es.Call(c, callback, thisArg, v, value.Number(float64(k)), ta.Value())
}

func (ta typedArray) fill(c *es.Agent, args []value.Value) value.Value {
	length := ta.validate(c)
	t := ta.ElementType()
	v := t.Convert(c, es.Argument(args, 0))
	start, end := toClampedRange(c, es.Argument(args, 1), es.Argument(args, 2), length)
	end = min(end, ta.validate(c))
	if start >= end {
		return ta.Value()
	}
	elements, _ := ta.Elements()
	filled := elements[start*t.Size() : end*t.Size()]
	t.Set(filled, v)
	for done := t.Size(); done < len(filled); done *= 2 { // Avoids storing the elements one by one.
		c.Safepoint()
		copy(filled[done:], filled[:done])
	}
	return ta.Value()
}

func (ta typedArray) filter(c *es.Agent, args []value.Value) value.Value {
	length := ta.validate(c)
	callback := ta.callback(c, args, "filter")
	var kept []value.Value
	for k := range length {
		c.Safepoint()
		if v := ta.Element(k); es.ToBoolean(ta.callWith(c, callback, es.Argument(args, 1), k, v)) {
			kept = append(kept, v)
		}
	}
	result := ta.speciesCreate(c, value.Number(float64(len(kept))))
	for n, v := range kept {
		c.Safepoint()
		result.SetElement(c, n, v)
	}
	return result.Value()
}

func (ta typedArray) find(c *es.Agent, args []value.Value) value.Value {
	_, v := ta.findViaPredicate(c, args, ascending, "find")
	return v
}

func (ta typedArray) findIndex(c *es.Agent, args []value.Value) value.Value {
	k, _ := ta.findViaPredicate(c, args, ascending, "findIndex")
	return k
}

func (ta typedArray) findLast(c *es.Agent, args []value.Value) value.Value {
	_, v := ta.findViaPredicate(c, args, descending, "findLast")
	return v
}

func (ta typedArray) findLastIndex(c *es.Agent, args []value.Value) value.Value {
	k, _ := ta.findViaPredicate(c, args, descending, "findLastIndex")
	return k
}

// generic returns the TypedArray as the object of a method that works on every object.
func (ta typedArray) generic() arrayPrototype { return arrayPrototype{&ta.Object} }

func (ta typedArray) findViaPredicate(c *es.Agent, args []value.Value, direction float64,
	name string,
) (value.Value, value.Value) {
	length := float64(ta.validate(c))
	return ta.generic().findViaPredicate(c, args, length, direction, "TypedArray.prototype."+name)
}

func (ta typedArray) forEach(c *es.Agent, args []value.Value) value.Value {
	length := ta.validate(c)
	callback := ta.callback(c, args, "forEach")
	for k := range length {
		c.Safepoint()
		ta.callWith(c, callback, es.Argument(args, 1), k, ta.Element(k))
	}
	return value.Undefined()
}

func (ta typedArray) includes(c *es.Agent, args []value.Value) value.Value {
	length := ta.validate(c)
	if length == 0 {
		return value.False()
	}
	searchElement := es.Argument(args, 0)
	k := toClampedInt(c, es.Argument(args, 1), length)
	current, _ := ta.Length()
	if searchElement.IsUndefined() {
		return value.Bool(max(k, current) < length) // The conversion may have shortened it, and then an element is undefined.
	}
	return value.Bool(ta.findElement(c, searchElement, k, min(length, current), ascending, value.SameValueZero) >= 0)
}

func (ta typedArray) indexOf(c *es.Agent, args []value.Value) value.Value {
	length := ta.validate(c)
	if length == 0 {
		return value.Number(-1)
	}
	k := toClampedInt(c, es.Argument(args, 1), length)
	current, _ := ta.Length() // The conversion may have shortened it, and an absent element equals nothing.
	index := ta.findElement(c, es.Argument(args, 0), k, min(length, current), ascending, value.IsStrictlyEqual)
	return value.Number(float64(index))
}

// findElement returns the first index from k on in direction, below length, whose element is equal to val, and -1
// when there is none.
func (ta typedArray) findElement(c *es.Agent, val value.Value, k, length, direction int,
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
		c.Safepoint()
		if element := elements[k*size:]; sameBits && t.Bits(element) == bits || !sameBits && equal(val, t.Get(element)) {
			return k
		}
	}
	return -1
}

const maxElementSize = 8

func (ta typedArray) join(c *es.Agent, args []value.Value) value.Value {
	length := float64(ta.validate(c))
	sep := value.FromUnit(',')
	if s := es.Argument(args, 0); !s.IsUndefined() {
		sep = es.ToString(c, s)
	}
	return ta.generic().joinIndexedProperties(c, length, sep, nil)
}

func (ta typedArray) keys(c *es.Agent, _ []value.Value) value.Value {
	ta.validate(c)
	return createArrayIterator(c, &ta.Object, iterateKeys)
}

func (ta typedArray) lastIndexOf(c *es.Agent, args []value.Value) value.Value {
	length := ta.validate(c)
	if length == 0 {
		return value.Number(-1)
	}
	k := length - 1
	if len(args) > 1 {
		k = int(max(min(es.ToAbsoluteIndex(c, args[1], float64(length)), float64(k)), -1))
	}
	current, _ := ta.Length() // The conversion may have shortened it, and an absent element equals nothing.
	index := ta.findElement(c, es.Argument(args, 0), min(k, current-1), length, descending, value.IsStrictlyEqual)
	return value.Number(float64(index))
}

func (ta typedArray) length(*es.Agent) value.Value {
	length, _ := ta.Length()
	return value.Number(float64(length))
}

// mapElements is the map method.
func (ta typedArray) mapElements(c *es.Agent, args []value.Value) value.Value {
	length := ta.validate(c)
	callback := ta.callback(c, args, "map")
	result := ta.speciesCreate(c, value.Number(float64(length)))
	for k := range length {
		c.Safepoint()
		result.SetElement(c, k, ta.callWith(c, callback, es.Argument(args, 1), k, ta.Element(k)))
	}
	return result.Value()
}

func (ta typedArray) reduce(c *es.Agent, args []value.Value) value.Value {
	return ta.reduceElements(c, args, ascending, "reduce")
}

func (ta typedArray) reduceRight(c *es.Agent, args []value.Value) value.Value {
	return ta.reduceElements(c, args, descending, "reduceRight")
}

// reduceElements is the method called name, which reduces the elements in direction.
func (ta typedArray) reduceElements(c *es.Agent, args []value.Value, direction int, name string) value.Value {
	length := ta.validate(c)
	callback := ta.callback(c, args, name)
	k := int(firstIndex(float64(length), float64(direction)))
	accumulator := es.Argument(args, 1)
	if len(args) <= 1 {
		if length == 0 {
			c.ThrowTypeError("a TypedArray without elements cannot be reduced without an initial value")
		}
		accumulator = ta.Element(k)
		k += direction
	}
	for ; k >= 0 && k < length; k += direction {
		c.Safepoint()
		index := value.Number(float64(k))
		accumulator = es.Call(c, callback, value.Undefined(), accumulator, ta.Element(k), index, ta.Value())
	}
	return accumulator
}

func (ta typedArray) reverse(c *es.Agent, _ []value.Value) value.Value {
	ta.validate(c)
	elements, _ := ta.Elements()
	reverseElements(c, ta.ElementType(), elements, elements)
	return ta.Value()
}

// reverseElements stores the elements of source in target in the opposite order. The two are the same or do not
// overlap.
func reverseElements(c *es.Agent, t es.ElementType, target, source []byte) {
	size := t.Size()
	for lower, upper := 0, len(source)-size; lower <= upper; lower, upper = lower+size, upper-size {
		c.Safepoint()
		lowerBits, upperBits := t.Bits(source[lower:]), t.Bits(source[upper:])
		t.PutBits(target[lower:], upperBits)
		t.PutBits(target[upper:], lowerBits)
	}
}

func (ta typedArray) set(c *es.Agent, args []value.Value) value.Value {
	offset := es.ToIntegerOrInfinity(c, es.Argument(args, 1))
	if offset < 0 {
		c.ThrowRangeError("the offset must not be negative")
	}
	if source, ok := es.AsTypedArray(c, es.Argument(args, 0)); ok {
		ta.setFromTypedArray(c, offset, typedArray{source})
	} else {
		ta.setFromArrayLike(c, offset, es.Argument(args, 0))
	}
	return value.Undefined()
}

// setFromArrayLike is SetTypedArrayFromArrayLike.
func (ta typedArray) setFromArrayLike(c *es.Agent, offset float64, source value.Value) {
	length := ta.validate(c)
	arrayLike := es.ToObject(c, source)
	elements := sourceElements{arrayLike: arrayLike, length: es.LengthOfArrayLike(c, arrayLike)}
	requireRoom(c, offset, elements.length, length)
	for k := 0; float64(k) < elements.length; k++ {
		c.Safepoint()
		ta.SetElement(c, int(offset)+k, elements.get(c, k))
	}
}

// requireRoom throws RangeError when count elements from offset on do not fit in length elements.
func requireRoom(c *es.Agent, offset, count float64, length int) {
	if offset+count > float64(length) {
		c.ThrowRangeError("the source does not fit in the TypedArray at the offset")
	}
}

// setFromTypedArray is SetTypedArrayFromTypedArray.
func (ta typedArray) setFromTypedArray(c *es.Agent, offset float64, source typedArray) {
	length := ta.validate(c)
	requireRoom(c, offset, float64(source.validate(c)), length)
	t, sourceType := ta.ElementType(), source.ElementType()
	requireSameContent(c, t, sourceType)
	target, _ := ta.Elements()
	elements, _ := source.Elements()
	if source.Buffer() == ta.Buffer() && sourceType != t {
		clone := es.CreateByteDataBlock(c, float64(len(elements)))
		copy(clone, elements)
		elements = clone // Keeps elements that are still to be read from being overwritten.
	}
	copyElements(c, t, target[int(offset)*t.Size():], sourceType, elements)
}

func (ta typedArray) slice(c *es.Agent, args []value.Value) value.Value {
	start, end := toClampedRange(c, es.Argument(args, 0), es.Argument(args, 1), ta.validate(c))
	result := ta.speciesCreate(c, value.Number(float64(max(end-start, 0))))
	if start >= end {
		return result.Value()
	}
	end = min(end, ta.validate(c)) // The calls of the program may have shortened it.
	start = min(start, end)
	t, resultType := ta.ElementType(), result.ElementType()
	source, _ := ta.Elements()
	source = source[start*t.Size() : end*t.Size()]
	target, _ := result.Elements()
	if result.Buffer() != ta.Buffer() {
		copyElements(c, resultType, target, t, source)
		return result.Value()
	}
	size, resultSize := t.Size(), resultType.Size()
	if resultType == t {
		t, resultType, size, resultSize = es.Uint8, es.Uint8, 1, 1
	}
	for len(source) > 0 { // What is written to the shared bytes may be read again, which a copy would not do.
		c.Safepoint()
		resultType.Set(target, t.Get(source))
		target, source = target[resultSize:], source[size:]
	}
	return result.Value()
}

func (ta typedArray) some(c *es.Agent, args []value.Value) value.Value {
	return value.Bool(ta.anyElement(c, args, true, "some"))
}

func (ta typedArray) sort(c *es.Agent, args []value.Value) value.Value {
	comparator := ta.comparator(c, args, "sort")
	ta.validate(c)
	ta.sortInto(c, ta, comparator)
	return ta.Value()
}

// comparator returns the first argument of the method name, and throws TypeError when it is neither undefined nor
// callable.
func (typedArray) comparator(c *es.Agent, args []value.Value, name string) value.Value {
	comparator := es.Argument(args, 0)
	if !comparator.IsUndefined() {
		callable(c, comparator, "the comparison function of TypedArray.prototype."+name)
	}
	return comparator
}

// sortInto stores the elements in target in the order of SortIndexedProperties with CompareTypedArrayElements. The
// target has the same type and length.
func (ta typedArray) sortInto(c *es.Agent, target typedArray, comparator value.Value) {
	t := ta.ElementType()
	source, _ := ta.Elements()
	if comparator.IsUndefined() {
		sorted, _ := target.Elements()
		copy(sorted, source)
		t.Sort(c, sorted)
		return
	}
	length := float64(len(source) / t.Size())
	for j, v := range ta.generic().sortIndexedProperties(c, length, comparator, throughHoles) {
		c.Safepoint()
		target.SetElement(c, j, v)
	}
}

func (ta typedArray) subarray(c *es.Agent, args []value.Value) value.Value {
	length, _ := ta.Length()
	start, end := es.Argument(args, 0), es.Argument(args, 1)
	first := toClampedInt(c, start, length)
	byteOffset := value.Number(float64(ta.ByteOffset() + first*ta.ElementType().Size()))
	if ta.HasAutoLength() && end.IsUndefined() {
		return ta.speciesCreate(c, ta.Buffer().Value(), byteOffset).Value()
	}
	newLength := max(int(toClampedEnd(c, end, float64(length)))-first, 0)
	return ta.speciesCreate(c, ta.Buffer().Value(), byteOffset, value.Number(float64(newLength))).Value()
}

func (ta typedArray) toLocaleString(c *es.Agent, _ []value.Value) value.Value {
	length := float64(ta.validate(c))
	return ta.generic().joinIndexedProperties(c, length, value.FromUnit(','), toLocaleStringOf)
}

func (ta typedArray) toReversed(c *es.Agent, _ []value.Value) value.Value {
	result := ta.createSameType(c, ta.validate(c))
	source, _ := ta.Elements()
	target, _ := result.Elements()
	reverseElements(c, ta.ElementType(), target, source)
	return result.Value()
}

func (ta typedArray) toSorted(c *es.Agent, args []value.Value) value.Value {
	comparator := ta.comparator(c, args, "toSorted")
	result := ta.createSameType(c, ta.validate(c))
	ta.sortInto(c, result, comparator)
	return result.Value()
}

func (ta typedArray) values(c *es.Agent, _ []value.Value) value.Value {
	ta.validate(c)
	return createArrayIterator(c, &ta.Object, iterateValues)
}

func (ta typedArray) with(c *es.Agent, args []value.Value) value.Value {
	length := ta.validate(c)
	index := es.ToAbsoluteIndex(c, es.Argument(args, 0), float64(length))
	numericValue := ta.ElementType().Convert(c, es.Argument(args, 1))
	if current, _ := ta.Length(); index < 0 || index >= float64(current) {
		c.ThrowRangeError("the index of TypedArray.prototype.with is outside the TypedArray")
	}
	result := ta.createSameType(c, length)
	source, _ := ta.Elements()
	target, _ := result.Elements()
	copy(target, source)                                              // Avoids a Value for each element.
	for k := len(source) / ta.ElementType().Size(); k < length; k++ { // The conversions may have shortened the source.
		c.Safepoint()
		result.SetElement(c, k, value.Undefined()) // Throws for BigInts.
	}
	result.SetElement(c, int(index), numericValue)
	return result.Value()
}

// typedArrayName is the getter of %TypedArray.prototype%[%Symbol.toStringTag%].
func (v anyValue) typedArrayName(c *es.Agent) value.Value {
	ta, ok := es.AsTypedArray(c, v.Value)
	if !ok {
		return value.Undefined()
	}
	return goValue(typedArrayConstructors[ta.ElementType()].name)
}
