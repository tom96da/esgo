// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Boolean Objects (20.3).

// booleanConstructor is the Boolean constructor. Its methods are the functions of Boolean.
type booleanConstructor struct{}

// booleanValue is the Boolean that the this value of a method of Boolean.prototype is or wraps.
type booleanValue struct{ value.Value }

// thisBooleanValue is ThisBooleanValue, and returns false where that throws.
func thisBooleanValue(_ *es.Agent, v value.Value) (booleanValue, bool) {
	p, ok := primitiveOf(v, value.KindBoolean)
	return booleanValue{p}, ok
}

var booleanBuiltin = es.BuiltinClass{
	Name: "Boolean",
	Constructor: &es.BuiltinConstructor[booleanConstructor]{
		Intrinsic: es.BooleanConstructor,
		Length:    1,
		Construct: booleanConstructor.construct,
		Properties: []es.Property[booleanConstructor]{
			{Name: "prototype", Value: es.BooleanPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[booleanValue]{
		Intrinsic: es.BooleanPrototype,
		New:       newBooleanPrototype,
		This:      thisBooleanValue,
		What:      "a Boolean",
		Properties: []es.Property[booleanValue]{
			{Name: "constructor", Value: es.BooleanConstructor},
			{Name: "toString", Method: booleanValue.toString},
			{Name: "valueOf", Method: booleanValue.valueOf},
		},
	},
}

func newBooleanPrototype(c *es.Agent, proto *es.Object) *es.Object {
	return es.NewPrimitiveObject(c, proto, value.False())
}

func (booleanConstructor) construct(c *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	b := value.Bool(es.ToBoolean(es.Argument(args, 0)))
	if newTarget == nil {
		return b
	}
	proto := es.GetPrototypeFromConstructor(c, newTarget, es.BooleanPrototype)
	return es.NewPrimitiveObject(c, proto, b).Value()
}

func (b booleanValue) toString(_ *es.Agent, _ []value.Value) value.Value {
	if b.IsTrue() {
		return goValue("true")
	}
	return goValue("false")
}

func (b booleanValue) valueOf(_ *es.Agent, _ []value.Value) value.Value {
	return b.Value
}
