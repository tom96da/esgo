// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

//revive:disable:file-length-limit // the methods of one object in the order of their section, to be checked against it

// Properties of the Array Prototype Object (23.1.3).

var (
	keyToLocaleString = value.KeyFromGo("toLocaleString")
	keyJoin           = value.KeyFromGo("join")
)

func (obj arrayPrototype) at(a *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	k := es.ToAbsoluteIndex(a, es.Argument(args, 0), length)
	if k < 0 || k >= length {
		return value.Undefined()
	}
	return obj.Get(a, value.KeyFromNumber(k), obj.Value())
}

func (obj arrayPrototype) concat(a *es.Agent, args []value.Value) value.Value {
	array := es.ArraySpeciesCreate(a, obj.Object, 0)
	n := float64(0)
	for _, item := range append([]value.Value{obj.Value()}, args...) {
		a.Safepoint()
		if !isConcatSpreadable(a, item) {
			if n >= value.MaxSafeInteger {
				throwTooManyElements(a)
			}
			es.CreateDataPropertyOrThrow(a, array, value.KeyFromNumber(n), item)
			n++
			continue
		}
		e := es.ObjectOf(item)
		length := es.LengthOfArrayLike(a, e)
		if n+length > value.MaxSafeInteger {
			throwTooManyElements(a)
		}
		for k := float64(0); k < length; k, n = k+1, n+1 {
			a.Safepoint()
			if pk := value.KeyFromNumber(k); e.HasProperty(a, pk) {
				es.CreateDataPropertyOrThrow(a, array, value.KeyFromNumber(n), e.Get(a, pk, item))
			}
		}
	}
	es.Set(a, array, keyLength, value.Number(n), true)
	return array.Value()
}

// isConcatSpreadable is IsConcatSpreadable.
func isConcatSpreadable(a *es.Agent, v value.Value) bool {
	obj := es.ObjectOf(v)
	if obj == nil {
		return false
	}
	if spreadable := obj.Get(a, keyIsConcatSpreadable, v); !spreadable.IsUndefined() {
		return es.ToBoolean(spreadable)
	}
	return es.IsArray(a, v)
}

