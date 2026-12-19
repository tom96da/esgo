// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package value

import "math"

// The natural logarithm and the exponential function, each from a table and a short series, with more digits than a
// number holds. Avoids the functions of math, which lose digits and overflow early.
//
// A conversion to float64 rounds a product. Keeps Go from fusing it with the sums that take its rounding error,
// which it does on some processors.

const (
	smallestNormal = 0x1p-1022 // The smallest number with all the bits of its mantissa.
	tableBits      = 7
	tableSize      = 1 << tableBits
	intervalBits   = mantissaBits - 1 - tableBits
	firstRest      = 0x3fe6<<48 + 1<<44 // The bits of the least rest, which put 1 in the middle of an interval.
)

// Exp returns the exponential function of n.
func Exp(n float64) float64 {
	const limit = 800 // Beyond the logarithms of all numbers.
	if !(math.Abs(n) < limit) {
		return math.Exp(n)
	}
	power, exp := exponential(n, 0)
	return power.scale(exp)
}

// Log returns the natural logarithm of n.
func Log(n float64) float64 {
	if !(n > 0) || math.IsInf(n, 1) {
		return math.Log(n)
	}
	return logarithm(n).high
}

// Log10 returns the logarithm of n to base 10.
func Log10(n float64) float64 {
	if !(n > 0) || math.IsInf(n, 1) {
		return math.Log(n)
	}
	return logarithm(n).times(doubled{high: log10EHigh, low: log10ELow}).high
}

// Log2 returns the logarithm of n to base 2.
func Log2(n float64) float64 {
	if !(n > 0) || math.IsInf(n, 1) {
		return math.Log(n)
	}
	return logarithm(n).times(doubled{high: log2EHigh, low: log2ELow}).high
}

// logarithm returns the natural logarithm of a positive finite n.
func logarithm(n float64) doubled {
	bits := math.Float64bits(n)
	if n < smallestNormal {
		bits = math.Float64bits(n*exactIntegerTop) - mantissaBits<<(mantissaBits-1)
	}
	// The product of rest and 2^exp is n.
	offset := bits - firstRest
	//nolint:gosec // an offset that wraps to a negative integer is what gives a number below firstRest its exponent
	exp := float64(int64(offset) >> (mantissaBits - 1))
	rest := math.Float64frombits(firstRest + offset&(1<<(mantissaBits-1)-1))
	entry := &logTable[offset>>intervalBits%tableSize]
	product := float64(rest * entry.inverse)
	lost := math.FMA(rest, entry.inverse, -product)
	r := product - 1 + lost
	rLow := lost - (r - (product - 1))

	// The logarithm of 1 + r is r - r^2/2 + tail. What rounding takes from each sum goes into low.
	tail := r * r * r * (1.0/3 + r*(-1.0/4+r*(1.0/5+r*(-1.0/6+r*(1.0/7+r*(-1.0/8+r/9))))))
	start := exp*ln2High + entry.high
	sum := start + r
	minusHalf := -r / 2 //nolint:mnd // a half
	square := float64(minusHalf * r)
	high := sum + square
	low := start - sum + r + (exp*ln2Low + entry.low) + math.FMA(minusHalf, r, -square) + (sum - high + square) +
		(rLow - r*rLow) + tail
	log := high + low
	return doubled{high: log, low: high - log + low}
}

// exponential returns the exponential function of x + xLow as a number to scale by a power of 2.
func exponential(x, xLow float64) (doubled, int) {
	const toInteger = 0x1.8p52 // Its sum with a number has no bits for a fraction.
	steps := x*(1/(stepHigh+stepLow)) + toInteger
	steps -= toInteger
	n := int(steps)
	r := math.FMA(-steps, stepLow, math.FMA(-steps, stepHigh, x)) + xLow
	entry := &expTable[uint(n)%tableSize]
	square := r * r
	above := entry.low + r + square*(1.0/2+r/6) + square*square*(1.0/24+r/120+square/720)
	return doubled{high: entry.high, low: entry.high * above}, n >> tableBits
}

// doubled is a number of twice the precision of a float64, the sum of high and of what rounding took from it.
type doubled struct{ high, low float64 }

func (a doubled) times(b doubled) doubled {
	product := float64(a.high * b.high)
	rest := math.FMA(a.high, b.high, -product) + a.high*b.low + a.low*b.high
	high := product + rest
	return doubled{high: high, low: rest - (high - product)}
}

func (a doubled) squared() doubled {
	product := float64(a.high * a.high)
	rest := math.FMA(a.high, a.high, -product) + (a.high+a.high)*a.low
	high := product + rest
	return doubled{high: high, low: rest - (high - product)}
}

func (a doubled) reciprocal() doubled {
	quotient := 1 / a.high
	return doubled{high: quotient, low: quotient * (math.FMA(-quotient, a.high, 1) - quotient*a.low)}
}

// scale returns the number nearest a 2^exp, where the magnitude of a is from 1/2 to 2.
func (a doubled) scale(exp int) float64 {
	const bias = 1023
	sum := a.high + a.low
	switch {
	case exp >= minNormalExponent && exp < bias:
		return sum * math.Float64frombits(uint64(exp+bias)<<(mantissaBits-1)) // Avoids a call per power.
	case exp >= minNormalExponent, exp == minNormalExponent-1 && math.Abs(sum) >= 1, exp < minExponent-mantissaBits:
		return math.Ldexp(sum, exp)
	}
	// Keeps a result with fewer bits from being rounded twice. The sum with top has its last bit where the smallest
	// number has its only one.
	top := math.Copysign(math.Ldexp(1, minExponent-exp+mantissaBits-1), a.high)
	onTop := top + a.high
	return math.Copysign(math.Ldexp(onTop+(top-onTop+a.high+a.low)-top, exp), a.high)
}
