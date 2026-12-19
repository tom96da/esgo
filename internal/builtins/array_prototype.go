// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

//revive:disable:file-length-limit // the methods of one object in the order of their section, to be checked against it

// Properties of the Array Prototype Object (23.1.3).

var keyToLocaleString = value.KeyFromGo("toLocaleString")

func (obj arrayPrototype) at(c *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	k := es.ToAbsoluteIndex(c, es.Argument(args, 0), length)
	if k < 0 || k >= length {
		return value.Undefined()
	}
	return obj.Get(c, value.KeyFromNumber(k), obj.Value())
}

func (obj arrayPrototype) concat(c *es.Agent, args []value.Value) value.Value {
	array := es.ArraySpeciesCreate(c, obj.Object, 0)
	n := float64(0)
	for _, item := range append([]value.Value{obj.Value()}, args...) {
		c.Safepoint()
		if !isConcatSpreadable(c, item) {
			if n >= value.MaxSafeInteger {
				throwTooManyElements(c)
			}
			es.CreateDataPropertyOrThrow(c, array, value.KeyFromNumber(n), item)
			n++
			continue
		}
		e := es.ObjectOf(item)
		length := es.LengthOfArrayLike(c, e)
		if n+length > value.MaxSafeInteger {
			throwTooManyElements(c)
		}
		for k := float64(0); k < length; k, n = k+1, n+1 {
			c.Safepoint()
			if pk := value.KeyFromNumber(k); e.HasProperty(c, pk) {
				es.CreateDataPropertyOrThrow(c, array, value.KeyFromNumber(n), e.Get(c, pk, item))
			}
		}
	}
	es.Set(c, array, keyLength, value.Number(n), true)
	return array.Value()
}

// isConcatSpreadable is IsConcatSpreadable.
func isConcatSpreadable(c *es.Agent, v value.Value) bool {
	obj := es.ObjectOf(v)
	if obj == nil {
		return false
	}
	if spreadable := obj.Get(c, keyIsConcatSpreadable, v); !spreadable.IsUndefined() {
		return es.ToBoolean(spreadable)
	}
	return es.IsArray(c, v)
}

func (obj arrayPrototype) copyWithin(c *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	target := es.ToClampedIndex(c, es.Argument(args, 0), length)
	start := es.ToClampedIndex(c, es.Argument(args, 1), length)
	final := toClampedEnd(c, es.Argument(args, 2), length)
	count, direction := min(final-start, length-target), float64(ascending)
	if start < target && target < start+count {
		direction = descending // Keeps an element from being overwritten before it is copied.
	}
	for k := firstIndex(count, direction); k >= 0 && k < count; k += direction {
		obj.moveElement(c, start+k, target+k)
	}
	return obj.Value()
}

// moveElement gives the index to the element of the index from, and deletes it when from has none.
func (obj arrayPrototype) moveElement(c *es.Agent, from, to float64) {
	c.Safepoint()
	fromKey, toKey := value.KeyFromNumber(from), value.KeyFromNumber(to)
	if obj.HasProperty(c, fromKey) {
		es.Set(c, obj.Object, toKey, obj.Get(c, fromKey, obj.Value()), true)
		return
	}
	es.DeletePropertyOrThrow(c, obj.Object, toKey)
}

func (obj arrayPrototype) entries(c *es.Agent, _ []value.Value) value.Value {
	return createArrayIterator(c, obj.Object, iterateEntries)
}

func (obj arrayPrototype) every(c *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	callback := callable(c, es.Argument(args, 0), "the callback of Array.prototype.every").Value()
	for k := float64(0); k < length; k++ {
		c.Safepoint()
		pk := value.KeyFromNumber(k)
		if !obj.HasProperty(c, pk) {
			continue
		}
		v := obj.Get(c, pk, obj.Value())
		if !es.ToBoolean(es.Call(c, callback, es.Argument(args, 1), v, value.Number(k), obj.Value())) {
			return value.False()
		}
	}
	return value.True()
}

func (obj arrayPrototype) fill(c *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	k := es.ToClampedIndex(c, es.Argument(args, 1), length)
	final := toClampedEnd(c, es.Argument(args, 2), length)
	for ; k < final; k++ {
		c.Safepoint()
		es.Set(c, obj.Object, value.KeyFromNumber(k), es.Argument(args, 0), true)
	}
	return obj.Value()
}