func (obj arrayPrototype) copyWithin(a *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	target := es.ToClampedIndex(a, es.Argument(args, 0), length)
	start := es.ToClampedIndex(a, es.Argument(args, 1), length)
	final := toClampedEnd(a, es.Argument(args, 2), length)
	count, direction := min(final-start, length-target), float64(ascending)
	if start < target && target < start+count {
		direction = descending // Keeps an element from being overwritten before it is copied.
	}
	for k := firstIndex(count, direction); k >= 0 && k < count; k += direction {
		obj.moveElement(a, start+k, target+k)
	}
	return obj.Value()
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

// moveElement gives the index to the element of the index from, and deletes it when from has none.
func (obj arrayPrototype) moveElement(a *es.Agent, from, to float64) {
	a.Safepoint()
	fromKey, toKey := value.KeyFromNumber(from), value.KeyFromNumber(to)
	if obj.HasProperty(a, fromKey) {
		es.Set(a, obj.Object, toKey, obj.Get(a, fromKey, obj.Value()), true)
		return
	}
	es.DeletePropertyOrThrow(a, obj.Object, toKey)
}

func (obj arrayPrototype) entries(a *es.Agent, _ []value.Value) value.Value {
	return createArrayIterator(a, obj.Object, iterateEntries)
}

func (obj arrayPrototype) every(a *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	callback := callable(a, es.Argument(args, 0), "the callback of Array.prototype.every").Value()
	for k := float64(0); k < length; k++ {
		a.Safepoint()
		pk := value.KeyFromNumber(k)
		if !obj.HasProperty(a, pk) {
			continue
		}
		v := obj.Get(a, pk, obj.Value())
		if !es.ToBoolean(es.Call(a, callback, es.Argument(args, 1), v, value.Number(k), obj.Value())) {
			return value.False()
		}
	}
	return value.True()
}

func (obj arrayPrototype) fill(a *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	k := es.ToClampedIndex(a, es.Argument(args, 1), length)
	final := toClampedEnd(a, es.Argument(args, 2), length)
	for ; k < final; k++ {
		a.Safepoint()
		es.Set(a, obj.Object, value.KeyFromNumber(k), es.Argument(args, 0), true)
	}
	return obj.Value()
}

func (obj arrayPrototype) filter(a *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	callback := callable(a, es.Argument(args, 0), "the callback of Array.prototype.filter").Value()
	array := es.ArraySpeciesCreate(a, obj.Object, 0)
	selected := float64(0)
	for k := float64(0); k < length; k++ {
		a.Safepoint()
		pk := value.KeyFromNumber(k)
		if !obj.HasProperty(a, pk) {
			continue
		}
		v := obj.Get(a, pk, obj.Value())
		if es.ToBoolean(es.Call(a, callback, es.Argument(args, 1), v, value.Number(k), obj.Value())) {
			es.CreateDataPropertyOrThrow(a, array, value.KeyFromNumber(selected), v)
			selected++
		}
	}
	return array.Value()
}

func (obj arrayPrototype) find(a *es.Agent, args []value.Value) value.Value {
	_, v := obj.findViaPredicate(a, es.LengthOfArrayLike(a, obj.Object), ascending, args,
		"the predicate of Array.prototype.find")
	return v
}

func (obj arrayPrototype) findIndex(a *es.Agent, args []value.Value) value.Value {
	k, _ := obj.findViaPredicate(a, es.LengthOfArrayLike(a, obj.Object), ascending, args,
		"the predicate of Array.prototype.findIndex")
	return k
}

func (obj arrayPrototype) findLast(a *es.Agent, args []value.Value) value.Value {
	_, v := obj.findViaPredicate(a, es.LengthOfArrayLike(a, obj.Object), descending, args,
		"the predicate of Array.prototype.findLast")
	return v
}

func (obj arrayPrototype) findLastIndex(a *es.Agent, args []value.Value) value.Value {
	k, _ := obj.findViaPredicate(a, es.LengthOfArrayLike(a, obj.Object), descending, args,
		"the predicate of Array.prototype.findLastIndex")
	return k
}

// findViaPredicate returns the [[Index]] and the [[Value]] of the record of the specification.
func (obj arrayPrototype) findViaPredicate(a *es.Agent, length, direction float64, args []value.Value,
	role string,
) (value.Value, value.Value) {
	predicate := callable(a, es.Argument(args, 0), role).Value()
	for k := firstIndex(length, direction); k >= 0 && k < length; k += direction {
		a.Safepoint()
		index, v := value.Number(k), obj.Get(a, value.KeyFromNumber(k), obj.Value())
		if es.ToBoolean(es.Call(a, predicate, es.Argument(args, 1), v, index, obj.Value())) {
			return index, v
		}
	}
	return value.Number(-1), value.Undefined()
}

func (obj arrayPrototype) flat(a *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	depth := float64(1)
	if v := es.Argument(args, 0); !v.IsUndefined() {
		depth = max(es.ToIntegerOrInfinity(a, v), 0)
	}
	array := es.ArraySpeciesCreate(a, obj.Object, 0)
	flattenIntoArray(a, array, obj.Object, length, 0, depth, nil)
	return array.Value()
}

// flattenIntoArray is FlattenIntoArray, which passes each element of source with its index through mapped unless it is
// nil.
func flattenIntoArray(a *es.Agent, target, source *es.Object, length, targetIndex, depth float64,
	mapped func(v value.Value, k float64) value.Value,
) float64 {
	saved := a.Enter(a.Realm(), 1) // Lets an array that holds itself throw RangeError.
	for k := float64(0); k < length; k++ {
		a.Safepoint()
		pk := value.KeyFromNumber(k)
		if !source.HasProperty(a, pk) {
			continue
		}
		element := source.Get(a, pk, source.Value())
		if mapped != nil {
			element = mapped(element, k)
		}
		if depth > 0 && es.IsArray(a, element) {
			nested := es.ObjectOf(element)
			targetIndex = flattenIntoArray(a, target, nested, es.LengthOfArrayLike(a, nested), targetIndex, depth-1, nil)
			continue
		}
		if targetIndex >= value.MaxSafeInteger {
			throwTooManyElements(a)
		}
		es.CreateDataPropertyOrThrow(a, target, value.KeyFromNumber(targetIndex), element)
		targetIndex++
	}
	a.Leave(saved, 1)
	return targetIndex
}

func (obj arrayPrototype) flatMap(a *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	mapper := callable(a, es.Argument(args, 0), "the mapper func of Array.prototype.flatMap").Value()
	array := es.ArraySpeciesCreate(a, obj.Object, 0)
	flattenIntoArray(a, array, obj.Object, length, 0, 1, func(v value.Value, k float64) value.Value {
		return es.Call(a, mapper, es.Argument(args, 1), v, value.Number(k), obj.Value())
	})
	return array.Value()
}

func (obj arrayPrototype) forEach(a *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	callback := callable(a, es.Argument(args, 0), "the callback of Array.prototype.forEach").Value()
	for k := float64(0); k < length; k++ {
		a.Safepoint()
		if pk := value.KeyFromNumber(k); obj.HasProperty(a, pk) {
			es.Call(a, callback, es.Argument(args, 1), obj.Get(a, pk, obj.Value()), value.Number(k), obj.Value())
		}
	}
	return value.Undefined()
}

func (obj arrayPrototype) includes(a *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	if length == 0 {
		return value.False()
	}
	for k := es.ToClampedIndex(a, es.Argument(args, 1), length); k < length; k++ {
		a.Safepoint()
		if value.SameValueZero(es.Argument(args, 0), obj.Get(a, value.KeyFromNumber(k), obj.Value())) {
			return value.True()
		}
	}
	return value.False()
}

func (obj arrayPrototype) indexOf(a *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	if length == 0 {
		return value.Number(-1)
	}
	searchElement := es.Argument(args, 0)
	for k := es.ToClampedIndex(a, es.Argument(args, 1), length); k < length; k++ {
		a.Safepoint()
		pk := value.KeyFromNumber(k)
		if obj.HasProperty(a, pk) && value.IsStrictlyEqual(searchElement, obj.Get(a, pk, obj.Value())) {
			return value.Number(k)
		}
	}
	return value.Number(-1)
}

func (obj arrayPrototype) join(a *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	sep := value.FromUnit(',')
	if s := es.Argument(args, 0); !s.IsUndefined() {
		sep = es.ToString(a, s)
	}
	return obj.joinIndexedProperties(a, length, sep, nil)
}

// joinIndexedProperties is JoinIndexedProperties. Represent gives the value whose string stands for an element, and is
// nil for the element itself, which avoids a call for each.
func (obj arrayPrototype) joinIndexedProperties(a *es.Agent, length float64, sep value.String,
	represent func(a *es.Agent, v value.Value) value.Value,
) value.Value {
	var builder value.Builder
	for k := float64(0); k < length; k++ {
		a.Safepoint()
		if k > 0 {
			addString(a, &builder, sep)
		}
		if v := obj.Get(a, value.KeyFromNumber(k), obj.Value()); !v.IsNullish() {
			if represent != nil {
				v = represent(a, v)
			}
			addString(a, &builder, es.ToString(a, v))
		}
	}
	return buildString(a, &builder).Value()
}

func (obj arrayPrototype) keys(a *es.Agent, _ []value.Value) value.Value {
	return createArrayIterator(a, obj.Object, iterateKeys)
}

func (obj arrayPrototype) lastIndexOf(a *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	if length == 0 {
		return value.Number(-1)
	}
	k := length - 1
	if len(args) > 1 {
		k = min(es.ToAbsoluteIndex(a, args[1], length), length-1)
	}
	for ; k >= 0; k-- {
		a.Safepoint()
		pk := value.KeyFromNumber(k)
		if obj.HasProperty(a, pk) && value.IsStrictlyEqual(es.Argument(args, 0), obj.Get(a, pk, obj.Value())) {
			return value.Number(k)
		}
	}
	return value.Number(-1)
}

// mapElements is the map method.
func (obj arrayPrototype) mapElements(a *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	callback := callable(a, es.Argument(args, 0), "the callback of Array.prototype.map").Value()
	array := es.ArraySpeciesCreate(a, obj.Object, length)
	for k := float64(0); k < length; k++ {
		a.Safepoint()
		pk := value.KeyFromNumber(k)
		if obj.HasProperty(a, pk) {
			v := obj.Get(a, pk, obj.Value())
			mapped := es.Call(a, callback, es.Argument(args, 1), v, value.Number(k), obj.Value())
			es.CreateDataPropertyOrThrow(a, array, pk, mapped)
		}
	}
	return array.Value()
}

func (obj arrayPrototype) pop(a *es.Agent, _ []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	if length == 0 {
		es.Set(a, obj.Object, keyLength, value.Number(0), true)
		return value.Undefined()
	}
	last := value.KeyFromNumber(length - 1)
	element := obj.Get(a, last, obj.Value())
	es.DeletePropertyOrThrow(a, obj.Object, last)
	es.Set(a, obj.Object, keyLength, value.Number(length-1), true)
	return element
}

func (obj arrayPrototype) push(a *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	if length+float64(len(args)) > value.MaxSafeInteger {
		throwTooManyElements(a)
	}
	for _, v := range args {
		a.Safepoint()
		es.Set(a, obj.Object, value.KeyFromNumber(length), v, true)
		length++
	}
	es.Set(a, obj.Object, keyLength, value.Number(length), true)
	return value.Number(length)
}

func (obj arrayPrototype) reduce(a *es.Agent, args []value.Value) value.Value {
	return obj.reduceElements(a, args, ascending, "the callback of Array.prototype.reduce")
}

func (obj arrayPrototype) reduceRight(a *es.Agent, args []value.Value) value.Value {
	return obj.reduceElements(a, args, descending, "the callback of Array.prototype.reduceRight")
}

// reduceElements is the method called name, which reduces the elements in direction.
func (obj arrayPrototype) reduceElements(a *es.Agent, args []value.Value, direction float64, role string) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	callback := callable(a, es.Argument(args, 0), role).Value()
	accumulator, found := es.Argument(args, 1), len(args) > 1
	for k := firstIndex(length, direction); k >= 0 && k < length; k += direction {
		a.Safepoint()
		pk := value.KeyFromNumber(k)
		if !obj.HasProperty(a, pk) {
			continue
		}
		v := obj.Get(a, pk, obj.Value())
		if !found {
			accumulator, found = v, true
			continue
		}
		accumulator = es.Call(a, callback, value.Undefined(), accumulator, v, value.Number(k), obj.Value())
	}
	if !found {
		a.ThrowTypeError("an array without elements cannot be reduced without an initial value")
	}
	return accumulator
}

