// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"math"
	"math/bits"
)

// The trigonometric functions of Math for an angle in radians. The multiple of a right angle nearest to it is taken off
// with more digits than a number holds. Keeps the digits that the functions of math lose near such a multiple.

const (
	rightAngleHigh   = 0x1.921fb54442d18p+0
	rightAngleMiddle = 0x1.1a62633145c07p-54
	rightAngleLow    = -0x1.f1976b7ed8fbcp-110
)

const (
	// From here on, rounding the count of right angles can leave a rest far beyond half a right angle.
	largeAngle   = 1 << 45
	smallTangent = 0x1p-20 // Below this, the first two terms of the series give all digits of a tangent.
)

func cosine(angle float64) float64 {
	if !isReduced(angle) {
		return math.Cos(angle)
	}
	quadrant, high, low := reduceAngle(angle)
	switch quadrant {
	case 0:
		return cosineOfRest(high, low)
	case 1:
		return -sineOfRest(high, low)
	case 2:
		return -cosineOfRest(high, low)
	}
	return sineOfRest(high, low)
}

// isReduced reports whether angle is brought nearer to zero before its sine, cosine or tangent is computed.
func isReduced(angle float64) bool {
	return math.Abs(angle) > math.Pi/4 && !math.IsInf(angle, 0)
}

// reduceAngle returns how many right angles it takes from angle, modulo 4, and what is left as a sum of two numbers.
func reduceAngle(angle float64) (int, float64, float64) {
	if math.Abs(angle) >= largeAngle {
		quadrant, high, low := reduceLargeAngle(math.Abs(angle))
		if angle < 0 {
			return -quadrant & 3, -high, -low
		}
		return quadrant, high, low
	}
	count := math.RoundToEven(angle * (2 / math.Pi))
	rest := math.FMA(-count, rightAngleHigh, angle) // Exact, as the result has no more bits than a number.
	taken := float64(count * rightAngleMiddle)      // Keeps Go from fusing it with the sums that take its rounding error.
	high := rest - taken
	added := high - rest
	low := rest - (high - added) - (taken + added) - math.FMA(count, rightAngleMiddle, -taken) - count*rightAngleLow
	sum := high + low
	return int(count) & 3, sum, low - (sum - high)
}

// reduceLargeAngle returns how many right angles a large positive angle holds, modulo 4, and what is left as a sum of
// two numbers (M. H. Payne and R. N. Hanek, Radian Reduction for Trigonometric Functions, 1983).
func reduceLargeAngle(angle float64) (int, float64, float64) {
	const (
		wordBits     = 64
		mantissaBits = 53
		spareBits    = wordBits - mantissaBits
		quadrantBits = 2
	)
	fraction, exp := math.Frexp(angle)
	mantissa := uint64(math.Ldexp(fraction, mantissaBits))
	// The bits of 2/pi before first give multiples of four right angles.
	first := exp - mantissaBits - quadrantBits + wordBits
	word, shift := first/wordBits, uint(first%wordBits)
	var digits [3]uint64
	for i := range digits {
		digits[i] = twoOverPi[word+i]<<shift | twoOverPi[word+i+1]>>(wordBits-shift)
	}
	middleCarry, _ := bits.Mul64(mantissa, digits[2])
	topCarry, middle := bits.Mul64(mantissa, digits[1])
	middle, carry := bits.Add64(middle, middleCarry, 0)
	top := mantissa*digits[0] + topCarry + carry

	quadrant := int(top >> (wordBits - quadrantBits))
	top, middle = top<<quadrantBits|middle>>(wordBits-quadrantBits), middle<<quadrantBits
	sign := float64(1)
	if top>>(wordBits-1) != 0 { // The next right angle is nearer.
		quadrant, sign = (quadrant+1)&3, -1
		var borrow uint64
		middle, borrow = bits.Sub64(0, middle, 0)
		top, _ = bits.Sub64(0, top, borrow)
	}
	zeros := bits.LeadingZeros64(top)
	top, middle = top<<zeros|middle>>(wordBits-zeros), middle<<zeros
	high := math.Ldexp(float64(top>>spareBits), -mantissaBits-zeros)
	low := math.Ldexp(float64(top<<mantissaBits|middle>>spareBits), -mantissaBits-wordBits-zeros)

	product := float64(high * rightAngleHigh) // Keeps Go from fusing it with the sums that take its rounding error.
	lost := math.FMA(high, rightAngleHigh, -product) + high*rightAngleMiddle + low*rightAngleHigh
	sum := product + lost
	return quadrant, sign * sum, sign * (lost - (sum - product))
}

// twoOverPi is the fraction bits of 2/pi after a word of zeros, as many as the largest number needs.
var twoOverPi = [...]uint64{
	0x0000000000000000, 0xa2f9836e4e441529, 0xfc2757d1f534ddc0, 0xdb6295993c439041,
	0xfe5163abdebbc561, 0xb7246e3a424dd2e0, 0x06492eea09d1921c, 0xfe1deb1cb129a73e,
	0xe88235f52ebb4484, 0xe99c7026b45f7e41, 0x3991d639835339f4, 0x9c845f8bbdf9283b,
	0x1ff897ffde05980f, 0xef2f118b5a0a6d1f, 0x6d367ecf27cb09b7, 0x4f463f669e5fea2d,
	0x7527bac7ebe5f17b, 0x3d0739f78a5292ea, 0x6bfb5fb11f8d5d08, 0x56033046fc7b6bab,
}

func cosineOfRest(high, low float64) float64 { return math.Cos(high) - low*high }

func sineOfRest(high, low float64) float64 { return math.Sin(high) + low*(1-high*high/2) }

func sine(angle float64) float64 {
	if !isReduced(angle) {
		return math.Sin(angle)
	}
	quadrant, high, low := reduceAngle(angle)
	switch quadrant {
	case 0:
		return sineOfRest(high, low)
	case 1:
		return cosineOfRest(high, low)
	case 2:
		return -sineOfRest(high, low)
	}
	return -cosineOfRest(high, low)
}

func tangent(angle float64) float64 {
	if !isReduced(angle) {
		return tangentOfRest(angle)
	}
	quadrant, high, low := reduceAngle(angle)
	slope := tangentOfRest(high)
	slope += low * (1 + slope*slope)
	if quadrant%2 != 0 {
		return -1 / slope
	}
	return slope
}

// tangentOfRest is math.Tan with the digits that it leaves out for a small angle.
func tangentOfRest(angle float64) float64 {
	if math.Abs(angle) < smallTangent {
		return angle + angle*angle*angle/3
	}
	return math.Tan(angle)
}