func (obj arrayPrototype) filter(c *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	callback := callable(c, es.Argument(args, 0), "the callback of Array.prototype.filter").Value()
	array := es.ArraySpeciesCreate(c, obj.Object, 0)
	selected := float64(0)
	for k := float64(0); k < length; k++ {
		c.Safepoint()
		pk := value.KeyFromNumber(k)
		if !obj.HasProperty(c, pk) {
			continue
		}
		v := obj.Get(c, pk, obj.Value())
		if es.ToBoolean(es.Call(c, callback, es.Argument(args, 1), v, value.Number(k), obj.Value())) {
			es.CreateDataPropertyOrThrow(c, array, value.KeyFromNumber(selected), v)
			selected++
		}
	}
	return array.Value()
}

func (obj arrayPrototype) find(c *es.Agent, args []value.Value) value.Value {
	_, v := obj.findViaPredicate(c, args, es.LengthOfArrayLike(c, obj.Object), ascending, "Array.prototype.find")
	return v
}

func (obj arrayPrototype) findIndex(c *es.Agent, args []value.Value) value.Value {
	k, _ := obj.findViaPredicate(c, args, es.LengthOfArrayLike(c, obj.Object), ascending, "Array.prototype.findIndex")
	return k
}

func (obj arrayPrototype) findLast(c *es.Agent, args []value.Value) value.Value {
	_, v := obj.findViaPredicate(c, args, es.LengthOfArrayLike(c, obj.Object), descending, "Array.prototype.findLast")
	return v
}

func (obj arrayPrototype) findLastIndex(c *es.Agent, args []value.Value) value.Value {
	k, _ := obj.findViaPredicate(c, args, es.LengthOfArrayLike(c, obj.Object), descending, "Array.prototype.findLastIndex")
	return k
}

// The directions in which a method goes through the elements, as what it adds to an index.
const (
	ascending  = 1
	descending = -1
)

// firstIndex returns where a method that goes through length elements in direction starts.
func firstIndex(length, direction float64) float64 {
	if direction == descending {
		return length - 1
	}
	return 0
}

// findViaPredicate is FindViaPredicate for the method name with args, which returns the index and the element.
func (obj arrayPrototype) findViaPredicate(c *es.Agent, args []value.Value, length, direction float64,
	name string,
) (value.Value, value.Value) {
	predicate := callable(c, es.Argument(args, 0), "the predicate of "+name).Value()
	for k := firstIndex(length, direction); k >= 0 && k < length; k += direction {
		c.Safepoint()
		index, v := value.Number(k), obj.Get(c, value.KeyFromNumber(k), obj.Value())
		if es.ToBoolean(es.Call(c, predicate, es.Argument(args, 1), v, index, obj.Value())) {
			return index, v
		}
	}
	return value.Number(-1), value.Undefined()
}

func (obj arrayPrototype) flat(c *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	depth := float64(1)
	if v := es.Argument(args, 0); !v.IsUndefined() {
		depth = max(es.ToIntegerOrInfinity(c, v), 0)
	}
	array := es.ArraySpeciesCreate(c, obj.Object, 0)
	flattenIntoArray(c, array, obj.Object, length, 0, depth, nil)
	return array.Value()
}

// flattenIntoArray is FlattenIntoArray, which passes each element of source with its index through mapped unless it is
// nil.
func flattenIntoArray(c *es.Agent, target, source *es.Object, length, targetIndex, depth float64,
	mapped func(v value.Value, k float64) value.Value,
) float64 {
	saved := c.Enter(c.Realm(), 1) // Lets an array that holds itself throw RangeError.
	for k := float64(0); k < length; k++ {
		c.Safepoint()
		pk := value.KeyFromNumber(k)
		if !source.HasProperty(c, pk) {
			continue
		}
		element := source.Get(c, pk, source.Value())
		if mapped != nil {
			element = mapped(element, k)
		}
		if depth > 0 && es.IsArray(c, element) {
			nested := es.ObjectOf(element)
			targetIndex = flattenIntoArray(c, target, nested, es.LengthOfArrayLike(c, nested), targetIndex, depth-1, nil)
			continue
		}
		if targetIndex >= value.MaxSafeInteger {
			throwTooManyElements(c)
		}
		es.CreateDataPropertyOrThrow(c, target, value.KeyFromNumber(targetIndex), element)
		targetIndex++
	}
	c.Leave(saved, 1)
	return targetIndex
}

