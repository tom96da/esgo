// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"slices"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Properties of the Array Prototype Object (23.1.3).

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
	return es.IsArray(v)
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
	var builder value.Builder
	for k := float64(0); k < length; k++ {
		c.Safepoint()
		if k > 0 {
			addString(c, &builder, sep)
		}
		if v := obj.Get(c, value.KeyFromNumber(k), obj.Value()); !v.IsNullish() {
			addString(c, &builder, es.ToString(c, v))
		}
	}
	return buildString(c, &builder).Value()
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

func (obj arrayPrototype) sort(c *es.Agent, args []value.Value) value.Value {
	comparator := es.Argument(args, 0)
	if !comparator.IsUndefined() {
		callable(c, comparator, "the comparison function of Array.prototype.sort")
	}
	length := es.LengthOfArrayLike(c, obj.Object)
	var items []value.Value
	for k := float64(0); k < length; k++ {
		c.Safepoint()
		if pk := value.KeyFromNumber(k); obj.HasProperty(c, pk) {
			items = append(items, obj.Get(c, pk, obj.Value()))
		}
	}
	slices.SortStableFunc(items, func(x, y value.Value) int {
		c.Safepoint()
		return compareArrayElements(c, x, y, comparator)
	})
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

func (obj arrayPrototype) toString(c *es.Agent, _ []value.Value) value.Value {
	join := obj.Get(c, keyJoin, obj.Value())
	if es.IsCallable(join) {
		return es.Call(c, join, obj.Value())
	}
	return objectPrototype{obj.Value()}.toString(c, nil)
}

func (obj arrayPrototype) values(c *es.Agent, _ []value.Value) value.Value {
	proto := c.Realm().Intrinsic(es.ArrayIteratorPrototype)
	iter := es.Create(c, proto, arrayIteratorKind, &arrayIteratorObject{source: obj.Object})
	return iter.Value()
}
