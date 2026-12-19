// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"math"
	"math/bits"
	"math/rand/v2"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// The Math Object (21.3).

// mathFunctions has the functions of Math as its methods.
type mathFunctions struct{}

var mathBuiltin = es.BuiltinObject[mathFunctions]{
	Name:      "Math",
	Intrinsic: es.Math,
	Properties: []es.Property[mathFunctions]{
		{Name: "E", Value: math.E, Attrs: es.ConstantAttrs},
		{Name: "LN10", Value: math.Ln10, Attrs: es.ConstantAttrs},
		{Name: "LN2", Value: math.Ln2, Attrs: es.ConstantAttrs},
		{Name: "LOG10E", Value: math.Log10E, Attrs: es.ConstantAttrs},
		{Name: "LOG2E", Value: math.Log2E, Attrs: es.ConstantAttrs},
		{Name: "PI", Value: math.Pi, Attrs: es.ConstantAttrs},
		{Name: "SQRT1_2", Value: math.Sqrt2 / 2, Attrs: es.ConstantAttrs},
		{Name: "SQRT2", Value: math.Sqrt2, Attrs: es.ConstantAttrs},
		{Symbol: value.SymbolToStringTag, Value: "Math", Attrs: es.ConfigurableOnly},
		{Name: "abs", Length: 1, Method: mathFunctions.abs},
		{Name: "acos", Length: 1, Method: mathFunctions.acos},
		{Name: "acosh", Length: 1, Method: mathFunctions.acosh},
		{Name: "asin", Length: 1, Method: mathFunctions.asin},
		{Name: "asinh", Length: 1, Method: mathFunctions.asinh},
		{Name: "atan", Length: 1, Method: mathFunctions.atan},
		{Name: "atanh", Length: 1, Method: mathFunctions.atanh},
		{Name: "atan2", Length: 2, Method: mathFunctions.atan2},
		{Name: "cbrt", Length: 1, Method: mathFunctions.cbrt},
		{Name: "ceil", Length: 1, Method: mathFunctions.ceil},
		{Name: "clz32", Length: 1, Method: mathFunctions.clz32},
		{Name: "cos", Length: 1, Method: mathFunctions.cos},
		{Name: "cosh", Length: 1, Method: mathFunctions.cosh},
		{Name: "exp", Length: 1, Method: mathFunctions.exp},
		{Name: "expm1", Length: 1, Method: mathFunctions.expm1},
		{Name: "floor", Length: 1, Method: mathFunctions.floor},
		{Name: "fround", Length: 1, Method: mathFunctions.fround},
		{Name: "f16round", Length: 1, Method: mathFunctions.f16round},
		{Name: "hypot", Length: 2, Method: mathFunctions.hypot},
		{Name: "imul", Length: 2, Method: mathFunctions.imul},
		{Name: "log", Length: 1, Method: mathFunctions.log},
		{Name: "log1p", Length: 1, Method: mathFunctions.log1p},
		{Name: "log10", Length: 1, Method: mathFunctions.log10},
		{Name: "log2", Length: 1, Method: mathFunctions.log2},
		{Name: "max", Length: 2, Method: mathFunctions.max},
		{Name: "min", Length: 2, Method: mathFunctions.min},
		{Name: "pow", Length: 2, Method: mathFunctions.pow},
		{Name: "random", Method: mathFunctions.random},
		{Name: "round", Length: 1, Method: mathFunctions.round},
		{Name: "sign", Length: 1, Method: mathFunctions.sign},
		{Name: "sin", Length: 1, Method: mathFunctions.sin},
		{Name: "sinh", Length: 1, Method: mathFunctions.sinh},
		{Name: "sqrt", Length: 1, Method: mathFunctions.sqrt},
		{Name: "sumPrecise", Length: 1, Method: mathFunctions.sumPrecise},
		{Name: "tan", Length: 1, Method: mathFunctions.tan},
		{Name: "tanh", Length: 1, Method: mathFunctions.tanh},
		{Name: "trunc", Length: 1, Method: mathFunctions.trunc},
	},
}

// numberArgument returns the first argument as a Number.
func numberArgument(c *es.Agent, args []value.Value) float64 {
	return es.ToNumber(c, es.Argument(args, 0))
}

func (mathFunctions) abs(c *es.Agent, args []value.Value) value.Value {
	return value.Number(math.Abs(numberArgument(c, args)))
}

func (mathFunctions) acos(c *es.Agent, args []value.Value) value.Value {
	n := numberArgument(c, args)
	half := math.Atan2(math.Sqrt(1-n), math.Sqrt(1+n)) // Keeps the digits that math.Acos loses near 1.
	return value.Number(2 * half)
}