func (obj arrayPrototype) flatMap(c *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	mapper := callable(c, es.Argument(args, 0), "the mapping function of Array.prototype.flatMap").Value()
	array := es.ArraySpeciesCreate(c, obj.Object, 0)
	flattenIntoArray(c, array, obj.Object, length, 0, 1, func(v value.Value, k float64) value.Value {
		return es.Call(c, mapper, es.Argument(args, 1), v, value.Number(k), obj.Value())
	})
	return array.Value()
}

func (obj arrayPrototype) forEach(c *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	callback := callable(c, es.Argument(args, 0), "the callback of Array.prototype.forEach").Value()
	for k := float64(0); k < length; k++ {
		c.Safepoint()
		if pk := value.KeyFromNumber(k); obj.HasProperty(c, pk) {
			es.Call(c, callback, es.Argument(args, 1), obj.Get(c, pk, obj.Value()), value.Number(k), obj.Value())
		}
	}
	return value.Undefined()
}

func (obj arrayPrototype) includes(c *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	if length == 0 {
		return value.False()
	}
	for k := es.ToClampedIndex(c, es.Argument(args, 1), length); k < length; k++ {
		c.Safepoint()
		if value.SameValueZero(es.Argument(args, 0), obj.Get(c, value.KeyFromNumber(k), obj.Value())) {
			return value.True()
		}
	}
	return value.False()
}

func (obj arrayPrototype) indexOf(c *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	if length == 0 {
		return value.Number(-1)
	}
	searchElement := es.Argument(args, 0)
	for k := es.ToClampedIndex(c, es.Argument(args, 1), length); k < length; k++ {
		c.Safepoint()
		pk := value.KeyFromNumber(k)
		if obj.HasProperty(c, pk) && value.IsStrictlyEqual(searchElement, obj.Get(c, pk, obj.Value())) {
			return value.Number(k)
		}
	}
	return value.Number(-1)
}

func (obj arrayPrototype) join(c *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	sep := value.FromUnit(',')
	if s := es.Argument(args, 0); !s.IsUndefined() {
		sep = es.ToString(c, s)
	}
	return obj.joinIndexedProperties(c, length, sep, nil)
}

// joinIndexedProperties is JoinIndexedProperties. Represent gives the value whose string stands for an element, and is
// nil for the element itself, which avoids a call for each.
func (obj arrayPrototype) joinIndexedProperties(c *es.Agent, length float64, sep value.String,
	represent func(c *es.Agent, v value.Value) value.Value,
) value.Value {
	var builder value.Builder
	for k := float64(0); k < length; k++ {
		c.Safepoint()
		if k > 0 {
			addString(c, &builder, sep)
		}
		if v := obj.Get(c, value.KeyFromNumber(k), obj.Value()); !v.IsNullish() {
			if represent != nil {
				v = represent(c, v)
			}
			addString(c, &builder, es.ToString(c, v))
		}
	}
	return buildString(c, &builder).Value()
}

func (obj arrayPrototype) keys(c *es.Agent, _ []value.Value) value.Value {
	return createArrayIterator(c, obj.Object, iterateKeys)
}

func (obj arrayPrototype) lastIndexOf(c *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	if length == 0 {
		return value.Number(-1)
	}
	k := length - 1
	if len(args) > 1 {
		k = min(es.ToAbsoluteIndex(c, args[1], length), length-1)
	}
	for ; k >= 0; k-- {
		c.Safepoint()
		pk := value.KeyFromNumber(k)
		if obj.HasProperty(c, pk) && value.IsStrictlyEqual(es.Argument(args, 0), obj.Get(c, pk, obj.Value())) {
			return value.Number(k)
		}
	}
	return value.Number(-1)
}

// mapElements is the map method.
func (obj arrayPrototype) mapElements(c *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	callback := callable(c, es.Argument(args, 0), "the callback of Array.prototype.map").Value()
	array := es.ArraySpeciesCreate(c, obj.Object, length)
	for k := float64(0); k < length; k++ {
		c.Safepoint()
		pk := value.KeyFromNumber(k)
		if obj.HasProperty(c, pk) {
			v := obj.Get(c, pk, obj.Value())
			mapped := es.Call(c, callback, es.Argument(args, 1), v, value.Number(k), obj.Value())
			es.CreateDataPropertyOrThrow(c, array, pk, mapped)
		}
	}
	return array.Value()
}

