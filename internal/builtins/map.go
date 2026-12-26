// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Map Objects (24.1).

// mapObject is a Map with its [[MapData]].
type mapObject struct {
	es.Object

	data keyedCollection[value.Value]
}

var keySet = value.KeyFromGo("set")

var mapKind = &es.ObjectKind{Name: "Map"}

// asMap returns the Map in v, and false when v is none.
func asMap(_ *es.Agent, v value.Value) (*mapObject, bool) {
	return es.OfKind[mapObject](v, mapKind)
}

// mapConstructor is the Map constructor. Its methods are the functions of Map, with the this value that they need.
type mapConstructor struct{ this value.Value }

func asMapConstructor(_ *es.Agent, v value.Value) (mapConstructor, bool) {
	return mapConstructor{v}, true
}

var mapBuiltin = es.BuiltinClass{
	Name: "Map",
	Constructor: &es.BuiltinConstructor[mapConstructor]{
		Intrinsic: es.MapConstructor,
		This:      asMapConstructor,
		Construct: mapConstructor.construct,
		Properties: []es.Property[mapConstructor]{
			{Name: "groupBy", Length: 2, Method: mapConstructor.groupBy},
			{Name: "prototype", Value: es.MapPrototype, Attrs: es.ConstantAttrs},
			{Symbol: value.SymbolSpecies, Getter: mapConstructor.species},
		},
	},
	Prototype: &es.BuiltinObject[*mapObject]{
		Intrinsic: es.MapPrototype,
		This:      asMap,
		What:      "a Map",
		Properties: []es.Property[*mapObject]{
			{Name: "clear", Method: (*mapObject).clear},
			{Name: "constructor", Value: es.MapConstructor},
			{Name: "delete", Length: 1, Method: (*mapObject).delete},
			{Name: "entries", Method: (*mapObject).entries},
			{Name: "forEach", Length: 1, Method: (*mapObject).forEach},
			{Name: "get", Length: 1, Method: (*mapObject).get},
			{Name: "getOrInsert", Length: 2, Method: (*mapObject).getOrInsert},
			{Name: "getOrInsertComputed", Length: 2, Method: (*mapObject).getOrInsertComputed},
			{Name: "has", Length: 1, Method: (*mapObject).has},
			{Name: "keys", Method: (*mapObject).keys},
			{Name: "set", Length: 2, Method: (*mapObject).set},
			{Name: "size", Getter: (*mapObject).size},
			{Name: "values", Method: (*mapObject).values},
			{Symbol: value.SymbolIterator, Value: es.SameAs("entries")},
			{Symbol: value.SymbolToStringTag, Value: "Map", Attrs: es.ConfigurableAttrs},
		},
	},
}

func (mapConstructor) construct(a *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget == nil {
		es.ThrowConstructorCall(a, "Map")
	}
	proto := es.GetPrototypeFromConstructor(a, newTarget, es.MapPrototype)
	obj := es.Create(a, proto, mapKind, &mapObject{})
	iterable := es.Argument(args, 0)
	if iterable.IsNullish() {
		return obj.Value()
	}
	adder := callable(a, obj.Get(a, keySet, obj.Value()), `the property "set" of the Map`)
	addEntriesFromIterable(a, iterable, func(k, v value.Value) {
		es.Call(a, adder.Value(), obj.Value(), k, v)
	}, "the iterable of Map", "an element of the iterable of Map")
	return obj.Value()
}

// addEntriesFromIterable is AddEntriesFromIterable, which gives each key with its value to add.
func addEntriesFromIterable(a *es.Agent, iterable value.Value, add func(k, v value.Value), role, elementRole string) {
	rec := es.GetIterator(a, iterable, es.IteratorSync, "", role)
	es.EachIteratorValue(a, rec, func(next value.Value, _ float64) bool {
		entry := requireObject(a, next, elementRole)
		k := entry.Get(a, value.IndexKey(0), next)
		add(k, entry.Get(a, value.IndexKey(1), next))
		return true
	})
}

func (mapConstructor) groupBy(a *es.Agent, args []value.Value) value.Value {
	var groups keyedCollection[[]value.Value]
	es.GroupBy(a, es.Argument(args, 0), es.Argument(args, 1), func(k, v value.Value) {
		if i, hash := groups.find(k); i >= 0 {
			groups.entries[i].value = append(groups.entries[i].value, v)
		} else {
			groups.add(k, hash, []value.Value{v})
		}
	}, "the items of Map.groupBy", "the callback of Map.groupBy")
	obj := es.Create(a, a.Realm().Intrinsic(es.MapPrototype), mapKind, &mapObject{})
	for _, group := range groups.entries {
		obj.data.set(group.key, es.CreateArrayFromList(a, group.value).Value())
	}
	return obj.Value()
}

func (ctor mapConstructor) species(*es.Agent) value.Value { return ctor.this }

