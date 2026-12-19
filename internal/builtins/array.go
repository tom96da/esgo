// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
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
	items, mapper, thisArg := es.Argument(args, 0), es.Argument(args, 1), es.Argument(args, 2)
	if !mapper.IsUndefined() {
		callable(c, mapper, "the mapping function of Array.from")
	}
	mapped := func(v value.Value, k float64) value.Value {
		if mapper.IsUndefined() {
			return v
		}
		return es.Call(c, mapper, thisArg, v, value.Number(k))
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
