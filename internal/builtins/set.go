// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"math"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Set Objects (24.2).

var (
	keyAdd  = value.KeyFromGo("add")
	keyHas  = value.KeyFromGo("has")
	keyKeys = value.KeyFromGo("keys")
	keySize = value.KeyFromGo("size")
)

// setData is a [[SetData]].
type setData = keyedCollection[noValue]

// noValue is what the entry of a Set has next to the key.
type noValue struct{}

// setRecord is a Set Record.
type setRecord struct {
	setObject value.Value
	size      float64
	has       value.Value
	keys      value.Value
}

// getSetRecord is GetSetRecord for the argument of the method called name.
func getSetRecord(c *es.Agent, arg value.Value, name string) setRecord {
	obj := requireObject(c, arg, "the argument of "+name)
	size := es.ToNumber(c, obj.Get(c, keySize, arg))
	if math.IsNaN(size) {
		c.ThrowTypeError("the size of the argument of " + name + " is not a number")
	}
	size = es.ToIntegerOrInfinity(c, value.Number(size))
	if size < 0 {
		c.ThrowRangeError("the size of the argument of " + name + " is negative")
	}
	has := callable(c, obj.Get(c, keyHas, arg), "the has method of the argument of "+name)
	keys := callable(c, obj.Get(c, keyKeys, arg), "the keys method of the argument of "+name)
	return setRecord{setObject: arg, size: size, has: has.Value(), keys: keys.Value()}
}

// callHas returns what the has method says of v.
func (rec *setRecord) callHas(c *es.Agent, v value.Value) bool {
	c.Safepoint()
	return es.ToBoolean(es.Call(c, rec.has, rec.setObject, v))
}

// callKeys returns the iterator that the keys method returns.
func (rec *setRecord) callKeys(c *es.Agent) *es.IteratorRecord {
	return es.GetIteratorFromMethod(c, rec.setObject, rec.keys)
}

// eachKey gives visit the values of keys, and closes the iterator once visit returns false.
func eachKey(c *es.Agent, keys *es.IteratorRecord, visit func(k value.Value) bool) {
	for {
		c.Safepoint()
		next, ok := es.IteratorStepValue(c, keys)
		if !ok {
			return
		}
		if !visit(next) {
			es.IteratorClose(c, keys)
			return
		}
	}
}

// setObject is a Set with its [[SetData]].
type setObject struct {
	es.Object

	data setData
}

var setKind = &es.ObjectKind{Name: "Set"}

// asSet returns the Set in v, and false when v is none.
func asSet(_ *es.Agent, v value.Value) (*setObject, bool) {
	return es.OfKind[setObject](v, setKind)
}

// newSet returns a new Set of the current realm with the [[SetData]] data.
func newSet(c *es.Agent, data setData) value.Value {
	return es.Create(c, c.Realm().Intrinsic(es.SetPrototype), setKind, &setObject{data: data}).Value()
}

// setConstructor is the Set constructor. Its methods are the functions of Set, with the this value that they need.
type setConstructor struct{ this value.Value }

func asSetConstructor(_ *es.Agent, v value.Value) (setConstructor, bool) {
	return setConstructor{v}, true
}

var setBuiltin = es.BuiltinClass{
	Name: "Set",
	Constructor: &es.BuiltinConstructor[setConstructor]{
		Intrinsic: es.SetConstructor,
		This:      asSetConstructor,
		Construct: setConstructor.construct,
		Properties: []es.Property[setConstructor]{
			{Name: "prototype", Value: es.SetPrototype, Attrs: es.ConstantAttrs},
			{Symbol: value.SymbolSpecies, Getter: setConstructor.species},
		},
	},
	Prototype: &es.BuiltinObject[*setObject]{
		Intrinsic: es.SetPrototype,
		This:      asSet,
		What:      "a Set",
		Properties: []es.Property[*setObject]{
			{Name: "add", Length: 1, Method: (*setObject).add},
			{Name: "clear", Method: (*setObject).clear},
			{Name: "constructor", Value: es.SetConstructor},
			{Name: "delete", Length: 1, Method: (*setObject).delete},
			{Name: "difference", Length: 1, Method: (*setObject).difference},
			{Name: "entries", Method: (*setObject).entries},
			{Name: "forEach", Length: 1, Method: (*setObject).forEach},
			{Name: "has", Length: 1, Method: (*setObject).has},
			{Name: "intersection", Length: 1, Method: (*setObject).intersection},
			{Name: "isDisjointFrom", Length: 1, Method: (*setObject).isDisjointFrom},
			{Name: "isSubsetOf", Length: 1, Method: (*setObject).isSubsetOf},
			{Name: "isSupersetOf", Length: 1, Method: (*setObject).isSupersetOf},
			{Name: "size", Getter: (*setObject).size},
			{Name: "symmetricDifference", Length: 1, Method: (*setObject).symmetricDifference},
			{Name: "union", Length: 1, Method: (*setObject).union},
			{Name: "values", Method: (*setObject).values},
			{Name: "keys", Value: es.SameAs("values")},
			{Symbol: value.SymbolIterator, Value: es.SameAs("values")},
			{Symbol: value.SymbolToStringTag, Value: "Set", Attrs: es.ConfigurableOnly},
		},
	},
}

