// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Array Objects (23.1).

var (
	keyAsyncIterator      = value.AtomKey(value.SymbolAsyncIterator.Symbol())
	keyReturn             = value.KeyFromGo("return")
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

func asArrayPrototype(a *es.Agent, v value.Value) (arrayPrototype, bool) {
	if v.IsNullish() {
		return arrayPrototype{}, false
	}
	return arrayPrototype{es.ToObject(a, v, "")}, true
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
			{Name: "fromAsync", Length: 1, Method: arrayConstructor.fromAsync},
			{Name: "isArray", Length: 1, Method: arrayConstructor.isArray},
			{Name: "of", Method: arrayConstructor.of},
			{Name: "prototype", Value: es.ArrayPrototype, Attrs: es.ConstantAttrs},
			{Symbol: value.SymbolSpecies, Getter: arrayConstructor.species},
		},
	},
	Prototype: &es.BuiltinObject[arrayPrototype]{
		Intrinsic: es.ArrayPrototype,
		New:       newArrayPrototype,
		This:      asArrayPrototype,
		What:      "a value that converts to an object",
		Properties: []es.Property[arrayPrototype]{
			{Name: "at", Length: 1, Method: arrayPrototype.at},
			{Name: "concat", Length: 1, Method: arrayPrototype.concat},
			{Name: "constructor", Value: es.ArrayConstructor},
			{Name: "copyWithin", Length: 2, Method: arrayPrototype.copyWithin},
			{Name: "entries", Method: arrayPrototype.entries},
			{Name: "every", Length: 1, Method: arrayPrototype.every},
			{Name: "fill", Length: 1, Method: arrayPrototype.fill},
			{Name: "filter", Length: 1, Method: arrayPrototype.filter},
			{Name: "find", Length: 1, Method: arrayPrototype.find},
			{Name: "findIndex", Length: 1, Method: arrayPrototype.findIndex},
			{Name: "findLast", Length: 1, Method: arrayPrototype.findLast},
			{Name: "findLastIndex", Length: 1, Method: arrayPrototype.findLastIndex},
			{Name: "flat", Method: arrayPrototype.flat},
			{Name: "flatMap", Length: 1, Method: arrayPrototype.flatMap},
			{Name: "forEach", Length: 1, Method: arrayPrototype.forEach},
			{Name: "includes", Length: 1, Method: arrayPrototype.includes},
			{Name: "indexOf", Length: 1, Method: arrayPrototype.indexOf},
			{Name: "join", Length: 1, Method: arrayPrototype.join},
			{Name: "keys", Method: arrayPrototype.keys},
			{Name: "lastIndexOf", Length: 1, Method: arrayPrototype.lastIndexOf},
			{Name: "map", Length: 1, Method: arrayPrototype.mapElements},
			{Name: "pop", Method: arrayPrototype.pop},
			{Name: "push", Length: 1, Method: arrayPrototype.push},
			{Name: "reduce", Length: 1, Method: arrayPrototype.reduce},
			{Name: "reduceRight", Length: 1, Method: arrayPrototype.reduceRight},
			{Name: "reverse", Method: arrayPrototype.reverse},
			{Name: "shift", Method: arrayPrototype.shift},
			{Name: "slice", Length: 2, Method: arrayPrototype.slice},
			{Name: "some", Length: 1, Method: arrayPrototype.some},
			{Name: "sort", Length: 1, Method: arrayPrototype.sort},
			{Name: "splice", Length: 2, Method: arrayPrototype.splice},
			{Name: "toLocaleString", Method: arrayPrototype.toLocaleString},
			{Name: "toReversed", Method: arrayPrototype.toReversed},
			{Name: "toSorted", Length: 1, Method: arrayPrototype.toSorted},
			{Name: "toSpliced", Length: 2, Method: arrayPrototype.toSpliced},
			{Name: "toString", Value: es.ArrayPrototypeToString},
			{Name: "unshift", Length: 1, Method: arrayPrototype.unshift},
			{Name: "values", Value: es.ArrayPrototypeValues},
			{Name: "with", Length: 2, Method: arrayPrototype.with},
			{Symbol: value.SymbolIterator, Value: es.ArrayPrototypeValues},
			{Symbol: value.SymbolUnscopables, Value: &arrayUnscopablesBuiltin, Attrs: es.ConfigurableAttrs},
		},
	},
}

