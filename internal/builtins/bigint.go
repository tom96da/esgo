// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"math"
	"math/big"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// BigInt Objects (21.2).

// bigIntConstructor is the BigInt constructor. Its methods are the functions of BigInt.
type bigIntConstructor struct{}

// bigIntValue is the BigInt that the this value of a method of BigInt.prototype is or wraps.
type bigIntValue struct{ value.Value }

// thisBigIntValue is ThisBigIntValue, and returns false where that throws.
func thisBigIntValue(_ *es.Agent, v value.Value) (bigIntValue, bool) {
	p, ok := primitiveOf(v, value.KindBigInt)
	return bigIntValue{p}, ok
}

var bigIntBuiltin = es.BuiltinClass{
	Name: "BigInt",
	Constructor: &es.BuiltinConstructor[bigIntConstructor]{
		Intrinsic: es.BigIntConstructor,
		Length:    1,
		Construct: bigIntConstructor.construct,
		Properties: []es.Property[bigIntConstructor]{
			{Name: "asIntN", Length: 2, Method: bigIntConstructor.asIntN},
			{Name: "asUintN", Length: 2, Method: bigIntConstructor.asUintN},
			{Name: "prototype", Value: es.BigIntPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[bigIntValue]{
		Intrinsic: es.BigIntPrototype,
		This:      thisBigIntValue,
		What:      "a BigInt",
		Properties: []es.Property[bigIntValue]{
			{Name: "constructor", Value: es.BigIntConstructor},
			{Name: "toLocaleString", Method: bigIntValue.toLocaleString},
			{Name: "toString", Method: bigIntValue.toString},
			{Name: "valueOf", Method: bigIntValue.valueOf},
			{Symbol: value.SymbolToStringTag, Value: "BigInt", Attrs: es.ConfigurableOnly},
		},
	},
}

func (bigIntConstructor) construct(c *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget != nil {
		c.ThrowTypeError(es.QuoteName("BigInt") + " cannot be called with new")
	}
	prim := es.ToPrimitive(c, es.Argument(args, 0), es.HintNumber)
	if prim.IsNumber() {
		return value.FromBigInt(numberToBigInt(c, prim.Float()))
	}
	return value.FromBigInt(es.ToBigInt(c, prim))
}

// numberToBigInt is NumberToBigInt, which throws RangeError for a number that is not an integer.
func numberToBigInt(c *es.Agent, n float64) *big.Int {
	if n != math.Trunc(n) || math.IsInf(n, 0) {
		c.ThrowRangeError(es.NotA("", value.Number(n), "an integer"))
	}
	b, _ := new(big.Float).SetFloat64(n).Int(nil)
	return b
}

func (bigIntConstructor) asIntN(c *es.Agent, args []value.Value) value.Value {
	bits := es.ToIndex(c, es.Argument(args, 0), "the number of bits")
	x := es.ToBigInt(c, es.Argument(args, 1))
	if bits > float64(x.BitLen()) {
		return value.FromBigInt(x)
	}
	remainder := moduloPower(c, x, bits)
	if bits == 0 || remainder.Bit(int(bits)-1) == 0 {
		return value.FromBigInt(remainder)
	}
	modulus := new(big.Int).Lsh(big.NewInt(1), uint(bits))
	return value.FromBigInt(modulus.Sub(remainder, modulus))
}

// moduloPower returns x modulo 2^bits, and throws RangeError if it is longer than a BigInt may be.
func moduloPower(c *es.Agent, x *big.Int, bits float64) *big.Int {
	if x.Sign() >= 0 && bits >= float64(x.BitLen()) {
		return x
	}
	if bits > es.MaxBigIntBits {
		es.ThrowBigIntTooLarge(c)
	}
	mask := new(big.Int).Lsh(big.NewInt(1), uint(bits))
	mask.Sub(mask, big.NewInt(1))
	return mask.And(x, mask)
}

func (bigIntConstructor) asUintN(c *es.Agent, args []value.Value) value.Value {
	bits := es.ToIndex(c, es.Argument(args, 0), "the number of bits")
	return value.FromBigInt(moduloPower(c, es.ToBigInt(c, es.Argument(args, 1)), bits))
}

func (b bigIntValue) toLocaleString(c *es.Agent, _ []value.Value) value.Value {
	return es.ToString(c, b.Value).Value()
}

func (b bigIntValue) toString(c *es.Agent, args []value.Value) value.Value {
	return es.BigIntToString(c, b.BigInt(), toRadix(c, es.Argument(args, 0))).Value()
}

func (b bigIntValue) valueOf(_ *es.Agent, _ []value.Value) value.Value {
	return b.Value
}