func (obj arrayPrototype) pop(c *es.Agent, _ []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	if length == 0 {
		es.Set(c, obj.Object, keyLength, value.Number(0), true)
		return value.Undefined()
	}
	last := value.KeyFromNumber(length - 1)
	element := obj.Get(c, last, obj.Value())
	es.DeletePropertyOrThrow(c, obj.Object, last)
	es.Set(c, obj.Object, keyLength, value.Number(length-1), true)
	return element
}

func (obj arrayPrototype) push(c *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	if length+float64(len(args)) > value.MaxSafeInteger {
		throwTooManyElements(c)
	}
	for _, v := range args {
		c.Safepoint()
		es.Set(c, obj.Object, value.KeyFromNumber(length), v, true)
		length++
	}
	es.Set(c, obj.Object, keyLength, value.Number(length), true)
	return value.Number(length)
}

func (obj arrayPrototype) reduce(c *es.Agent, args []value.Value) value.Value {
	return obj.reduceElements(c, args, ascending, "Array.prototype.reduce")
}

func (obj arrayPrototype) reduceRight(c *es.Agent, args []value.Value) value.Value {
	return obj.reduceElements(c, args, descending, "Array.prototype.reduceRight")
}

// reduceElements is the method called name, which reduces the elements in direction.
func (obj arrayPrototype) reduceElements(c *es.Agent, args []value.Value, direction float64, name string) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	callback := callable(c, es.Argument(args, 0), "the callback of "+name).Value()
	accumulator, found := es.Argument(args, 1), len(args) > 1
	for k := firstIndex(length, direction); k >= 0 && k < length; k += direction {
		c.Safepoint()
		pk := value.KeyFromNumber(k)
		if !obj.HasProperty(c, pk) {
			continue
		}
		v := obj.Get(c, pk, obj.Value())
		if !found {
			accumulator, found = v, true
			continue
		}
		accumulator = es.Call(c, callback, value.Undefined(), accumulator, v, value.Number(k), obj.Value())
	}
	if !found {
		c.ThrowTypeError("an array without elements cannot be reduced without an initial value")
	}
	return accumulator
}

func (obj arrayPrototype) reverse(c *es.Agent, _ []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	for lower, upper := float64(0), length-1; lower < upper; lower, upper = lower+1, upper-1 {
		c.Safepoint()
		lowerKey, upperKey := value.KeyFromNumber(lower), value.KeyFromNumber(upper)
		var lowerValue, upperValue value.Value
		lowerExists := obj.HasProperty(c, lowerKey)
		if lowerExists {
			lowerValue = obj.Get(c, lowerKey, obj.Value())
		}
		upperExists := obj.HasProperty(c, upperKey)
		if upperExists {
			upperValue = obj.Get(c, upperKey, obj.Value())
		}
		switch {
		case lowerExists && upperExists:
			es.Set(c, obj.Object, lowerKey, upperValue, true)
			es.Set(c, obj.Object, upperKey, lowerValue, true)
		case upperExists:
			es.Set(c, obj.Object, lowerKey, upperValue, true)
			es.DeletePropertyOrThrow(c, obj.Object, upperKey)
		case lowerExists:
			es.DeletePropertyOrThrow(c, obj.Object, lowerKey)
			es.Set(c, obj.Object, upperKey, lowerValue, true)
		}
	}
	return obj.Value()
}

func (obj arrayPrototype) shift(c *es.Agent, _ []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	if length == 0 {
		es.Set(c, obj.Object, keyLength, value.Number(0), true)
		return value.Undefined()
	}
	first := obj.Get(c, value.IndexKey(0), obj.Value())
	for k := float64(1); k < length; k++ {
		obj.moveElement(c, k, k-1)
	}
	es.DeletePropertyOrThrow(c, obj.Object, value.KeyFromNumber(length-1))
	es.Set(c, obj.Object, keyLength, value.Number(length-1), true)
	return first
}

func (obj arrayPrototype) slice(c *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	start := es.ToClampedIndex(c, es.Argument(args, 0), length)
	final := toClampedEnd(c, es.Argument(args, 1), length)
	count := max(final-start, 0)
	array := es.ArraySpeciesCreate(c, obj.Object, count)
	obj.copyElements(c, array, start, count)
	es.Set(c, array, keyLength, value.Number(count), true)
	return array.Value()
}

