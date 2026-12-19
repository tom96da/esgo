// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"math"
	"math/big"
	"strconv"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Number Objects (21.1).

const (
	minRadix     = 2
	decimalRadix = 10
	maxRadix     = 36
)

// maxFormatDigits is the most digits that a format of a number can be asked for.
const maxFormatDigits = 100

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
			{Name: "EPSILON", Value: 0x1p-52, Attrs: es.ConstantAttrs},
			{Name: "isFinite", Length: 1, Method: numberConstructor.isFinite},
			{Name: "isInteger", Length: 1, Method: numberConstructor.isInteger},
			{Name: "isNaN", Length: 1, Method: numberConstructor.isNaN},
			{Name: "isSafeInteger", Length: 1, Method: numberConstructor.isSafeInteger},
			{Name: "MAX_SAFE_INTEGER", Value: float64(value.MaxSafeInteger), Attrs: es.ConstantAttrs},
			{Name: "MAX_VALUE", Value: math.MaxFloat64, Attrs: es.ConstantAttrs},
			{Name: "MIN_SAFE_INTEGER", Value: float64(-value.MaxSafeInteger), Attrs: es.ConstantAttrs},
			{Name: "MIN_VALUE", Value: math.SmallestNonzeroFloat64, Attrs: es.ConstantAttrs},
			{Name: "NaN", Value: es.NaNValue, Attrs: es.ConstantAttrs},
			{Name: "NEGATIVE_INFINITY", Value: es.NegativeInfinityValue, Attrs: es.ConstantAttrs},
			{Name: "parseFloat", Value: es.ParseFloat},
			{Name: "parseInt", Value: es.ParseInt},
			{Name: "POSITIVE_INFINITY", Value: es.InfinityValue, Attrs: es.ConstantAttrs},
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
			{Name: "toExponential", Length: 1, Method: numberValue.toExponential},
			{Name: "toFixed", Length: 1, Method: numberValue.toFixed},
			{Name: "toLocaleString", Method: numberValue.toLocaleString},
			{Name: "toPrecision", Length: 1, Method: numberValue.toPrecision},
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

func (numberConstructor) isFinite(_ *es.Agent, args []value.Value) value.Value {
	v := es.Argument(args, 0)
	return value.Bool(v.IsNumber() && isFinite(v.Float()))
}

func (numberConstructor) isInteger(_ *es.Agent, args []value.Value) value.Value {
	return value.Bool(isIntegralNumber(es.Argument(args, 0)))
}

// isIntegralNumber reports whether v is an integral Number.
func isIntegralNumber(v value.Value) bool {
	return v.IsNumber() && isFinite(v.Float()) && math.Trunc(v.Float()) == v.Float()
}

func (numberConstructor) isNaN(_ *es.Agent, args []value.Value) value.Value {
	v := es.Argument(args, 0)
	return value.Bool(v.IsNumber() && math.IsNaN(v.Float()))
}

func (numberConstructor) isSafeInteger(_ *es.Agent, args []value.Value) value.Value {
	v := es.Argument(args, 0)
	return value.Bool(isIntegralNumber(v) && math.Abs(v.Float()) <= value.MaxSafeInteger)
}

func (n numberValue) toExponential(c *es.Agent, args []value.Value) value.Value {
	fractionDigits := es.Argument(args, 0)
	count := es.ToIntegerOrInfinity(c, fractionDigits)
	if !isFinite(n.Float()) {
		return value.NumberToString(n.Float()).Value()
	}
	requireDigits(c, count, 0)
	if fractionDigits.IsUndefined() {
		count = -1
	}
	return goValue(value.ToExponential(n.Float(), int(count)))
}

// requireDigits throws RangeError unless count is from least to the most digits that a format can be asked for.
func requireDigits(c *es.Agent, count, least float64) {
	if count < least || count > maxFormatDigits {
		c.ThrowRangeError("the number of digits must be from " + strconv.Itoa(int(least)) + " to " +
			strconv.Itoa(maxFormatDigits))
	}
}

func (n numberValue) toFixed(c *es.Agent, args []value.Value) value.Value {
	count := es.ToIntegerOrInfinity(c, es.Argument(args, 0))
	requireDigits(c, count, 0)
	if !isFinite(n.Float()) {
		return value.NumberToString(n.Float()).Value()
	}
	return goValue(value.ToFixed(n.Float(), int(count)))
}

func (n numberValue) toLocaleString(_ *es.Agent, _ []value.Value) value.Value {
	return value.NumberToString(n.Float()).Value()
}

func (n numberValue) toPrecision(c *es.Agent, args []value.Value) value.Value {
	precision := es.Argument(args, 0)
	if precision.IsUndefined() {
		return value.NumberToString(n.Float()).Value()
	}
	count := es.ToIntegerOrInfinity(c, precision)
	if !isFinite(n.Float()) {
		return value.NumberToString(n.Float()).Value()
	}
	requireDigits(c, count, 1)
	return goValue(value.ToPrecision(n.Float(), int(count)))
}

func (n numberValue) toString(c *es.Agent, args []value.Value) value.Value {
	return value.NumberToStringRadix(n.Float(), toRadix(c, es.Argument(args, 0))).Value()
}

// toRadix returns the radix that the argument v of a toString method asks for, and throws RangeError for one that is
// not from 2 to 36.
func toRadix(c *es.Agent, v value.Value) int {
	if v.IsUndefined() {
		return decimalRadix
	}
	radix := es.ToIntegerOrInfinity(c, v)
	if radix < minRadix || radix > maxRadix {
		c.ThrowRangeError("the radix must be an integer from 2 to 36")
	}
	return int(radix)
}

func (n numberValue) valueOf(_ *es.Agent, _ []value.Value) value.Value {
	return n.Value
}