func (obj arrayPrototype) reverse(a *es.Agent, _ []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	for lower, upper := float64(0), length-1; lower < upper; lower, upper = lower+1, upper-1 {
		a.Safepoint()
		lowerKey, upperKey := value.KeyFromNumber(lower), value.KeyFromNumber(upper)
		var lowerValue, upperValue value.Value
		lowerExists := obj.HasProperty(a, lowerKey)
		if lowerExists {
			lowerValue = obj.Get(a, lowerKey, obj.Value())
		}
		upperExists := obj.HasProperty(a, upperKey)
		if upperExists {
			upperValue = obj.Get(a, upperKey, obj.Value())
		}
		switch {
		case lowerExists && upperExists:
			es.Set(a, obj.Object, lowerKey, upperValue, true)
			es.Set(a, obj.Object, upperKey, lowerValue, true)
		case upperExists:
			es.Set(a, obj.Object, lowerKey, upperValue, true)
			es.DeletePropertyOrThrow(a, obj.Object, upperKey)
		case lowerExists:
			es.DeletePropertyOrThrow(a, obj.Object, lowerKey)
			es.Set(a, obj.Object, upperKey, lowerValue, true)
		}
	}
	return obj.Value()
}

func (obj arrayPrototype) shift(a *es.Agent, _ []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	if length == 0 {
		es.Set(a, obj.Object, keyLength, value.Number(0), true)
		return value.Undefined()
	}
	first := obj.Get(a, value.IndexKey(0), obj.Value())
	for k := float64(1); k < length; k++ {
		obj.moveElement(a, k, k-1)
	}
	es.DeletePropertyOrThrow(a, obj.Object, value.KeyFromNumber(length-1))
	es.Set(a, obj.Object, keyLength, value.Number(length-1), true)
	return first
}