func (mathFunctions) acosh(c *es.Agent, args []value.Value) value.Value {
	return value.Number(math.Acosh(numberArgument(c, args)))
}

func (mathFunctions) asin(c *es.Agent, args []value.Value) value.Value {
	n := numberArgument(c, args)
	angle := math.Atan2(math.Abs(n), math.Sqrt((1-n)*(1+n))) // Keeps the digits that math.Asin loses near 1.
	return value.Number(math.Copysign(angle, n))
}

func (mathFunctions) asinh(c *es.Agent, args []value.Value) value.Value {
	return value.Number(math.Asinh(numberArgument(c, args)))
}

func (mathFunctions) atan(c *es.Agent, args []value.Value) value.Value {
	return value.Number(math.Atan(numberArgument(c, args)))
}

func (mathFunctions) atanh(c *es.Agent, args []value.Value) value.Value {
	return value.Number(math.Atanh(numberArgument(c, args)))
}

func (mathFunctions) atan2(c *es.Agent, args []value.Value) value.Value {
	y := es.ToNumber(c, es.Argument(args, 0))
	angle := math.Atan2(y, es.ToNumber(c, es.Argument(args, 1)))
	return value.Number(math.Copysign(angle, y)) // Restores the sign that math.Atan2 loses when y/x is too small.
}

func (mathFunctions) cbrt(c *es.Agent, args []value.Value) value.Value {
	return value.Number(math.Cbrt(numberArgument(c, args)))
}

func (mathFunctions) ceil(c *es.Agent, args []value.Value) value.Value {
	return value.Number(math.Ceil(numberArgument(c, args)))
}

func (mathFunctions) clz32(c *es.Agent, args []value.Value) value.Value {
	return value.Number(float64(bits.LeadingZeros32(value.ToUint32(numberArgument(c, args)))))
}

func (mathFunctions) cos(c *es.Agent, args []value.Value) value.Value {
	return value.Number(cosine(numberArgument(c, args)))
}

// largeHyperbolic is far above where cosh and sinh become half of an exponential function.
const largeHyperbolic = 700

func (mathFunctions) cosh(c *es.Agent, args []value.Value) value.Value {
	n := numberArgument(c, args)
	if math.Abs(n) < largeHyperbolic {
		return value.Number(math.Cosh(n))
	}
	root := value.Exp(math.Abs(n) / 2) // Keeps the exponential function from overflowing before its half does.
	return value.Number(root / 2 * root)
}

func (mathFunctions) exp(c *es.Agent, args []value.Value) value.Value {
	return value.Number(value.Exp(numberArgument(c, args)))
}

func (mathFunctions) expm1(c *es.Agent, args []value.Value) value.Value {
	const withoutOne = 64 // From here on, the one is less than the last digit of the result.
	n := numberArgument(c, args)
	if n >= withoutOne {
		return value.Number(value.Exp(n)) // Keeps the largest result, for which math.Expm1 gives Infinity.
	}
	return value.Number(math.Expm1(n))
}

func (mathFunctions) floor(c *es.Agent, args []value.Value) value.Value {
	return value.Number(math.Floor(numberArgument(c, args)))
}

func (mathFunctions) fround(c *es.Agent, args []value.Value) value.Value {
	return value.Number(float64(float32(numberArgument(c, args))))
}

const (
	float16Digits   = 11 // The bits of the mantissa of a binary16 number.
	float16Smallest = -24
	float16Overflow = 0x1p16
)

func (mathFunctions) f16round(c *es.Agent, args []value.Value) value.Value {
	n := numberArgument(c, args)
	if n == 0 || !isFinite(n) {
		return value.Number(n)
	}
	_, exp := math.Frexp(n)
	unit := math.Ldexp(1, max(exp-float16Digits, float16Smallest))
	rounded := math.RoundToEven(n/unit) * unit
	if math.Abs(rounded) >= float16Overflow {
		return value.Number(math.Copysign(math.Inf(1), n))
	}
	return value.Number(math.Copysign(rounded, n))
}

func (mathFunctions) hypot(c *es.Agent, args []value.Value) value.Value {
	numbers := make([]float64, len(args))
	largest := float64(0)
	for i, arg := range args {
		c.Safepoint()
		numbers[i] = math.Abs(es.ToNumber(c, arg))
		largest = max(largest, numbers[i])
	}
	for _, n := range numbers {
		if math.IsInf(n, 1) {
			return value.Number(math.Inf(1))
		}
	}
	if largest == 0 || math.IsNaN(largest) {
		return value.Number(largest)
	}
	// Scaled by a power of 2, so that no square overflows or vanishes. The rest is what rounding takes from the sum.
	_, exp := math.Frexp(largest)
	sum, rest := float64(0), float64(0)
	for _, n := range numbers {
		n = math.Ldexp(n, -exp)
		square := float64(n * n) // Keeps Go from fusing it with the sums that take its rounding error.
		next := sum + square
		bigger, smaller := max(sum, square), min(sum, square)
		rest += math.FMA(n, n, -square) + (smaller - (next - bigger))
		sum = next
	}
	return value.Number(math.Ldexp(math.Sqrt(sum+rest), exp))
}