func (obj *mapObject) clear(*es.Agent, []value.Value) value.Value {
	obj.data.clear()
	return value.Undefined()
}

func (obj *mapObject) delete(_ *es.Agent, args []value.Value) value.Value {
	return value.Bool(obj.data.remove(es.Argument(args, 0)))
}

func (obj *mapObject) entries(a *es.Agent, _ []value.Value) value.Value {
	return createMapIterator(a, obj, iterateEntries)
}

func (obj *mapObject) forEach(a *es.Agent, args []value.Value) value.Value {
	callback := callable(a, es.Argument(args, 0), "the callback of Map.prototype.forEach").Value()
	cursor := obj.data.cursor()
	defer cursor.close()
	for {
		a.Safepoint()
		entry := cursor.next()
		if entry == nil {
			return value.Undefined()
		}
		es.Call(a, callback, es.Argument(args, 1), entry.value, entry.key, obj.Value())
	}
}

func (obj *mapObject) get(_ *es.Agent, args []value.Value) value.Value {
	if i, _ := obj.data.find(es.Argument(args, 0)); i >= 0 {
		return obj.data.entries[i].value
	}
	return value.Undefined()
}

func (obj *mapObject) getOrInsert(_ *es.Agent, args []value.Value) value.Value {
	k, v := es.Argument(args, 0), es.Argument(args, 1)
	i, hash := obj.data.find(k)
	if i >= 0 {
		return obj.data.entries[i].value
	}
	obj.data.add(k, hash, v)
	return v
}

func (obj *mapObject) getOrInsertComputed(a *es.Agent, args []value.Value) value.Value {
	callback := callable(a, es.Argument(args, 1), "the callback of Map.prototype.getOrInsertComputed")
	k := canonicalizeKeyedCollectionKey(es.Argument(args, 0))
	if i, _ := obj.data.find(k); i >= 0 {
		return obj.data.entries[i].value
	}
	v := es.Call(a, callback.Value(), value.Undefined(), k)
	obj.data.set(k, v)
	return v
}

func (obj *mapObject) has(_ *es.Agent, args []value.Value) value.Value {
	return value.Bool(obj.data.has(es.Argument(args, 0)))
}

func (obj *mapObject) keys(a *es.Agent, _ []value.Value) value.Value {
	return createMapIterator(a, obj, iterateKeys)
}

func (obj *mapObject) set(_ *es.Agent, args []value.Value) value.Value {
	obj.data.set(es.Argument(args, 0), es.Argument(args, 1))
	return obj.Value()
}

func (obj *mapObject) size(*es.Agent) value.Value { return value.Number(float64(obj.data.size)) }

func (obj *mapObject) values(a *es.Agent, _ []value.Value) value.Value {
	return createMapIterator(a, obj, iterateValues)
}

// Map Iterator Objects (24.1.5).

// createMapIterator is CreateMapIterator.
func createMapIterator(a *es.Agent, obj *mapObject, kind iterationKind) value.Value {
	r := a.Realm()
	iter := &mapIteratorObject{cursor: obj.data.cursor(), kind: kind, realm: r}
	return es.Create(a, r.Intrinsic(es.MapIteratorPrototype), mapIteratorKind, iter).Value()
}

// mapIteratorObject is a Map Iterator, whose cursor has no data once it is done.
type mapIteratorObject struct {
	es.Object

	cursor keyedCursor[value.Value]
	kind   iterationKind
	realm  *es.Realm
}

var mapIteratorKind = &es.ObjectKind{Name: "Map Iterator"}

// asMapIterator returns the Map Iterator in v, and false when v is none.
func asMapIterator(_ *es.Agent, v value.Value) (*mapIteratorObject, bool) {
	return es.OfKind[mapIteratorObject](v, mapIteratorKind)
}

var mapIteratorPrototypeBuiltin = es.BuiltinObject[*mapIteratorObject]{
	Name:      "%MapIteratorPrototype%",
	Intrinsic: es.MapIteratorPrototype,
	Proto:     es.IteratorPrototype,
	This:      asMapIterator,
	What:      "a Map Iterator",
	Properties: []es.Property[*mapIteratorObject]{
		{Name: "next", Method: (*mapIteratorObject).next},
		{Symbol: value.SymbolToStringTag, Value: "Map Iterator", Attrs: es.ConfigurableAttrs},
	},
}

func (iter *mapIteratorObject) next(a *es.Agent, _ []value.Value) value.Value {
	var entry *keyedEntry[value.Value]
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

func (iter *mapIteratorObject) step(a *es.Agent, entry *keyedEntry[value.Value]) value.Value {
	var result value.Value
	switch iter.kind {
	case iterateKeys:
		result = entry.key
	case iterateValues:
		result = entry.value
	case iterateEntries:
		result = es.CreateArrayFromList(a, []value.Value{entry.key, entry.value}).Value()
	}
	return es.CreateIteratorResultObject(a, result, false).Value()
}