func (obj arrayPrototype) slice(a *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	start := es.ToClampedIndex(a, es.Argument(args, 0), length)
	final := toClampedEnd(a, es.Argument(args, 1), length)
	count := max(final-start, 0)
	array := es.ArraySpeciesCreate(a, obj.Object, count)
	obj.copyElements(a, array, start, count)
	es.Set(a, array, keyLength, value.Number(count), true)
	return array.Value()
}

// copyElements gives target count elements from start on, without those that are missing.
func (obj arrayPrototype) copyElements(a *es.Agent, target *es.Object, start, count float64) {
	for k := float64(0); k < count; k++ {
		a.Safepoint()
		if pk := value.KeyFromNumber(start + k); obj.HasProperty(a, pk) {
			es.CreateDataPropertyOrThrow(a, target, value.KeyFromNumber(k), obj.Get(a, pk, obj.Value()))
		}
	}
}

func (obj arrayPrototype) some(a *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	callback := callable(a, es.Argument(args, 0), "the callback of Array.prototype.some").Value()
	for k := float64(0); k < length; k++ {
		a.Safepoint()
		pk := value.KeyFromNumber(k)
		if !obj.HasProperty(a, pk) {
			continue
		}
		v := obj.Get(a, pk, obj.Value())
		if es.ToBoolean(es.Call(a, callback, es.Argument(args, 1), v, value.Number(k), obj.Value())) {
			return value.True()
		}
	}
	return value.False()
}

