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
			{Symbol: value.SymbolToStringTag, Value: "Map", Attrs: es.ConfigurableOnly},
		},
	},
}

func (mapConstructor) construct(c *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget == nil {
		c.ThrowTypeError(es.QuoteName("Map") + " cannot be called without new")
	}
	proto := es.GetPrototypeFromConstructor(c, newTarget, es.MapPrototype)
	obj := es.Create(c, proto, mapKind, &mapObject{})
	iterable := es.Argument(args, 0)
	if iterable.IsNullish() {
		return obj.Value()
	}
	adder := callable(c, obj.Get(c, keySet, obj.Value()), "the set method of the Map")
	addEntriesFromIterable(c, iterable, func(k, v value.Value) { es.Call(c, adder.Value(), obj.Value(), k, v) })
	return obj.Value()
}

// addEntriesFromIterable is AddEntriesFromIterable, which gives each key with its value to add.
func addEntriesFromIterable(c *es.Agent, iterable value.Value, add func(k, v value.Value)) {
	rec := es.GetIterator(c, iterable, es.IteratorSync, "")
	for {
		c.Safepoint()
		next, ok := es.IteratorStepValue(c, rec)
		if !ok {
			return
		}
		thrown := c.Catch(func() {
			entry := requireObject(c, next, "the entry")
			k := entry.Get(c, value.IndexKey(0), next)
			add(k, entry.Get(c, value.IndexKey(1), next))
		})
		if thrown != nil {
			es.IteratorCloseOnThrow(c, rec)
			c.Throw(thrown.Value)
		}
	}
}

func (mapConstructor) groupBy(c *es.Agent, args []value.Value) value.Value {
	var groups keyedCollection[[]value.Value]
	es.GroupBy(c, es.Argument(args, 0), es.Argument(args, 1), "Map.groupBy", func(k, v value.Value) {
		if i, hash := groups.find(k); i >= 0 {
			groups.entries[i].value = append(groups.entries[i].value, v)
		} else {
			groups.add(k, hash, []value.Value{v})
		}
	})
	obj := es.Create(c, c.Realm().Intrinsic(es.MapPrototype), mapKind, &mapObject{})
	for _, group := range groups.entries {
		obj.data.set(group.key, es.CreateArrayFromList(c, group.value).Value())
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

func (obj *mapObject) entries(c *es.Agent, _ []value.Value) value.Value {
	return createMapIterator(c, obj, iterateEntries)
}

func (obj *mapObject) forEach(c *es.Agent, args []value.Value) value.Value {
	callback := callable(c, es.Argument(args, 0), "the callback of Map.prototype.forEach").Value()
	cursor := obj.data.cursor()
	for {
		c.Safepoint()
		entry := cursor.next()
		if entry == nil {
			return value.Undefined()
		}
		es.Call(c, callback, es.Argument(args, 1), entry.value, entry.key, obj.Value())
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

func (obj *mapObject) getOrInsertComputed(c *es.Agent, args []value.Value) value.Value {
	callback := callable(c, es.Argument(args, 1), "the callback of Map.prototype.getOrInsertComputed")
	k := canonicalizeKeyedCollectionKey(es.Argument(args, 0))
	if i, _ := obj.data.find(k); i >= 0 {
		return obj.data.entries[i].value
	}
	v := es.Call(c, callback.Value(), value.Undefined(), k)
	obj.data.set(k, v)
	return v
}

func (obj *mapObject) has(_ *es.Agent, args []value.Value) value.Value {
	return value.Bool(obj.data.has(es.Argument(args, 0)))
}

func (obj *mapObject) keys(c *es.Agent, _ []value.Value) value.Value {
	return createMapIterator(c, obj, iterateKeys)
}

func (obj *mapObject) set(_ *es.Agent, args []value.Value) value.Value {
	obj.data.set(es.Argument(args, 0), es.Argument(args, 1))
	return obj.Value()
}

func (obj *mapObject) size(*es.Agent) value.Value { return value.Number(float64(obj.data.size)) }

func (obj *mapObject) values(c *es.Agent, _ []value.Value) value.Value {
	return createMapIterator(c, obj, iterateValues)
}

// Map Iterator Objects (24.1.5).

// createMapIterator is CreateMapIterator.
func createMapIterator(c *es.Agent, obj *mapObject, kind iterationKind) value.Value {
	proto := c.Realm().Intrinsic(es.MapIteratorPrototype)
	return es.Create(c, proto, mapIteratorKind, &mapIteratorObject{cursor: obj.data.cursor(), kind: kind}).Value()
}

// mapIteratorObject is a Map Iterator, whose cursor has no data once it is done.
type mapIteratorObject struct {
	es.Object

	cursor keyedCursor[value.Value]
	kind   iterationKind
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
		{Symbol: value.SymbolToStringTag, Value: "Map Iterator", Attrs: es.ConfigurableOnly},
	},
}

func (iter *mapIteratorObject) next(c *es.Agent, _ []value.Value) value.Value {
	var entry *keyedEntry[value.Value]
	if iter.cursor.data != nil {
		entry = iter.cursor.next()
	}
	if entry == nil {
		iter.cursor.data = nil
		return es.CreateIteratorResultObject(c, value.Undefined(), true).Value()
	}
	var result value.Value
	switch iter.kind {
	case iterateKeys:
		result = entry.key
	case iterateValues:
		result = entry.value
	case iterateEntries:
		result = es.CreateArrayFromList(c, []value.Value{entry.key, entry.value}).Value()
	}
	return es.CreateIteratorResultObject(c, result, false).Value()
}
