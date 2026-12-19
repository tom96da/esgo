// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// WeakMap Objects (24.3).

// weakMapObject is a WeakMap with its [[WeakMapData]].
type weakMapObject struct {
	es.Object

	data es.WeakCollection
}

var weakMapKind = &es.ObjectKind{Name: "WeakMap"}

// asWeakMap returns the WeakMap in v, and false when v is none.
func asWeakMap(_ *es.Agent, v value.Value) (*weakMapObject, bool) {
	return es.OfKind[weakMapObject](v, weakMapKind)
}

// weakMapConstructor is the WeakMap constructor.
type weakMapConstructor struct{}

var weakMapBuiltin = es.BuiltinClass{
	Name: "WeakMap",
	Constructor: &es.BuiltinConstructor[weakMapConstructor]{
		Intrinsic: es.WeakMapConstructor,
		Construct: weakMapConstructor.construct,
		Properties: []es.Property[weakMapConstructor]{
			{Name: "prototype", Value: es.WeakMapPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[*weakMapObject]{
		Intrinsic: es.WeakMapPrototype,
		This:      asWeakMap,
		What:      "a WeakMap",
		Properties: []es.Property[*weakMapObject]{
			{Name: "constructor", Value: es.WeakMapConstructor},
			{Name: "delete", Length: 1, Method: (*weakMapObject).delete},
			{Name: "get", Length: 1, Method: (*weakMapObject).get},
			{Name: "getOrInsert", Length: 2, Method: (*weakMapObject).getOrInsert},
			{Name: "getOrInsertComputed", Length: 2, Method: (*weakMapObject).getOrInsertComputed},
			{Name: "has", Length: 1, Method: (*weakMapObject).has},
			{Name: "set", Length: 2, Method: (*weakMapObject).set},
			{Symbol: value.SymbolToStringTag, Value: "WeakMap", Attrs: es.ConfigurableOnly},
		},
	},
}

func (weakMapConstructor) construct(c *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget == nil {
		c.ThrowTypeError(es.QuoteName("WeakMap") + " cannot be called without new")
	}
	proto := es.GetPrototypeFromConstructor(c, newTarget, es.WeakMapPrototype)
	obj := es.Create(c, proto, weakMapKind, &weakMapObject{})
	iterable := es.Argument(args, 0)
	if iterable.IsNullish() {
		return obj.Value()
	}
	adder := callable(c, obj.Get(c, keySet, obj.Value()), "the set method of the WeakMap")
	addEntriesFromIterable(c, iterable, func(k, v value.Value) { es.Call(c, adder.Value(), obj.Value(), k, v) })
	return obj.Value()
}

func (obj *weakMapObject) delete(c *es.Agent, args []value.Value) value.Value {
	return value.Bool(obj.data.Delete(c, es.Argument(args, 0)))
}

func (obj *weakMapObject) get(c *es.Agent, args []value.Value) value.Value {
	if v, ok := obj.data.Get(c, es.Argument(args, 0)); ok {
		return v
	}
	return value.Undefined()
}

func (obj *weakMapObject) getOrInsert(c *es.Agent, args []value.Value) value.Value {
	k, v := es.Argument(args, 0), es.Argument(args, 1)
	requireWeakKey(c, k, "the key of WeakMap.prototype.getOrInsert")
	if present, ok := obj.data.Get(c, k); ok {
		return present
	}
	obj.data.Set(c, k, v)
	return v
}

func (obj *weakMapObject) getOrInsertComputed(c *es.Agent, args []value.Value) value.Value {
	k := es.Argument(args, 0)
	requireWeakKey(c, k, "the key of WeakMap.prototype.getOrInsertComputed")
	callback := callable(c, es.Argument(args, 1), "the callback of WeakMap.prototype.getOrInsertComputed")
	if present, ok := obj.data.Get(c, k); ok {
		return present
	}
	v := es.Call(c, callback.Value(), value.Undefined(), k)
	obj.data.Set(c, k, v)
	return v
}

func (obj *weakMapObject) has(c *es.Agent, args []value.Value) value.Value {
	_, ok := obj.data.Get(c, es.Argument(args, 0))
	return value.Bool(ok)
}

func (obj *weakMapObject) set(c *es.Agent, args []value.Value) value.Value {
	k := es.Argument(args, 0)
	requireWeakKey(c, k, "the key of WeakMap.prototype.set")
	obj.data.Set(c, k, es.Argument(args, 1))
	return obj.Value()
}