func (obj arrayPrototype) sort(a *es.Agent, args []value.Value) value.Value {
	comparator := es.Argument(args, 0)
	if !comparator.IsUndefined() {
		callable(a, comparator, "the comparator of Array.prototype.sort")
	}
	length := es.LengthOfArrayLike(a, obj.Object)
	items := obj.sortIndexedProperties(a, length, comparator, obj.HasProperty)
	for j, v := range items {
		a.Safepoint()
		es.Set(a, obj.Object, value.KeyFromNumber(float64(j)), v, true)
	}
	for j := float64(len(items)); j < length; j++ {
		a.Safepoint()
		es.DeletePropertyOrThrow(a, obj.Object, value.KeyFromNumber(j))
	}
	return obj.Value()
}

// sortIndexedProperties is SortIndexedProperties, which leaves out the elements for which read reports false.
func (obj arrayPrototype) sortIndexedProperties(a *es.Agent, length float64, comparator value.Value,
	read func(a *es.Agent, k value.Key) bool,
) []value.Value {
	items := obj.NewElementList(length)
	for k := float64(0); k < length; k++ {
		a.Safepoint()
		if pk := value.KeyFromNumber(k); read(a, pk) {
			items = append(items, obj.Get(a, pk, obj.Value()))
		}
	}
	sortStable(items, func(x, y value.Value) int {
		a.Safepoint()
		return compareArrayElements(a, x, y, comparator)
	})
	return items
}

// compareArrayElements is CompareArrayElements, which sorts undefined last.
func compareArrayElements(a *es.Agent, x, y, comparator value.Value) int {
	switch {
	case x.IsUndefined() && y.IsUndefined():
		return 0
	case x.IsUndefined():
		return 1
	case y.IsUndefined():
		return -1
	case !comparator.IsUndefined():
		v := es.ToNumber(a, es.Call(a, comparator, value.Undefined(), x, y))
		switch {
		case v < 0:
			return -1
		case v > 0:
			return 1
		}
		return 0
	}
	return value.Compare(es.ToString(a, x), es.ToString(a, y))
}

func (obj arrayPrototype) splice(a *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	start, deleteCount := spliceRange(a, args, length)
	items := args[min(2, len(args)):]
	newLength := length + float64(len(items)) - deleteCount
	if newLength > value.MaxSafeInteger {
		throwTooManyElements(a)
	}
	deleted := es.ArraySpeciesCreate(a, obj.Object, deleteCount)
	obj.copyElements(a, deleted, start, deleteCount)
	es.Set(a, deleted, keyLength, value.Number(deleteCount), true)
	switch moved := newLength - length; {
	case moved < 0:
		for k := start + deleteCount; k < length; k++ {
			obj.moveElement(a, k, k+moved)
		}
		for k := length; k > newLength; k-- {
			a.Safepoint()
			es.DeletePropertyOrThrow(a, obj.Object, value.KeyFromNumber(k-1))
		}
	case moved > 0:
		for k := length; k > start+deleteCount; k-- {
			obj.moveElement(a, k-1, k-1+moved)
		}
	}
	for i, v := range items {
		a.Safepoint()
		es.Set(a, obj.Object, value.KeyFromNumber(start+float64(i)), v, true)
	}
	es.Set(a, obj.Object, keyLength, value.Number(newLength), true)
	return deleted.Value()
}

