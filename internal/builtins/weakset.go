// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// WeakSet Objects (24.4).

// weakSetObject is a WeakSet with its [[WeakSetData]].
type weakSetObject struct {
	es.Object

	data es.WeakCollection
}

var weakSetKind = &es.ObjectKind{Name: "WeakSet"}

// asWeakSet returns the WeakSet in v, and false when v is none.
func asWeakSet(_ *es.Agent, v value.Value) (*weakSetObject, bool) {
	return es.OfKind[weakSetObject](v, weakSetKind)
}

// weakSetConstructor is the WeakSet constructor.
type weakSetConstructor struct{}

var weakSetBuiltin = es.BuiltinClass{
	Name: "WeakSet",
	Constructor: &es.BuiltinConstructor[weakSetConstructor]{
		Intrinsic: es.WeakSetConstructor,
		Construct: weakSetConstructor.construct,
		Properties: []es.Property[weakSetConstructor]{
			{Name: "prototype", Value: es.WeakSetPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[*weakSetObject]{
		Intrinsic: es.WeakSetPrototype,
		This:      asWeakSet,
		What:      "a WeakSet",
		Properties: []es.Property[*weakSetObject]{
			{Name: "add", Length: 1, Method: (*weakSetObject).add},
			{Name: "constructor", Value: es.WeakSetConstructor},
			{Name: "delete", Length: 1, Method: (*weakSetObject).delete},
			{Name: "has", Length: 1, Method: (*weakSetObject).has},
			{Symbol: value.SymbolToStringTag, Value: "WeakSet", Attrs: es.ConfigurableOnly},
		},
	},
}

func (weakSetConstructor) construct(c *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget == nil {
		c.ThrowTypeError(es.QuoteName("WeakSet") + " cannot be called without new")
	}
	proto := es.GetPrototypeFromConstructor(c, newTarget, es.WeakSetPrototype)
	obj := es.Create(c, proto, weakSetKind, &weakSetObject{})
	iterable := es.Argument(args, 0)
	if iterable.IsNullish() {
		return obj.Value()
	}
	adder := callable(c, obj.Get(c, keyAdd, obj.Value()), "the add method of the WeakSet")
	addValuesFromIterable(c, iterable, func(v value.Value) { es.Call(c, adder.Value(), obj.Value(), v) })
	return obj.Value()
}

func (obj *weakSetObject) add(c *es.Agent, args []value.Value) value.Value {
	v := es.Argument(args, 0)
	requireWeakKey(c, v, "the value of WeakSet.prototype.add")
	obj.data.Set(c, v, value.Undefined())
	return obj.Value()
}

func (obj *weakSetObject) delete(c *es.Agent, args []value.Value) value.Value {
	return value.Bool(obj.data.Delete(c, es.Argument(args, 0)))
}

func (obj *weakSetObject) has(c *es.Agent, args []value.Value) value.Value {
	_, ok := obj.data.Get(c, es.Argument(args, 0))
	return value.Bool(ok)
}