func (setConstructor) construct(c *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget == nil {
		c.ThrowTypeError(es.QuoteName("Set") + " cannot be called without new")
	}
	obj := es.Create(c, es.GetPrototypeFromConstructor(c, newTarget, es.SetPrototype), setKind, &setObject{})
	iterable := es.Argument(args, 0)
	if iterable.IsNullish() {
		return obj.Value()
	}
	adder := callable(c, obj.Get(c, keyAdd, obj.Value()), "the add method of the Set")
	addValuesFromIterable(c, iterable, func(v value.Value) { es.Call(c, adder.Value(), obj.Value(), v) })
	return obj.Value()
}

// addValuesFromIterable gives add each value of iterable, and closes the iterator when add throws.
func addValuesFromIterable(c *es.Agent, iterable value.Value, add func(v value.Value)) {
	rec := es.GetIterator(c, iterable, es.IteratorSync, "")
	for {
		c.Safepoint()
		next, ok := es.IteratorStepValue(c, rec)
		if !ok {
			return
		}
		if thrown := c.Catch(func() { add(next) }); thrown != nil {
			es.IteratorCloseOnThrow(c, rec)
			c.Throw(thrown.Value)
		}
	}
}

func (ctor setConstructor) species(*es.Agent) value.Value { return ctor.this }

func (obj *setObject) add(_ *es.Agent, args []value.Value) value.Value {
	obj.data.set(es.Argument(args, 0), noValue{})
	return obj.Value()
}

func (obj *setObject) clear(*es.Agent, []value.Value) value.Value {
	obj.data.clear()
	return value.Undefined()
}

func (obj *setObject) delete(_ *es.Agent, args []value.Value) value.Value {
	return value.Bool(obj.data.remove(es.Argument(args, 0)))
}

func (obj *setObject) difference(c *es.Agent, args []value.Value) value.Value {
	other := getSetRecord(c, es.Argument(args, 0), "Set.prototype.difference")
	result := obj.data.clone()
	if float64(obj.data.size) <= other.size {
		cursor := result.cursor()
		for entry := cursor.next(); entry != nil; entry = cursor.next() {
			if v := entry.key; other.callHas(c, v) {
				result.remove(v)
			}
		}
		result.forgetPlaces()
	} else {
		eachKey(c, other.callKeys(c), func(k value.Value) bool {
			result.remove(k)
			return true
		})
	}
	return newSet(c, result)
}

func (obj *setObject) entries(c *es.Agent, _ []value.Value) value.Value {
	return createSetIterator(c, obj, iterateEntries)
}

func (obj *setObject) forEach(c *es.Agent, args []value.Value) value.Value {
	callback := callable(c, es.Argument(args, 0), "the callback of Set.prototype.forEach").Value()
	cursor := obj.data.cursor()
	for {
		c.Safepoint()
		entry := cursor.next()
		if entry == nil {
			return value.Undefined()
		}
		es.Call(c, callback, es.Argument(args, 1), entry.key, entry.key, obj.Value())
	}
}

func (obj *setObject) has(_ *es.Agent, args []value.Value) value.Value {
	return value.Bool(obj.data.has(es.Argument(args, 0)))
}

func (obj *setObject) intersection(c *es.Agent, args []value.Value) value.Value {
	other := getSetRecord(c, es.Argument(args, 0), "Set.prototype.intersection")
	var result setData
	if float64(obj.data.size) <= other.size {
		cursor := obj.data.cursor()
		for entry := cursor.next(); entry != nil; entry = cursor.next() {
			if v := entry.key; other.callHas(c, v) {
				result.set(v, noValue{})
			}
		}
	} else {
		eachKey(c, other.callKeys(c), func(k value.Value) bool {
			if obj.data.has(k) {
				result.set(k, noValue{})
			}
			return true
		})
	}
	return newSet(c, result)
}