func (mathFunctions) imul(c *es.Agent, args []value.Value) value.Value {
	x := value.ToInt32(es.ToNumber(c, es.Argument(args, 0)))
	return value.Number(float64(x * value.ToInt32(es.ToNumber(c, es.Argument(args, 1)))))
}

func (mathFunctions) log(c *es.Agent, args []value.Value) value.Value {
	return value.Number(value.Log(numberArgument(c, args)))
}

func (mathFunctions) log1p(c *es.Agent, args []value.Value) value.Value {
	return value.Number(math.Log1p(numberArgument(c, args)))
}

func (mathFunctions) log10(c *es.Agent, args []value.Value) value.Value {
	return value.Number(value.Log10(numberArgument(c, args)))
}

func (mathFunctions) log2(c *es.Agent, args []value.Value) value.Value {
	return value.Number(value.Log2(numberArgument(c, args)))
}

func (mathFunctions) max(c *es.Agent, args []value.Value) value.Value {
	highest := math.Inf(-1)
	for _, arg := range args {
		c.Safepoint()
		highest = max(highest, es.ToNumber(c, arg))
	}
	return value.Number(highest)
}

func (mathFunctions) min(c *es.Agent, args []value.Value) value.Value {
	lowest := math.Inf(1)
	for _, arg := range args {
		c.Safepoint()
		lowest = min(lowest, es.ToNumber(c, arg))
	}
	return value.Number(lowest)
}

func (mathFunctions) pow(c *es.Agent, args []value.Value) value.Value {
	base := es.ToNumber(c, es.Argument(args, 0))
	return value.Number(value.NumberExponentiate(base, es.ToNumber(c, es.Argument(args, 1))))
}

func (mathFunctions) random(*es.Agent, []value.Value) value.Value {
	return value.Number(rand.Float64()) //nolint:gosec // the specification asks for no secure numbers
}

func (mathFunctions) round(c *es.Agent, args []value.Value) value.Value {
	n := numberArgument(c, args)
	rounded := math.Floor(n)
	if n-rounded >= 1.0/2 {
		rounded++
	}
	return value.Number(math.Copysign(rounded, n))
}

func (mathFunctions) sign(c *es.Agent, args []value.Value) value.Value {
	n := numberArgument(c, args)
	if n == 0 || math.IsNaN(n) {
		return value.Number(n)
	}
	return value.Number(math.Copysign(1, n))
}

func (mathFunctions) sin(c *es.Agent, args []value.Value) value.Value {
	return value.Number(sine(numberArgument(c, args)))
}

func (mathFunctions) sinh(c *es.Agent, args []value.Value) value.Value {
	n := numberArgument(c, args)
	if math.Abs(n) < largeHyperbolic {
		return value.Number(math.Sinh(n))
	}
	root := value.Exp(math.Abs(n) / 2) // Keeps the exponential function from overflowing before its half does.
	return value.Number(math.Copysign(root/2*root, n))
}

func (mathFunctions) sqrt(c *es.Agent, args []value.Value) value.Value {
	return value.Number(math.Sqrt(numberArgument(c, args)))
}

func (mathFunctions) sumPrecise(c *es.Agent, args []value.Value) value.Value {
	items := es.RequireObjectCoercible(c, es.Argument(args, 0), "")
	rec := es.GetIterator(c, items, es.IteratorSync, "")
	var sum value.ExactSum
	for count := float64(0); ; count++ {
		c.Safepoint()
		next, ok := es.IteratorStepValue(c, rec)
		switch {
		case !ok:
			return value.Number(sum.Float64())
		case count >= value.MaxSafeInteger:
			es.IteratorCloseOnThrow(c, rec)
			c.ThrowRangeError("too many numbers to add")
		case !next.IsNumber():
			es.IteratorCloseOnThrow(c, rec)
			c.ThrowTypeError(es.NotA("the item to add", next, "a Number"))
		}
		sum.Add(next.Float())
	}
}

func (mathFunctions) tan(c *es.Agent, args []value.Value) value.Value {
	return value.Number(tangent(numberArgument(c, args)))
}

func (mathFunctions) tanh(c *es.Agent, args []value.Value) value.Value {
	return value.Number(math.Tanh(numberArgument(c, args)))
}

func (mathFunctions) trunc(c *es.Agent, args []value.Value) value.Value {
	return value.Number(math.Trunc(numberArgument(c, args)))
}
