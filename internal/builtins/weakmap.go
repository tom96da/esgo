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
			{Symbol: value.SymbolToStringTag, Value: "WeakMap", Attrs: es.ConfigurableAttrs},
		},
	},
}

func (weakMapConstructor) construct(a *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget == nil {
		es.ThrowConstructorCall(a, "WeakMap")
	}
	proto := es.GetPrototypeFromConstructor(a, newTarget, es.WeakMapPrototype)
	obj := es.Create(a, proto, weakMapKind, &weakMapObject{})
	iterable := es.Argument(args, 0)
	if iterable.IsNullish() {
		return obj.Value()
	}
	adder := callable(a, obj.Get(a, keySet, obj.Value()), `the property "set" of the WeakMap`)
	addEntriesFromIterable(a, iterable, func(k, v value.Value) {
		es.Call(a, adder.Value(), obj.Value(), k, v)
	}, "the iterable of WeakMap", "an element of the iterable of WeakMap")
	return obj.Value()
}

func (obj *weakMapObject) delete(a *es.Agent, args []value.Value) value.Value {
	return value.Bool(obj.data.Delete(a, es.Argument(args, 0)))
}

func (obj *weakMapObject) get(a *es.Agent, args []value.Value) value.Value {
	if v, ok := obj.data.Get(a, es.Argument(args, 0)); ok {
		return v
	}
	return value.Undefined()
}

func (obj *weakMapObject) getOrInsert(a *es.Agent, args []value.Value) value.Value {
	k, v := es.Argument(args, 0), es.Argument(args, 1)
	requireWeakKey(a, k, "the key of WeakMap.prototype.getOrInsert")
	if present, ok := obj.data.Get(a, k); ok {
		return present
	}
	obj.data.Set(a, k, v)
	return v
}

func (obj *weakMapObject) getOrInsertComputed(a *es.Agent, args []value.Value) value.Value {
	k := es.Argument(args, 0)
	requireWeakKey(a, k, "the key of WeakMap.prototype.getOrInsertComputed")
	callback := callable(a, es.Argument(args, 1), "the callback of WeakMap.prototype.getOrInsertComputed")
	if present, ok := obj.data.Get(a, k); ok {
		return present
	}
	v := es.Call(a, callback.Value(), value.Undefined(), k)
	obj.data.Set(a, k, v)
	return v
}

func (obj *weakMapObject) has(a *es.Agent, args []value.Value) value.Value {
	_, ok := obj.data.Get(a, es.Argument(args, 0))
	return value.Bool(ok)
}

func (obj *weakMapObject) set(a *es.Agent, args []value.Value) value.Value {
	k := es.Argument(args, 0)
	requireWeakKey(a, k, "the key of WeakMap.prototype.set")
	obj.data.Set(a, k, es.Argument(args, 1))
	return obj.Value()
}