// arrayUnscopablesBuiltin is the value of Array.prototype[%Symbol.unscopables%].
var arrayUnscopablesBuiltin = es.BuiltinObject[struct{}]{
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

func newArrayPrototype(a *es.Agent, proto *es.Object) *es.Object { return es.ArrayCreate(a, 0, proto) }

var arrayPrototypeToStringBuiltin = es.BuiltinFunction[arrayPrototype]{
	Object:    "Array.prototype",
	Intrinsic: es.ArrayPrototypeToString,
	Name:      "toString",
	This:      asArrayPrototype,
	What:      "a value that converts to an object",
	Method:    arrayPrototype.toString,
}

var arrayPrototypeValuesBuiltin = es.BuiltinFunction[arrayPrototype]{
	Object:    "Array.prototype",
	Intrinsic: es.ArrayPrototypeValues,
	Name:      "values",
	This:      asArrayPrototype,
	What:      "a value that converts to an object",
	Method:    arrayPrototype.values,
}

func (arrayConstructor) construct(a *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget == nil {
		newTarget = a.Realm().Intrinsic(es.ArrayConstructor)
	}
	proto := es.GetPrototypeFromConstructor(a, newTarget, es.ArrayPrototype)
	switch len(args) {
	case 0:
		return es.ArrayCreate(a, 0, proto).Value()
	case 1:
		array := es.ArrayCreate(a, 0, proto)
		length := args[0]
		if !length.IsNumber() {
			es.CreateDataPropertyOrThrow(a, array, value.IndexKey(0), length)
			return array.Value()
		}
		intLen := float64(value.ToUint32(length.Float()))
		if !value.SameValueZero(value.Number(intLen), length) {
			es.ThrowInvalidArrayLength(a)
		}
		es.Set(a, array, keyLength, value.Number(intLen), true)
		return array.Value()
	}
	array := es.ArrayCreate(a, float64(len(args)), proto)
	for k, v := range args {
		es.CreateDataPropertyOrThrow(a, array, value.IndexKey(uint32(k)), v)
	}
	return array.Value()
}

func (ctor arrayConstructor) from(a *es.Agent, args []value.Value) value.Value {
	items, mapper, thisArg := es.Argument(args, 0), es.Argument(args, 1), es.Argument(args, 2)
	if !mapper.IsUndefined() {
		callable(a, mapper, "the mapper of Array.from")
	}
	mapped := func(v value.Value, k float64) value.Value {
		if mapper.IsUndefined() {
			return v
		}
		return es.Call(a, mapper, thisArg, v, value.Number(k))
	}
	if method := es.GetMethod(a, items, keyIterator, "", "the items of Array.from", nil); !method.IsUndefined() {
		array := constructOrArray(a, ctor.this, nil)
		return arrayFromIterator(a, array, es.GetIteratorFromMethod(a, items, method), mapped)
	}
	arrayLike := es.ToObject(a, items, "")
	length := es.LengthOfArrayLike(a, arrayLike)
	array := constructOrArray(a, ctor.this, []value.Value{value.Number(length)})
	for k := float64(0); k < length; k++ {
		a.Safepoint()
		v := arrayLike.Get(a, value.KeyFromNumber(k), arrayLike.Value())
		es.CreateDataPropertyOrThrow(a, array, value.KeyFromNumber(k), mapped(v, k))
	}
	es.Set(a, array, keyLength, value.Number(length), true)
	return array.Value()
}

// arrayFromIterator is the part of Array.from that puts the values of an iterator into array, as mapped gives them.
func arrayFromIterator(a *es.Agent, array *es.Object, rec *es.IteratorRecord,
	mapped func(v value.Value, k float64) value.Value,
) value.Value {
	length := float64(0)
	es.EachIteratorValue(a, rec, func(next value.Value, k float64) bool {
		es.CreateDataPropertyOrThrow(a, array, value.KeyFromNumber(k), mapped(next, k))
		length = k + 1
		if length >= value.MaxSafeInteger {
			throwTooManyElements(a)
		}
		return true
	})
	es.Set(a, array, keyLength, value.Number(length), true)
	return array.Value()
}

// constructOrArray constructs ctor with args when it is a constructor, and makes an Array otherwise.
func constructOrArray(a *es.Agent, ctor value.Value, args []value.Value) *es.Object {
	if obj := es.ObjectOf(ctor); obj != nil && obj.IsConstructor() {
		return es.ObjectOf(es.Construct(a, obj, args, nil))
	}
	length := float64(0)
	if len(args) > 0 {
		length = args[0].Float()
	}
	return es.ArrayCreate(a, length, nil)
}

func (ctor arrayConstructor) fromAsync(a *es.Agent, args []value.Value) value.Value {
	items, mapper := es.Argument(args, 0), es.Argument(args, 1)
	run := &arrayFromAsync{capability: es.NewPromiseCapabilityIntrinsic(a), mapper: mapper, thisArg: es.Argument(args, 2)}
	es.IfAbruptRejectPromise(a, run.capability, func() {
		if !mapper.IsUndefined() {
			callable(a, mapper, "the mapper of Array.fromAsync")
		}
		asyncMethod := es.GetMethod(a, items, keyAsyncIterator, "", "the items of Array.fromAsync", nil)
		if !asyncMethod.IsUndefined() {
			run.rec = es.GetIteratorFromMethod(a, items, asyncMethod)
		} else {
			method := es.GetMethod(a, items, keyIterator, "", "the items of Array.fromAsync", nil)
			if !method.IsUndefined() {
				run.rec = es.CreateAsyncFromSyncIterator(a, es.GetIteratorFromMethod(a, items, method))
			}
		}
		if run.rec != nil {
			run.array = constructOrArray(a, ctor.this, nil)
		} else {
			run.arrayLike = es.ToObject(a, items, "")
			run.length = es.LengthOfArrayLike(a, run.arrayLike)
			run.array = constructOrArray(a, ctor.this, []value.Value{value.Number(run.length)})
		}
		run.next(a)
	})
	return run.capability.Promise.Value()
}

// arrayFromAsync is a run of Array.fromAsync, which goes on from each await in one of its methods. Its source is an
// iterator, or an array-like object when rec is nil.
type arrayFromAsync struct {
	capability *es.PromiseCapability
	mapper     value.Value // Undefined for none.
	thisArg    value.Value
	rec        *es.IteratorRecord
	arrayLike  *es.Object
	length     float64 // The length of arrayLike.
	array      *es.Object
	k          float64
}

func (run *arrayFromAsync) reject(a *es.Agent, reason value.Value) {
	es.Call(a, run.capability.Reject, value.Undefined(), reason)
}

// next asks the source for the element k, or finishes.
func (run *arrayFromAsync) next(a *es.Agent) {
	switch {
	case run.rec != nil && run.k >= value.MaxSafeInteger:
		run.abandon(a, es.NewError(a, es.TypeError, tooManyElements).Value())
	case run.rec != nil:
		result := es.Call(a, run.rec.NextMethod, run.rec.Iterator.Value())
		awaitValue(a, result, run.takeIteratorResult, run.reject)
	case run.k < run.length:
		v := run.arrayLike.Get(a, value.KeyFromNumber(run.k), run.arrayLike.Value())
		awaitValue(a, v, run.mapElement, run.reject)
	default:
		run.finish(a)
	}
}

// takeIteratorResult takes the settled result of the iterator.
func (run *arrayFromAsync) takeIteratorResult(a *es.Agent, result value.Value) {
	es.IfAbruptRejectPromise(a, run.capability, func() {
		obj := es.CheckIteratorResult(a, result)
		if es.IteratorComplete(a, obj) {
			run.finish(a)
			return
		}
		run.mapElement(a, es.IteratorValue(a, obj))
	})
}

// mapElement passes the element k through the mapping function.
func (run *arrayFromAsync) mapElement(a *es.Agent, v value.Value) {
	if run.mapper.IsUndefined() {
		run.defineElement(a, v)
		return
	}
	thrown := a.Catch(func() {
		mapped := es.Call(a, run.mapper, run.thisArg, v, value.Number(run.k))
		awaitValue(a, mapped, run.defineElement, run.abandon)
	})
	if thrown != nil {
		run.abandon(a, thrown.Value)
	}
}

// defineElement gives the array the element k.
func (run *arrayFromAsync) defineElement(a *es.Agent, v value.Value) {
	thrown := a.Catch(func() { es.CreateDataPropertyOrThrow(a, run.array, value.KeyFromNumber(run.k), v) })
	if thrown != nil {
		run.abandon(a, thrown.Value)
		return
	}
	run.k++
	es.IfAbruptRejectPromise(a, run.capability, func() { run.next(a) })
}

func (run *arrayFromAsync) finish(a *es.Agent) {
	es.Set(a, run.array, keyLength, value.Number(run.k), true)
	es.Call(a, run.capability.Resolve, value.Undefined(), run.array.Value())
}

// abandon rejects the promise with reason, after AsyncIteratorClose for a throw completion when there is an iterator.
func (run *arrayFromAsync) abandon(a *es.Agent, reason value.Value) {
	if run.rec == nil {
		run.reject(a, reason)
		return
	}
	closed := func(a *es.Agent, _ value.Value) { run.reject(a, reason) }
	thrown := a.Catch(func() {
		iterator := run.rec.Iterator.Value()
		method := es.GetMethod(a, iterator, keyReturn, "", "", nil)
		if method.IsUndefined() {
			run.reject(a, reason)
			return
		}
		awaitValue(a, es.Call(a, method, iterator), closed, closed)
	})
	if thrown != nil {
		run.reject(a, reason)
	}
}

func (arrayConstructor) isArray(a *es.Agent, args []value.Value) value.Value {
	return value.Bool(es.IsArray(a, es.Argument(args, 0)))
}

func (ctor arrayConstructor) of(a *es.Agent, args []value.Value) value.Value {
	length := value.Number(float64(len(args)))
	array := constructOrArray(a, ctor.this, []value.Value{length})
	for k, v := range args {
		a.Safepoint()
		es.CreateDataPropertyOrThrow(a, array, value.IndexKey(uint32(k)), v)
	}
	es.Set(a, array, keyLength, length, true)
	return array.Value()
}

func (ctor arrayConstructor) species(*es.Agent) value.Value { return ctor.this }
