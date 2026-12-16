// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"math"
	"math/big"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Number Objects (21.1).

const (
	minRadix     = 2
	decimalRadix = 10
	maxRadix     = 36
)

// numberConstructor is the Number constructor. Its methods are the functions of Number.
type numberConstructor struct{}

// numberValue is the Number that the this value of a method of Number.prototype is or wraps.
type numberValue struct{ value.Value }

// thisNumberValue is ThisNumberValue, and returns false where that throws.
func thisNumberValue(_ *es.Agent, v value.Value) (numberValue, bool) {
	p, ok := primitiveOf(v, value.KindNumber)
	return numberValue{p}, ok
}

var numberBuiltin = es.BuiltinClass{
	Name: "Number",
	Constructor: &es.BuiltinConstructor[numberConstructor]{
		Intrinsic: es.NumberConstructor,
		Length:    1,
		Construct: numberConstructor.construct,
		Properties: []es.Property[numberConstructor]{
			{Name: "MAX_SAFE_INTEGER", Value: float64(value.MaxSafeInteger), Attrs: es.ConstantAttrs},
			{Name: "MAX_VALUE", Value: math.MaxFloat64, Attrs: es.ConstantAttrs},
			{Name: "prototype", Value: es.NumberPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[numberValue]{
		Intrinsic: es.NumberPrototype,
		New:       newNumberPrototype,
		This:      thisNumberValue,
		What:      "a Number",
		Properties: []es.Property[numberValue]{
			{Name: "constructor", Value: es.NumberConstructor},
			{Name: "toString", Length: 1, Method: numberValue.toString},
			{Name: "valueOf", Method: numberValue.valueOf},
		},
	},
}

func newNumberPrototype(c *es.Agent, proto *es.Object) *es.Object {
	return es.NewPrimitiveObject(c, proto, value.Number(0))
}

func (numberConstructor) construct(c *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	n := value.Number(0)
	if len(args) > 0 {
		n = es.ToNumeric(c, args[0])
		if n.IsBigInt() {
			f, _ := new(big.Float).SetInt(n.BigInt()).Float64()
			n = value.Number(f)
		}
	}
	if newTarget == nil {
		return n
	}
	proto := es.GetPrototypeFromConstructor(c, newTarget, es.NumberPrototype)
	return es.NewPrimitiveObject(c, proto, n).Value()
}

func (n numberValue) toString(c *es.Agent, args []value.Value) value.Value {
	x := n.Float()
	radix := float64(decimalRadix)
	if r := es.Argument(args, 0); !r.IsUndefined() {
		radix = es.ToIntegerOrInfinity(c, r)
	}
	if radix < minRadix || radix > maxRadix {
		c.ThrowRangeError("the radix must be an integer from 2 to 36")
	}
	return value.NumberToStringRadix(x, int(radix)).Value()
}

func (n numberValue) valueOf(_ *es.Agent, _ []value.Value) value.Value {
	return n.Value
}
