// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package value

import "math"

const (
	maxMultiplied    = 1 << 7  // Up to here, repeated multiplication takes no longer than a logarithm.
	maxExactExponent = 1 << 32 // Below this, the rounding errors of repeated squaring stay far below the result.

	minNormalExponent = -1021 // From here on, a number from 1/2 on times 2 to this power has all its bits.
)

// NumberExponentiate is Number::exponentiate. A power with an integer exponent below 2^32 is the number nearest the
// exact one, and any other is off by little more than half a unit in the last place. Avoids math.Pow, whose error grows
// with the exponent.
func NumberExponentiate(base, exponent float64) float64 {
	switch {
	case exponent == 2: //nolint:mnd // a square
		return base * base
	case exponent == 1.0/2 && base > 0:
		return math.Sqrt(base)
	case math.IsNaN(exponent), math.IsInf(exponent, 0) && math.Abs(base) == 1:
		return math.NaN()
	}
	const int64Limit = 1 << 63
	n := int64(exponent)
	isInteger := math.Abs(exponent) < int64Limit && float64(n) == exponent
	if isInteger && n >= -maxMultiplied && n <= maxMultiplied {
		if power, ok := multipliedPower(base, n); ok {
			return power
		}
	}
	switch {
	case base == 0, math.IsNaN(base), math.IsInf(base, 0), math.IsInf(exponent, 0), base < 0 && !isInteger:
		return math.Pow(base, exponent)
	case isInteger:
		return integerPower(base, n)
	}
	power, exp, _ := logarithmicPower(base, exponent)
	return power.scale(exp)
}

// multipliedPower returns base to the power n, and false when a step may have left the range of exact errors.
func multipliedPower(base float64, n int64) (float64, bool) {
	const lowest, highest = 0x1p-900, 0x1p1000
	square, power := doubled{high: base}, doubled{high: 1}
	for k := max(n, -n); ; square = square.squared() {
		if k&1 != 0 {
			power = power.times(square)
		}
		if k >>= 1; k == 0 {
			break
		}
	}
	if size := math.Abs(power.high); !(size > lowest && size < highest) {
		return 0, false
	}
	if n < 0 {
		power = power.reciprocal()
		return power.high + power.low, true
	}
	return power.high, true
}

// integerPower returns base to the power n, for any finite base but 0.
func integerPower(base float64, n int64) float64 {
	power, exp, relativeError := logarithmicPower(math.Abs(base), float64(n))
	doubt := float64(power.high * relativeError) // Keeps the product from being fused with a sum.
	isDoubtful := power.high+(power.low-doubt) != power.high+(power.low+doubt)
	if (isDoubtful || exp < minNormalExponent) && n > -maxExactExponent && n < maxExactExponent {
		return exactPower(base, n)
	}
	result := power.scale(exp)
	if base < 0 && n&1 != 0 {
		return -result
	}
	return result
}

// logarithmicPower returns base to the power exponent, for a positive finite base, as a number and the power of 2 to
// scale it by, and a bound of its relative error.
func logarithmicPower(base, exponent float64) (doubled, int, float64) {
	const (
		overflow      = 800  // Beyond the logarithms of all numbers.
		overflowScale = 3000 // Beyond the exponents of all numbers.
	)
	// The rounding errors of the exponential function add up to less than the first, and those of the logarithm to less
	// than the second times the result.
	const (
		exponentialError = 0x1p-59
		logarithmError   = 0x1p-65
	)
	logBase := logarithm(base)
	x := float64(exponent * logBase.high) // Keeps the product from being fused with a sum.
	if math.Abs(x) >= overflow {
		return doubled{high: 1}, int(math.Copysign(overflowScale, x)), 0
	}
	// Keeps the product from being fused with a sum.
	xLow := float64(exponent*logBase.low) + math.FMA(exponent, logBase.high, -x)
	power, exp := exponential(x, xLow)
	// Keeps the product from being fused with a sum.
	return power, exp, exponentialError + float64(math.Abs(x)*logarithmError)
}

// exactPower returns base to the power n by repeated multiplication, for any finite base but 0.
func exactPower(base float64, n int64) float64 {
	fraction, exp := math.Frexp(base)
	// Scaled by powers of 2, so that no step overflows.
	square, squareExp := doubled{high: fraction}, exp
	power, powerExp := doubled{high: 1}, 0
	for k := max(n, -n); ; square, squareExp = square.squared(), squareExp+squareExp {
		if math.Abs(square.high) < 1.0/2 {
			square, squareExp = doubled{2 * square.high, 2 * square.low}, squareExp-1
		}
		if k&1 != 0 {
			power, powerExp = power.times(square), powerExp+squareExp
			if math.Abs(power.high) < 1.0/2 {
				power, powerExp = doubled{2 * power.high, 2 * power.low}, powerExp-1
			}
		}
		if k >>= 1; k == 0 {
			break
		}
	}
	if n < 0 {
		power, powerExp = power.reciprocal(), -powerExp
	}
	return power.scale(powerExp)
}
