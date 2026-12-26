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
func getSetRecord(a *es.Agent, arg value.Value, name string) setRecord {
	obj := es.ObjectOf(arg)
	if obj == nil {
		requireObject(a, arg, "the other of "+name) // Avoids joining a role for a check that passes.
	}
	size := es.ToNumber(a, obj.Get(a, keySize, arg))
	if math.IsNaN(size) {
		a.ThrowTypeError(`the property "size" of the other of ` + name + " is not a number")
	}
	size = es.ToIntegerOrInfinity(a, value.Number(size))
	if size < 0 {
		a.ThrowRangeError(`the property "size" of the other of ` + name + " is negative")
	}
	has := obj.Get(a, keyHas, arg)
	if !es.IsCallable(has) {
		callable(a, has, `the property "has" of the other of `+name) // Avoids joining a role for a check that passes.
	}
	keys := obj.Get(a, keyKeys, arg)
	if !es.IsCallable(keys) {
		callable(a, keys, `the property "keys" of the other of `+name) // Avoids joining a role for a check that passes.
	}
	return setRecord{setObject: arg, size: size, has: has, keys: keys}
}

// callHas returns what the has method says of v.
func (rec *setRecord) callHas(a *es.Agent, v value.Value) bool {
	a.Safepoint()
	return es.ToBoolean(es.Call(a, rec.has, rec.setObject, v))
}

// callKeys returns the iterator that the keys method returns.
func (rec *setRecord) callKeys(a *es.Agent) *es.IteratorRecord {
	return es.GetIteratorFromMethod(a, rec.setObject, rec.keys)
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
func newSet(a *es.Agent, data setData) value.Value {
	return es.Create(a, a.Realm().Intrinsic(es.SetPrototype), setKind, &setObject{data: data}).Value()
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
			{Symbol: value.SymbolToStringTag, Value: "Set", Attrs: es.ConfigurableAttrs},
		},
	},
}

func (setConstructor) construct(a *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget == nil {
		es.ThrowConstructorCall(a, "Set")
	}
	obj := es.Create(a, es.GetPrototypeFromConstructor(a, newTarget, es.SetPrototype), setKind, &setObject{})
	iterable := es.Argument(args, 0)
	if iterable.IsNullish() {
		return obj.Value()
	}
	adder := callable(a, obj.Get(a, keyAdd, obj.Value()), `the property "add" of the Set`)
	addValuesFromIterable(a, iterable, "the iterable of Set", func(v value.Value) {
		es.Call(a, adder.Value(), obj.Value(), v)
	})
	return obj.Value()
}