// copyElements gives target count elements from start on, without those that are missing.
func (obj arrayPrototype) copyElements(c *es.Agent, target *es.Object, start, count float64) {
	for k := float64(0); k < count; k++ {
		c.Safepoint()
		if pk := value.KeyFromNumber(start + k); obj.HasProperty(c, pk) {
			es.CreateDataPropertyOrThrow(c, target, value.KeyFromNumber(k), obj.Get(c, pk, obj.Value()))
		}
	}
}

func (obj arrayPrototype) some(c *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	callback := callable(c, es.Argument(args, 0), "the callback of Array.prototype.some").Value()
	for k := float64(0); k < length; k++ {
		c.Safepoint()
		pk := value.KeyFromNumber(k)
		if !obj.HasProperty(c, pk) {
			continue
		}
		v := obj.Get(c, pk, obj.Value())
		if es.ToBoolean(es.Call(c, callback, es.Argument(args, 1), v, value.Number(k), obj.Value())) {
			return value.True()
		}
	}
	return value.False()
}

func (obj arrayPrototype) sort(c *es.Agent, args []value.Value) value.Value {
	comparator := es.Argument(args, 0)
	if !comparator.IsUndefined() {
		callable(c, comparator, "the comparison function of Array.prototype.sort")
	}
	length := es.LengthOfArrayLike(c, obj.Object)
	items := obj.sortIndexedProperties(c, length, comparator, obj.HasProperty)
	for j, v := range items {
		c.Safepoint()
		es.Set(c, obj.Object, value.KeyFromNumber(float64(j)), v, true)
	}
	for j := float64(len(items)); j < length; j++ {
		c.Safepoint()
		es.DeletePropertyOrThrow(c, obj.Object, value.KeyFromNumber(j))
	}
	return obj.Value()
}

// sortIndexedProperties is SortIndexedProperties, which leaves out the elements for which read reports false.
func (obj arrayPrototype) sortIndexedProperties(c *es.Agent, length float64, comparator value.Value,
	read func(c *es.Agent, k value.Key) bool,
) []value.Value {
	items := obj.NewElementList(length)
	for k := float64(0); k < length; k++ {
		c.Safepoint()
		if pk := value.KeyFromNumber(k); read(c, pk) {
			items = append(items, obj.Get(c, pk, obj.Value()))
		}
	}
	sortStable(items, func(x, y value.Value) int {
		c.Safepoint()
		return compareArrayElements(c, x, y, comparator)
	})
	return items
}

// throughHoles reports true for each element, also for an absent one.
func throughHoles(*es.Agent, value.Key) bool { return true }

// compareArrayElements is CompareArrayElements, which sorts undefined last.
func compareArrayElements(c *es.Agent, x, y, comparator value.Value) int {
	switch {
	case x.IsUndefined() && y.IsUndefined():
		return 0
	case x.IsUndefined():
		return 1
	case y.IsUndefined():
		return -1
	case !comparator.IsUndefined():
		v := es.ToNumber(c, es.Call(c, comparator, value.Undefined(), x, y))
		switch {
		case v < 0:
			return -1
		case v > 0:
			return 1
		}
		return 0
	}
	return value.Compare(es.ToString(c, x), es.ToString(c, y))
}

func (obj arrayPrototype) splice(c *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	start, deleteCount := spliceRange(c, args, length)
	items := args[min(2, len(args)):]
	newLength := length + float64(len(items)) - deleteCount
	if newLength > value.MaxSafeInteger {
		throwTooManyElements(c)
	}
	deleted := es.ArraySpeciesCreate(c, obj.Object, deleteCount)
	obj.copyElements(c, deleted, start, deleteCount)
	es.Set(c, deleted, keyLength, value.Number(deleteCount), true)
	switch moved := newLength - length; {
	case moved < 0:
		for k := start + deleteCount; k < length; k++ {
			obj.moveElement(c, k, k+moved)
		}
		for k := length; k > newLength; k-- {
			c.Safepoint()
			es.DeletePropertyOrThrow(c, obj.Object, value.KeyFromNumber(k-1))
		}
	case moved > 0:
		for k := length; k > start+deleteCount; k-- {
			obj.moveElement(c, k-1, k-1+moved)
		}
	}
	for i, v := range items {
		c.Safepoint()
		es.Set(c, obj.Object, value.KeyFromNumber(start+float64(i)), v, true)
	}
	es.Set(c, obj.Object, keyLength, value.Number(newLength), true)
	return deleted.Value()
}

