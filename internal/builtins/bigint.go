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

type bigIntPrototype struct{}

var bigIntBuiltin = es.BuiltinClass{
	Name: "BigInt",
	Constructor: &es.BuiltinConstructor[bigIntConstructor]{
		Intrinsic: es.BigIntConstructor,
		Length:    1,
		Construct: bigIntConstructor.construct,
		Properties: []es.Property[bigIntConstructor]{
			{Name: "prototype", Value: es.BigIntPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[bigIntPrototype]{
		Intrinsic: es.BigIntPrototype,
		Properties: []es.Property[bigIntPrototype]{
			{Name: "constructor", Value: es.BigIntConstructor},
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