// addValuesFromIterable gives add each value of iterable, and closes the iterator when add throws.
func addValuesFromIterable(a *es.Agent, iterable value.Value, role string, add func(v value.Value)) {
	rec := es.GetIterator(a, iterable, es.IteratorSync, "", role)
	es.EachIteratorValue(a, rec, func(next value.Value, _ float64) bool {
		add(next)
		return true
	})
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

func (obj *setObject) difference(a *es.Agent, args []value.Value) value.Value {
	other := getSetRecord(a, es.Argument(args, 0), "Set.prototype.difference")
	result := obj.data.clone()
	if float64(obj.data.size) <= other.size {
		cursor := result.cursor()
		defer cursor.close()
		for entry := cursor.next(); entry != nil; entry = cursor.next() {
			if v := entry.key; other.callHas(a, v) {
				result.remove(v)
			}
		}
	} else {
		es.EachIteratorValue(a, other.callKeys(a), func(k value.Value, _ float64) bool {
			result.remove(k)
			return true
		})
	}
	return newSet(a, result)
}

func (obj *setObject) entries(a *es.Agent, _ []value.Value) value.Value {
	return createSetIterator(a, obj, iterateEntries)
}

func (obj *setObject) forEach(a *es.Agent, args []value.Value) value.Value {
	callback := callable(a, es.Argument(args, 0), "the callback of Set.prototype.forEach").Value()
	cursor := obj.data.cursor()
	defer cursor.close()
	for {
		a.Safepoint()
		entry := cursor.next()
		if entry == nil {
			return value.Undefined()
		}
		es.Call(a, callback, es.Argument(args, 1), entry.key, entry.key, obj.Value())
	}
}

func (obj *setObject) has(_ *es.Agent, args []value.Value) value.Value {
	return value.Bool(obj.data.has(es.Argument(args, 0)))
}

func (obj *setObject) intersection(a *es.Agent, args []value.Value) value.Value {
	other := getSetRecord(a, es.Argument(args, 0), "Set.prototype.intersection")
	var result setData
	if float64(obj.data.size) <= other.size {
		cursor := obj.data.cursor()
		defer cursor.close()
		for entry := cursor.next(); entry != nil; entry = cursor.next() {
			if v := entry.key; other.callHas(a, v) {
				result.set(v, noValue{})
			}
		}
	} else {
		es.EachIteratorValue(a, other.callKeys(a), func(k value.Value, _ float64) bool {
			if obj.data.has(k) {
				result.set(k, noValue{})
			}
			return true
		})
	}
	return newSet(a, result)
}

func (obj *setObject) isDisjointFrom(a *es.Agent, args []value.Value) value.Value {
	other := getSetRecord(a, es.Argument(args, 0), "Set.prototype.isDisjointFrom")
	if float64(obj.data.size) <= other.size {
		cursor := obj.data.cursor()
		defer cursor.close()
		for entry := cursor.next(); entry != nil; entry = cursor.next() {
			if other.callHas(a, entry.key) {
				return value.False()
			}
		}
		return value.True()
	}
	common := es.EachIteratorValue(a, other.callKeys(a), func(k value.Value, _ float64) bool { return !obj.data.has(k) })
	return value.Bool(!common)
}

func (obj *setObject) isSubsetOf(a *es.Agent, args []value.Value) value.Value {
	other := getSetRecord(a, es.Argument(args, 0), "Set.prototype.isSubsetOf")
	if float64(obj.data.size) > other.size {
		return value.False()
	}
	cursor := obj.data.cursor()
	defer cursor.close()
	for entry := cursor.next(); entry != nil; entry = cursor.next() {
		if !other.callHas(a, entry.key) {
			return value.False()
		}
	}
	return value.True()
}

func (obj *setObject) isSupersetOf(a *es.Agent, args []value.Value) value.Value {
	other := getSetRecord(a, es.Argument(args, 0), "Set.prototype.isSupersetOf")
	if float64(obj.data.size) < other.size {
		return value.False()
	}
	missing := es.EachIteratorValue(a, other.callKeys(a), func(k value.Value, _ float64) bool { return obj.data.has(k) })
	return value.Bool(!missing)
}

func (obj *setObject) size(*es.Agent) value.Value { return value.Number(float64(obj.data.size)) }

func (obj *setObject) symmetricDifference(a *es.Agent, args []value.Value) value.Value {
	other := getSetRecord(a, es.Argument(args, 0), "Set.prototype.symmetricDifference")
	keys := other.callKeys(a)
	result := obj.data.clone()
	es.EachIteratorValue(a, keys, func(k value.Value, _ float64) bool {
		if obj.data.has(k) {
			result.remove(k)
		} else {
			result.set(k, noValue{})
		}
		return true
	})
	return newSet(a, result)
}

func (obj *setObject) union(a *es.Agent, args []value.Value) value.Value {
	other := getSetRecord(a, es.Argument(args, 0), "Set.prototype.union")
	keys := other.callKeys(a)
	result := obj.data.clone()
	es.EachIteratorValue(a, keys, func(k value.Value, _ float64) bool {
		result.set(k, noValue{})
		return true
	})
	return newSet(a, result)
}

func (obj *setObject) values(a *es.Agent, _ []value.Value) value.Value {
	return createSetIterator(a, obj, iterateValues)
}

// Set Iterator Objects (24.2.6).

// createSetIterator is CreateSetIterator.
func createSetIterator(a *es.Agent, obj *setObject, kind iterationKind) value.Value {
	r := a.Realm()
	iter := &setIteratorObject{cursor: obj.data.cursor(), kind: kind, realm: r}
	return es.Create(a, r.Intrinsic(es.SetIteratorPrototype), setIteratorKind, iter).Value()
}

// setIteratorObject is a Set Iterator, whose cursor has no data once it is done.
type setIteratorObject struct {
	es.Object

	cursor keyedCursor[noValue]
	kind   iterationKind
	realm  *es.Realm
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
		{Symbol: value.SymbolToStringTag, Value: "Set Iterator", Attrs: es.ConfigurableAttrs},
	},
}

func (iter *setIteratorObject) next(a *es.Agent, _ []value.Value) value.Value {
	var entry *keyedEntry[noValue]
	if iter.cursor.data != nil {
		entry = iter.cursor.next()
	}
	if entry == nil {
		return es.CreateIteratorResultObject(a, value.Undefined(), true).Value()
	}
	if iter.realm == a.Realm() { // Avoids counting a call at each step in the realm where the iterator was made.
		return iter.step(a, entry)
	}
	saved := a.Enter(iter.realm, 1)
	step := iter.step(a, entry)
	a.Leave(saved, 1)
	return step
}

func (iter *setIteratorObject) step(a *es.Agent, entry *keyedEntry[noValue]) value.Value {
	result := entry.key
	if iter.kind == iterateEntries {
		result = es.CreateArrayFromList(a, []value.Value{entry.key, entry.key}).Value()
	}
	return es.CreateIteratorResultObject(a, result, false).Value()
}
