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

// numberPrototype is the Number that the this value of a method of Number.prototype is or wraps.
type numberPrototype struct{ value.Value }

// thisNumberValue is ThisNumberValue, and returns false where that throws.
func thisNumberValue(_ *es.Agent, v value.Value) (numberPrototype, bool) {
	p, ok := primitiveOf(v, value.KindNumber)
	return numberPrototype{p}, ok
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
	Prototype: &es.BuiltinObject[numberPrototype]{
		Intrinsic: es.NumberPrototype,
		New:       newNumberPrototype,
		This:      thisNumberValue,
		What:      "a Number",
		Properties: []es.Property[numberPrototype]{
			{Name: "constructor", Value: es.NumberConstructor},
			{Name: "toExponential", Length: 1, Method: numberPrototype.toExponential},
			{Name: "toFixed", Length: 1, Method: numberPrototype.toFixed},
			{Name: "toLocaleString", Method: numberPrototype.toLocaleString},
			{Name: "toPrecision", Length: 1, Method: numberPrototype.toPrecision},
			{Name: "toString", Length: 1, Method: numberPrototype.toString},
			{Name: "valueOf", Method: numberPrototype.valueOf},
		},
	},
}

func newNumberPrototype(a *es.Agent, proto *es.Object) *es.Object {
	return es.NewPrimitiveObject(a, proto, value.Number(0))
}

func (numberConstructor) construct(a *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	n := value.Number(0)
	if len(args) > 0 {
		n = es.ToNumeric(a, args[0])
		if n.IsBigInt() {
			b := n.BigInt()
			f := math.Inf(b.Sign())
			if b.BitLen() <= value.MaxIntegerBits { // Avoids copying every bit of a BigInt that no finite number reaches.
				f, _ = new(big.Float).SetInt(b).Float64()
			}
			n = value.Number(f)
		}
	}
	if newTarget == nil {
		return n
	}
	proto := es.GetPrototypeFromConstructor(a, newTarget, es.NumberPrototype)
	return es.NewPrimitiveObject(a, proto, n).Value()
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

func (n numberPrototype) toExponential(a *es.Agent, args []value.Value) value.Value {
	fractionDigits := es.Argument(args, 0)
	count := es.ToIntegerOrInfinity(a, fractionDigits)
	if !isFinite(n.Float()) {
		return value.NumberToString(n.Float()).Value()
	}
	requireDigits(a, count, 0, "the fraction digits of Number.prototype.toExponential")
	if fractionDigits.IsUndefined() {
		count = -1
	}
	return goValue(value.ToExponential(n.Float(), int(count)))
}

// requireDigits throws RangeError unless count is from least to the most digits that a format can be asked for.
func requireDigits(a *es.Agent, count, least float64, role string) {
	if count < least || count > maxFormatDigits {
		a.ThrowRangeError(role + " must be from " + strconv.Itoa(int(least)) + " to " +
			strconv.Itoa(maxFormatDigits))
	}
}

func (n numberPrototype) toFixed(a *es.Agent, args []value.Value) value.Value {
	count := es.ToIntegerOrInfinity(a, es.Argument(args, 0))
	requireDigits(a, count, 0, "the fraction digits of Number.prototype.toFixed")
	if !isFinite(n.Float()) {
		return value.NumberToString(n.Float()).Value()
	}
	return goValue(value.ToFixed(n.Float(), int(count)))
}

func (n numberPrototype) toLocaleString(_ *es.Agent, _ []value.Value) value.Value {
	return value.NumberToString(n.Float()).Value()
}

func (n numberPrototype) toPrecision(a *es.Agent, args []value.Value) value.Value {
	precision := es.Argument(args, 0)
	if precision.IsUndefined() {
		return value.NumberToString(n.Float()).Value()
	}
	count := es.ToIntegerOrInfinity(a, precision)
	if !isFinite(n.Float()) {
		return value.NumberToString(n.Float()).Value()
	}
	requireDigits(a, count, 1, "the precision of Number.prototype.toPrecision")
	return goValue(value.ToPrecision(n.Float(), int(count)))
}

func (n numberPrototype) toString(a *es.Agent, args []value.Value) value.Value {
	radix := toRadix(a, es.Argument(args, 0), "the radix of Number.prototype.toString")
	return value.NumberToStringRadix(n.Float(), radix).Value()
}

// toRadix returns the radix that the argument v of a toString method asks for, and throws RangeError for one that is
// not from 2 to 36.
func toRadix(a *es.Agent, v value.Value, role string) int {
	if v.IsUndefined() {
		return decimalRadix
	}
	radix := es.ToIntegerOrInfinity(a, v)
	if radix < minRadix || radix > maxRadix {
		a.ThrowRangeError(role + " must be an integer from 2 to 36")
	}
	return int(radix)
}

func (n numberPrototype) valueOf(_ *es.Agent, _ []value.Value) value.Value {
	return n.Value
}