func (obj *setObject) isDisjointFrom(c *es.Agent, args []value.Value) value.Value {
	other := getSetRecord(c, es.Argument(args, 0), "Set.prototype.isDisjointFrom")
	if float64(obj.data.size) <= other.size {
		cursor := obj.data.cursor()
		for entry := cursor.next(); entry != nil; entry = cursor.next() {
			if other.callHas(c, entry.key) {
				return value.False()
			}
		}
		return value.True()
	}
	disjoint := true
	eachKey(c, other.callKeys(c), func(k value.Value) bool {
		disjoint = !obj.data.has(k)
		return disjoint
	})
	return value.Bool(disjoint)
}

func (obj *setObject) isSubsetOf(c *es.Agent, args []value.Value) value.Value {
	other := getSetRecord(c, es.Argument(args, 0), "Set.prototype.isSubsetOf")
	if float64(obj.data.size) > other.size {
		return value.False()
	}
	cursor := obj.data.cursor()
	for entry := cursor.next(); entry != nil; entry = cursor.next() {
		if !other.callHas(c, entry.key) {
			return value.False()
		}
	}
	return value.True()
}

func (obj *setObject) isSupersetOf(c *es.Agent, args []value.Value) value.Value {
	other := getSetRecord(c, es.Argument(args, 0), "Set.prototype.isSupersetOf")
	if float64(obj.data.size) < other.size {
		return value.False()
	}
	superset := true
	eachKey(c, other.callKeys(c), func(k value.Value) bool {
		superset = obj.data.has(k)
		return superset
	})
	return value.Bool(superset)
}

func (obj *setObject) size(*es.Agent) value.Value { return value.Number(float64(obj.data.size)) }

func (obj *setObject) symmetricDifference(c *es.Agent, args []value.Value) value.Value {
	other := getSetRecord(c, es.Argument(args, 0), "Set.prototype.symmetricDifference")
	keys := other.callKeys(c)
	result := obj.data.clone()
	eachKey(c, keys, func(k value.Value) bool {
		if obj.data.has(k) {
			result.remove(k)
		} else {
			result.set(k, noValue{})
		}
		return true
	})
	return newSet(c, result)
}

func (obj *setObject) union(c *es.Agent, args []value.Value) value.Value {
	other := getSetRecord(c, es.Argument(args, 0), "Set.prototype.union")
	keys := other.callKeys(c)
	result := obj.data.clone()
	eachKey(c, keys, func(k value.Value) bool {
		result.set(k, noValue{})
		return true
	})
	return newSet(c, result)
}

func (obj *setObject) values(c *es.Agent, _ []value.Value) value.Value {
	return createSetIterator(c, obj, iterateValues)
}

// Set Iterator Objects (24.2.6).

// createSetIterator is CreateSetIterator.
func createSetIterator(c *es.Agent, obj *setObject, kind iterationKind) value.Value {
	proto := c.Realm().Intrinsic(es.SetIteratorPrototype)
	return es.Create(c, proto, setIteratorKind, &setIteratorObject{cursor: obj.data.cursor(), kind: kind}).Value()
}

// setIteratorObject is a Set Iterator, whose cursor has no data once it is done.
type setIteratorObject struct {
	es.Object

	cursor keyedCursor[noValue]
	kind   iterationKind
}

var setIteratorKind = &es.ObjectKind{Name: "Set Iterator"}

// asSetIterator returns the Set Iterator in v, and false when v is none.
func asSetIterator(_ *es.Agent, v value.Value) (*setIteratorObject, bool) {
	return es.OfKind[setIteratorObject](v, setIteratorKind)
}

var setIteratorPrototypeBuiltin = es.BuiltinObject[*setIteratorObject]{
	Name:      "%SetIteratorPrototype%",
	Intrinsic: es.SetIteratorPrototype,
	Proto:     es.IteratorPrototype,
	This:      asSetIterator,
	What:      "a Set Iterator",
	Properties: []es.Property[*setIteratorObject]{
		{Name: "next", Method: (*setIteratorObject).next},
		{Symbol: value.SymbolToStringTag, Value: "Set Iterator", Attrs: es.ConfigurableOnly},
	},
}

func (iter *setIteratorObject) next(c *es.Agent, _ []value.Value) value.Value {
	var entry *keyedEntry[noValue]
	if iter.cursor.data != nil {
		entry = iter.cursor.next()
	}
	if entry == nil {
		iter.cursor.data = nil
		return es.CreateIteratorResultObject(c, value.Undefined(), true).Value()
	}
	result := entry.key
	if iter.kind == iterateEntries {
		result = es.CreateArrayFromList(c, []value.Value{entry.key, entry.key}).Value()
	}
	return es.CreateIteratorResultObject(c, result, false).Value()
}
