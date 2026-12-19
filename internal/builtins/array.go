// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"slices"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Array Objects (23.1).

var (
	keyIsConcatSpreadable = value.AtomKey(value.SymbolIsConcatSpreadable.Symbol())
	keyJoin               = value.KeyFromGo("join")
)

// arrayConstructor is the this value of the functions of Array, some of which construct what it is.
type arrayConstructor struct{ this value.Value }

func asArrayConstructor(_ *es.Agent, v value.Value) (arrayConstructor, bool) {
	return arrayConstructor{v}, true
}

// arrayPrototype is the this value of the methods of Array.prototype as an object, which need not be an array.
type arrayPrototype struct{ *es.Object }

func asArrayPrototype(c *es.Agent, v value.Value) (arrayPrototype, bool) {
	return arrayPrototype{es.ToObject(c, v)}, true
}

var arrayBuiltin = es.BuiltinClass{
	Name: "Array",
	Constructor: &es.BuiltinConstructor[arrayConstructor]{
		Intrinsic: es.ArrayConstructor,
		Length:    1,
		This:      asArrayConstructor,
		Construct: arrayConstructor.construct,
		Properties: []es.Property[arrayConstructor]{
			{Name: "from", Length: 1, Method: arrayConstructor.from},
			{Name: "isArray", Length: 1, Method: arrayConstructor.isArray},
			{Name: "prototype", Value: es.ArrayPrototype, Attrs: es.ConstantAttrs},
			{Symbol: value.SymbolSpecies, Getter: arrayConstructor.species},
		},
	},
	Prototype: &es.BuiltinObject[arrayPrototype]{
		Intrinsic: es.ArrayPrototype,
		New:       newArrayPrototype,
		This:      asArrayPrototype,
		Properties: []es.Property[arrayPrototype]{
			{Name: "concat", Length: 1, Method: arrayPrototype.concat},
			{Name: "constructor", Value: es.ArrayConstructor},
			{Name: "filter", Length: 1, Method: arrayPrototype.filter},
			{Name: "forEach", Length: 1, Method: arrayPrototype.forEach},
			{Name: "indexOf", Length: 1, Method: arrayPrototype.indexOf},
			{Name: "join", Length: 1, Method: arrayPrototype.join},
			{Name: "map", Length: 1, Method: arrayPrototype.mapElements},
			{Name: "push", Length: 1, Method: arrayPrototype.push},
			{Name: "sort", Length: 1, Method: arrayPrototype.sort},
			{Name: "toString", Method: arrayPrototype.toString},
			{Name: "values", Value: es.ArrayPrototypeValues},
			{Symbol: value.SymbolIterator, Value: es.ArrayPrototypeValues},
			{Symbol: value.SymbolUnscopables, Value: &arrayUnscopables, Attrs: es.ConfigurableOnly},
		},
	},
}

// arrayUnscopables is the value of Array.prototype[%Symbol.unscopables%].
var arrayUnscopables = es.BuiltinObject[struct{}]{
	Proto: es.NullProto,
	Properties: []es.Property[struct{}]{
		{Name: "at", Value: true, Attrs: es.AllAttrs},
		{Name: "copyWithin", Value: true, Attrs: es.AllAttrs},
		{Name: "entries", Value: true, Attrs: es.AllAttrs},
		{Name: "fill", Value: true, Attrs: es.AllAttrs},
		{Name: "find", Value: true, Attrs: es.AllAttrs},
		{Name: "findIndex", Value: true, Attrs: es.AllAttrs},
		{Name: "findLast", Value: true, Attrs: es.AllAttrs},
		{Name: "findLastIndex", Value: true, Attrs: es.AllAttrs},
		{Name: "flat", Value: true, Attrs: es.AllAttrs},
		{Name: "flatMap", Value: true, Attrs: es.AllAttrs},
		{Name: "includes", Value: true, Attrs: es.AllAttrs},
		{Name: "keys", Value: true, Attrs: es.AllAttrs},
		{Name: "toReversed", Value: true, Attrs: es.AllAttrs},
		{Name: "toSorted", Value: true, Attrs: es.AllAttrs},
		{Name: "toSpliced", Value: true, Attrs: es.AllAttrs},
		{Name: "values", Value: true, Attrs: es.AllAttrs},
	},
}

func newArrayPrototype(c *es.Agent, proto *es.Object) *es.Object { return es.ArrayCreate(c, 0, proto) }

var arrayPrototypeValuesBuiltin = es.BuiltinFunction[arrayPrototype]{
	Object:    "Array.prototype",
	Intrinsic: es.ArrayPrototypeValues,
	Name:      "values",
	This:      asArrayPrototype,
	Method:    arrayPrototype.values,
}

func (arrayConstructor) construct(c *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget == nil {
		newTarget = c.Realm().Intrinsic(es.ArrayConstructor)
	}
	proto := es.GetPrototypeFromConstructor(c, newTarget, es.ArrayPrototype)
	switch len(args) {
	case 0:
		return es.ArrayCreate(c, 0, proto).Value()
	case 1:
		array := es.ArrayCreate(c, 0, proto)
		length := args[0]
		if !length.IsNumber() {
			es.CreateDataPropertyOrThrow(c, array, value.IndexKey(0), length)
			return array.Value()
		}
		intLen := float64(value.ToUint32(length.Float()))
		if !value.SameValueZero(value.Number(intLen), length) {
			es.ThrowInvalidArrayLength(c)
		}
		es.Set(c, array, keyLength, value.Number(intLen), true)
		return array.Value()
	}
	array := es.ArrayCreate(c, float64(len(args)), proto)
	for k, v := range args {
		es.CreateDataPropertyOrThrow(c, array, value.IndexKey(uint32(k)), v)
	}
	return array.Value()
}