// spliceRange returns where splice and toSpliced with args start, and how many of the length elements they leave out.
func spliceRange(a *es.Agent, args []value.Value, length float64) (float64, float64) {
	start := es.ToClampedIndex(a, es.Argument(args, 0), length)
	switch len(args) {
	case 0:
		return start, 0
	case 1:
		return start, length - start
	}
	return start, clamp(es.ToIntegerOrInfinity(a, args[1]), length-start)
}

func (obj arrayPrototype) toLocaleString(a *es.Agent, _ []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	return obj.joinIndexedProperties(a, length, value.FromUnit(','), toLocaleStringOf)
}

func toLocaleStringOf(a *es.Agent, v value.Value) value.Value {
	return es.Invoke(a, v, keyToLocaleString)
}

func (obj arrayPrototype) toReversed(a *es.Agent, _ []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	array := es.ArrayCreate(a, length, nil)
	for k := float64(0); k < length; k++ {
		a.Safepoint()
		v := obj.Get(a, value.KeyFromNumber(length-k-1), obj.Value())
		es.CreateDataPropertyOrThrow(a, array, value.KeyFromNumber(k), v)
	}
	return array.Value()
}

func (obj arrayPrototype) toSorted(a *es.Agent, args []value.Value) value.Value {
	comparator := es.Argument(args, 0)
	if !comparator.IsUndefined() {
		callable(a, comparator, "the comparator of Array.prototype.toSorted")
	}
	length := es.LengthOfArrayLike(a, obj.Object)
	es.ArrayCreate(a, length, nil) // Throws for a length that no array can have before an element is read.
	items := obj.sortIndexedProperties(a, length, comparator, throughHoles)
	return es.CreateArrayFromList(a, items).Value()
}

// throughHoles reports true for each element, also for an absent one.
func throughHoles(*es.Agent, value.Key) bool { return true }

func (obj arrayPrototype) toSpliced(a *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	start, skipCount := spliceRange(a, args, length)
	items := args[min(2, len(args)):]
	newLength := length + float64(len(items)) - skipCount
	if newLength > value.MaxSafeInteger {
		throwTooManyElements(a)
	}
	array := es.ArrayCreate(a, newLength, nil)
	for k := float64(0); k < newLength; k++ {
		a.Safepoint()
		var element value.Value
		switch inserted := k - start; {
		case inserted < 0:
			element = obj.Get(a, value.KeyFromNumber(k), obj.Value())
		case inserted < float64(len(items)):
			element = items[int(inserted)]
		default:
			element = obj.Get(a, value.KeyFromNumber(k-float64(len(items))+skipCount), obj.Value())
		}
		es.CreateDataPropertyOrThrow(a, array, value.KeyFromNumber(k), element)
	}
	return array.Value()
}

func (obj arrayPrototype) toString(a *es.Agent, _ []value.Value) value.Value {
	join := obj.Get(a, keyJoin, obj.Value())
	if es.IsCallable(join) {
		return es.Call(a, join, obj.Value())
	}
	return objectPrototype{obj.Value()}.toString(a, nil)
}

func (obj arrayPrototype) unshift(a *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	newLength := length + float64(len(args))
	if len(args) > 0 {
		if newLength > value.MaxSafeInteger {
			throwTooManyElements(a)
		}
		for k := length; k > 0; k-- {
			obj.moveElement(a, k-1, k-1+float64(len(args)))
		}
		for j, v := range args {
			a.Safepoint()
			es.Set(a, obj.Object, value.IndexKey(uint32(j)), v, true)
		}
	}
	es.Set(a, obj.Object, keyLength, value.Number(newLength), true)
	return value.Number(newLength)
}

func (obj arrayPrototype) values(a *es.Agent, _ []value.Value) value.Value {
	return createArrayIterator(a, obj.Object, iterateValues)
}

func (obj arrayPrototype) with(a *es.Agent, args []value.Value) value.Value {
	length := es.LengthOfArrayLike(a, obj.Object)
	index := es.ToAbsoluteIndex(a, es.Argument(args, 0), length)
	if index < 0 || index >= length {
		a.ThrowRangeError("the index of Array.prototype.with is outside the array")
	}
	array := es.ArrayCreate(a, length, nil)
	for k := float64(0); k < length; k++ {
		a.Safepoint()
		v := es.Argument(args, 1)
		if k != index {
			v = obj.Get(a, value.KeyFromNumber(k), obj.Value())
		}
		es.CreateDataPropertyOrThrow(a, array, value.KeyFromNumber(k), v)
	}
	return array.Value()
}