// spliceRange returns where splice and toSpliced with args start, and how many of the length elements they leave out.
func spliceRange(c *es.Agent, args []value.Value, length float64) (float64, float64) {
	start := es.ToClampedIndex(c, es.Argument(args, 0), length)
	switch len(args) {
	case 0:
		return start, 0
	case 1:
		return start, length - start
	}
	return start, clamp(es.ToIntegerOrInfinity(c, args[1]), length-start)
}

func (obj arrayPrototype) toLocaleString(c *es.Agent, _ []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	return obj.joinIndexedProperties(c, length, value.FromUnit(','), toLocaleStringOf)
}

func toLocaleStringOf(c *es.Agent, v value.Value) value.Value {
	return es.Invoke(c, v, keyToLocaleString)
}

func (obj arrayPrototype) toReversed(c *es.Agent, _ []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	array := es.ArrayCreate(c, length, nil)
	for k := float64(0); k < length; k++ {
		c.Safepoint()
		v := obj.Get(c, value.KeyFromNumber(length-k-1), obj.Value())
		es.CreateDataPropertyOrThrow(c, array, value.KeyFromNumber(k), v)
	}
	return array.Value()
}

func (obj arrayPrototype) toSorted(c *es.Agent, args []value.Value) value.Value {
	comparator := es.Argument(args, 0)
	if !comparator.IsUndefined() {
		callable(c, comparator, "the comparison function of Array.prototype.toSorted")
	}
	length := es.LengthOfArrayLike(c, obj.Object)
	es.ArrayCreate(c, length, nil) // Throws for a length that no array can have before an element is read.
	items := obj.sortIndexedProperties(c, length, comparator, throughHoles)
	return es.CreateArrayFromList(c, items).Value()
}

func (obj arrayPrototype) toSpliced(c *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	start, skipCount := spliceRange(c, args, length)
	items := args[min(2, len(args)):]
	newLength := length + float64(len(items)) - skipCount
	if newLength > value.MaxSafeInteger {
		throwTooManyElements(c)
	}
	array := es.ArrayCreate(c, newLength, nil)
	for k := float64(0); k < newLength; k++ {
		c.Safepoint()
		var element value.Value
		switch inserted := k - start; {
		case inserted < 0:
			element = obj.Get(c, value.KeyFromNumber(k), obj.Value())
		case inserted < float64(len(items)):
			element = items[int(inserted)]
		default:
			element = obj.Get(c, value.KeyFromNumber(k-float64(len(items))+skipCount), obj.Value())
		}
		es.CreateDataPropertyOrThrow(c, array, value.KeyFromNumber(k), element)
	}
	return array.Value()
}

func (obj arrayPrototype) toString(c *es.Agent, _ []value.Value) value.Value {
	join := obj.Get(c, keyJoin, obj.Value())
	if es.IsCallable(join) {
		return es.Call(c, join, obj.Value())
	}
	return objectPrototype{obj.Value()}.toString(c, nil)
}

func (obj arrayPrototype) unshift(c *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	newLength := length + float64(len(args))
	if len(args) > 0 {
		if newLength > value.MaxSafeInteger {
			throwTooManyElements(c)
		}
		for k := length; k > 0; k-- {
			obj.moveElement(c, k-1, k-1+float64(len(args)))
		}
		for j, v := range args {
			c.Safepoint()
			es.Set(c, obj.Object, value.IndexKey(uint32(j)), v, true)
		}
	}
	es.Set(c, obj.Object, keyLength, value.Number(newLength), true)
	return value.Number(newLength)
}

func (obj arrayPrototype) values(c *es.Agent, _ []value.Value) value.Value {
	return createArrayIterator(c, obj.Object, iterateValues)
}

func (obj arrayPrototype) with(c *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(c, obj.Object)
	index := es.ToAbsoluteIndex(c, es.Argument(args, 0), length)
	if index < 0 || index >= length {
		c.ThrowRangeError("the index of Array.prototype.with is outside the array")
	}
	array := es.ArrayCreate(c, length, nil)
	for k := float64(0); k < length; k++ {
		c.Safepoint()
		v := es.Argument(args, 1)
		if k != index {
			v = obj.Get(c, value.KeyFromNumber(k), obj.Value())
		}
		es.CreateDataPropertyOrThrow(c, array, value.KeyFromNumber(k), v)
	}
	return array.Value()
}