func (ctor arrayConstructor) from(c *es.Agent, args []value.Value) value.Value {
	items, mapfn, thisArg := es.Argument(args, 0), es.Argument(args, 1), es.Argument(args, 2)
	if !mapfn.IsUndefined() {
		callable(c, mapfn, "the mapping function of Array.from")
	}
	mapped := func(v value.Value, k float64) value.Value {
		if mapfn.IsUndefined() {
			return v
		}
		return es.Call(c, mapfn, thisArg, v, value.Number(k))
	}
	if method := es.GetMethod(c, items, keyIterator); !method.IsUndefined() {
		array := constructOrArray(c, ctor.this, nil)
		return arrayFromIterator(c, array, es.GetIteratorFromMethod(c, items, method), mapped)
	}
	arrayLike := es.ToObject(c, items)
	length := es.LengthOfArrayLike(c, arrayLike)
	array := constructOrArray(c, ctor.this, []value.Value{value.Number(length)})
	for k := float64(0); k < length; k++ {
		c.Safepoint()
		v := arrayLike.Get(c, value.KeyFromNumber(k), arrayLike.Value())
		es.CreateDataPropertyOrThrow(c, array, value.KeyFromNumber(k), mapped(v, k))
	}
	es.Set(c, array, keyLength, value.Number(length), true)
	return array.Value()
}

// arrayFromIterator is the part of Array.from that puts the values of an iterator into array, as mapped gives them.
func arrayFromIterator(c *es.Agent, array *es.Object, rec *es.IteratorRecord,
	mapped func(v value.Value, k float64) value.Value,
) value.Value {
	for k := float64(0); ; k++ {
		c.Safepoint()
		if k >= value.MaxSafeInteger {
			es.IteratorCloseOnThrow(c, rec)
			throwTooManyElements(c)
		}
		next, ok := es.IteratorStepValue(c, rec)
		if !ok {
			es.Set(c, array, keyLength, value.Number(k), true)
			return array.Value()
		}
		thrown := c.Catch(func() {
			es.CreateDataPropertyOrThrow(c, array, value.KeyFromNumber(k), mapped(next, k))
		})
		if thrown != nil {
			es.IteratorCloseOnThrow(c, rec)
			c.Throw(thrown.Value)
		}
	}
}

// constructOrArray constructs ctor with args when it is a constructor, as Array.from does, and makes an Array
// otherwise.
func constructOrArray(c *es.Agent, ctor value.Value, args []value.Value) *es.Object {
	if obj := es.ObjectOf(ctor); obj != nil && obj.IsConstructor() {
		return es.ObjectOf(es.Construct(c, obj, args, nil))
	}
	length := float64(0)
	if len(args) > 0 {
		length = args[0].Float()
	}
	return es.ArrayCreate(c, length, nil)
}

func (arrayConstructor) isArray(_ *es.Agent, args []value.Value) value.Value {
	return value.Bool(es.IsArray(es.Argument(args, 0)))
}

func (ctor arrayConstructor) species(*es.Agent) value.Value { return ctor.this }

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
	comparefn := es.Argument(args, 0)
	if !comparefn.IsUndefined() {
		callable(c, comparefn, "the comparison function of Array.prototype.sort")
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
		return compareArrayElements(c, x, y, comparefn)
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
func compareArrayElements(c *es.Agent, x, y, comparefn value.Value) int {
	switch {
	case x.IsUndefined() && y.IsUndefined():
		return 0
	case x.IsUndefined():
		return 1
	case y.IsUndefined():
		return -1
	case !comparefn.IsUndefined():
		v := es.ToNumber(c, es.Call(c, comparefn, value.Undefined(), x, y))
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

// throwTooManyElements throws TypeError for an array whose length would pass 2^53 - 1.
func throwTooManyElements(c *es.Agent) {
	c.ThrowTypeError("an array cannot have more than 2^53 - 1 elements")
}

// Array Iterator Objects (23.1.5).

// arrayIteratorObject is an Array Iterator over the values of source, which is nil once the iterator is done.
type arrayIteratorObject struct {
	es.Object

	source *es.Object
	index  float64
}

var arrayIteratorKind = &es.ObjectKind{Name: "Array Iterator"}

// asArrayIterator returns the Array Iterator in v, and false when v is none.
func asArrayIterator(_ *es.Agent, v value.Value) (*arrayIteratorObject, bool) {
	return es.OfKind[arrayIteratorObject](v, arrayIteratorKind)
}

var arrayIteratorPrototypeBuiltin = es.BuiltinObject[*arrayIteratorObject]{
	Name:      "%ArrayIteratorPrototype%",
	Intrinsic: es.ArrayIteratorPrototype,
	Proto:     es.IteratorPrototype,
	This:      asArrayIterator,
	What:      "an Array Iterator",
	Properties: []es.Property[*arrayIteratorObject]{
		{Name: "next", Method: (*arrayIteratorObject).next},
		{Symbol: value.SymbolToStringTag, Value: "Array Iterator", Attrs: es.ConfigurableOnly},
	},
}

func (iter *arrayIteratorObject) next(c *es.Agent, _ []value.Value) value.Value {
	if iter.source == nil {
		return es.CreateIteratorResultObject(c, value.Undefined(), true).Value()
	}
	if iter.index >= es.LengthOfArrayLike(c, iter.source) {
		iter.source = nil
		return es.CreateIteratorResultObject(c, value.Undefined(), true).Value()
	}
	index := iter.index
	iter.index++
	v := iter.source.Get(c, value.KeyFromNumber(index), iter.source.Value())
	return es.CreateIteratorResultObject(c, v, false).Value()
}
