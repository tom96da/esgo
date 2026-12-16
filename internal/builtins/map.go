// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"hash/maphash"
	"math"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Map Objects (24.1).

// mapObject is a Map with its [[MapData]], the entries in insertion order. An entry is found through the hash of a key
// that has contents, a string or a BigInt, and through the normalized key of any other.
type mapObject struct {
	es.Object

	data   []mapEntry
	index  map[any]int
	hashes map[uint32]int // The last entry of each hash, counted from 1.
}

type mapEntry struct {
	key, value value.Value
	before     int // The entry before with the same hash, counted from 1, and 0 for none.
}

var keySet = value.KeyFromGo("set")

var mapKind = &es.ObjectKind{Name: "Map"}

// asMap returns the Map in v, and false when v is none.
func asMap(_ *es.Agent, v value.Value) (*mapObject, bool) {
	return es.OfKind[mapObject](v, mapKind)
}

// Go map keys for the values that SameValueZero equates, apart from those that Go compares as SameValueZero does.
type (
	nanKey       struct{}
	undefinedKey struct{}
	nullKey      struct{}
)

// bigintSeed keeps a program from choosing BigInts whose hashes collide.
var bigintSeed = maphash.MakeSeed()

// mapConstructor is the Map constructor. Its methods are the functions of Map.
type mapConstructor struct{}

var mapBuiltin = es.BuiltinClass{
	Name: "Map",
	Constructor: &es.BuiltinConstructor[mapConstructor]{
		Intrinsic: es.MapConstructor,
		Construct: mapConstructor.construct,
		Properties: []es.Property[mapConstructor]{
			{Name: "prototype", Value: es.MapPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[*mapObject]{
		Intrinsic: es.MapPrototype,
		This:      asMap,
		What:      "a Map",
		Properties: []es.Property[*mapObject]{
			{Name: "constructor", Value: es.MapConstructor},
			{Name: "entries", Method: (*mapObject).entries},
			{Name: "get", Length: 1, Method: (*mapObject).get},
			{Name: "set", Length: 2, Method: (*mapObject).set},
			{Name: "size", Getter: (*mapObject).size},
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
	obj := es.Create(c, proto, mapKind, &mapObject{index: map[any]int{}, hashes: map[uint32]int{}})
	iterable := es.Argument(args, 0)
	if iterable.IsNullish() {
		return obj.Value()
	}
	adder := callable(c, obj.Get(c, keySet, obj.Value()), "the set method of the Map")
	addEntriesFromIterable(c, &obj.Object, iterable, adder.Value())
	return obj.Value()
}

// addEntriesFromIterable is AddEntriesFromIterable.
func addEntriesFromIterable(c *es.Agent, target *es.Object, iterable, adder value.Value) {
	rec := es.GetIterator(c, iterable, es.IteratorSync, "")
	for {
		c.Safepoint()
		next, ok := es.IteratorStepValue(c, rec)
		if !ok {
			return
		}
		if thrown := c.Catch(func() { addEntry(c, target, next, adder) }); thrown != nil {
			es.IteratorCloseOnThrow(c, rec)
			c.Throw(thrown.Value)
		}
	}
}

// addEntry adds the entry next of an iterable to target through adder, as the steps of AddEntriesFromIterable that
// close the iterator on a throw do.
func addEntry(c *es.Agent, target *es.Object, next, adder value.Value) {
	entry := es.ObjectOf(next)
	if entry == nil {
		c.ThrowTypeError(es.NotA("the entry", next, "an object"))
	}
	k := entry.Get(c, value.IndexKey(0), next)
	v := entry.Get(c, value.IndexKey(1), next)
	es.Call(c, adder, target.Value(), k, v)
}

// normalizedKey returns the Go map key of k, which is the same for keys that SameValueZero equates.
func normalizedKey(k value.Value) any {
	switch k.Kind() {
	case value.KindNumber:
		if math.IsNaN(k.Float()) {
			return nanKey{}
		}
		return k.Float() + 0
	case value.KindSymbol:
		return k.Symbol()
	case value.KindObject:
		return es.ObjectOf(k)
	case value.KindBoolean:
		return k.IsTrue()
	case value.KindNull:
		return nullKey{}
	case value.KindUndefined, value.KindString, value.KindBigInt, value.KindHole, value.KindUninitialized,
		value.KindInternal:
	}
	return undefinedKey{}
}

// contentHash returns the hash of a string or a BigInt, and false for any other value.
func contentHash(k value.Value) (uint32, bool) {
	switch {
	case k.IsString():
		return k.Str().Hash(), true
	case k.IsBigInt():
		var hash maphash.Hash
		hash.SetSeed(bigintSeed)
		for _, word := range k.BigInt().Bits() {
			maphash.WriteComparable(&hash, word)
		}
		return uint32(hash.Sum64() & math.MaxUint32), true
	}
	return 0, false
}

// find returns the index of the entry with the key k, and -1 when there is none.
func (obj *mapObject) find(k value.Value) int {
	hash, ok := contentHash(k)
	if !ok {
		if i, ok := obj.index[normalizedKey(k)]; ok {
			return i
		}
		return -1
	}
	i := obj.hashes[hash] - 1
	for i >= 0 && !value.SameValueZero(obj.data[i].key, k) {
		i = obj.data[i].before - 1
	}
	return i
}

func (obj *mapObject) entries(c *es.Agent, _ []value.Value) value.Value {
	proto := c.Realm().Intrinsic(es.MapIteratorPrototype)
	iter := es.Create(c, proto, mapIteratorKind, &mapIteratorObject{source: obj})
	return iter.Value()
}

func (obj *mapObject) get(_ *es.Agent, args []value.Value) value.Value {
	if i := obj.find(es.Argument(args, 0)); i >= 0 {
		return obj.data[i].value
	}
	return value.Undefined()
}

func (obj *mapObject) set(_ *es.Agent, args []value.Value) value.Value {
	k, val := es.Argument(args, 0), es.Argument(args, 1)
	if i := obj.find(k); i >= 0 {
		obj.data[i].value = val
		return obj.Value()
	}
	if k.IsNumber() {
		k = value.Number(k.Float() + 0)
	}
	entry := mapEntry{key: k, value: val}
	if hash, ok := contentHash(k); ok {
		entry.before = obj.hashes[hash]
		obj.hashes[hash] = len(obj.data) + 1
	} else {
		obj.index[normalizedKey(k)] = len(obj.data)
	}
	obj.data = append(obj.data, entry)
	return obj.Value()
}

func (obj *mapObject) size(_ *es.Agent) value.Value {
	return value.Number(float64(len(obj.data)))
}

// Map Iterator Objects (24.1.5).

// mapIteratorObject is a Map Iterator over the entries of source, which is nil once the iterator is done.
type mapIteratorObject struct {
	es.Object

	source *mapObject
	index  int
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
	if iter.source == nil || iter.index >= len(iter.source.data) {
		iter.source = nil
		return es.CreateIteratorResultObject(c, value.Undefined(), true).Value()
	}
	entry := iter.source.data[iter.index]
	iter.index++
	pair := es.CreateArrayFromList(c, []value.Value{entry.key, entry.value})
	return es.CreateIteratorResultObject(c, pair.Value(), false).Value()
}
