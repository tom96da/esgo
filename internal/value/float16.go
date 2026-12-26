// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package value

import "math"

const (
	float16Mantissa = 10      // The stored bits of the mantissa of a binary16 number.
	float16Bias     = 15      // What the stored exponent of a binary16 number has more than the exponent.
	float16Infinity = 0x7C00  // The bits of infinity.
	float16NaN      = 0x7E00  // The bits of a NaN.
	float16Sign     = 0x8000  // The bit of the sign.
	float16Overflow = 65520   // The least number that rounds to infinity.
	float16Least    = 0x1p-24 // The least number above zero.
	float64Mantissa = 52      // The stored bits of the mantissa of a binary64 number.
	float64Bias     = 1023    // What the stored exponent of a binary64 number has more than the exponent.
	signShift       = 48      // The bits from the sign of a binary16 number to that of a binary64 number.
)

// Float16Bits returns the binary16 number nearest to f, rounding ties to even.
func Float16Bits(f float64) uint16 {
	const implicitBit = 1 << float64Mantissa
	bits := math.Float64bits(f)
	sign := uint16(bits >> signShift & float16Sign)
	size := math.Abs(f)
	switch {
	case math.IsNaN(f):
		return float16NaN
	case size >= float16Overflow:
		return sign | float16Infinity
	case size < float16Least/2:
		return sign
	}
	exp := int(math.Float64bits(size)>>float64Mantissa) - float64Bias
	mantissa := bits&(implicitBit-1) | implicitBit
	shift := float64Mantissa - float16Mantissa
	if exp <= -float16Bias { // A subnormal number has the exponent of the least normal one.
		shift += 1 - float16Bias - exp
		exp = 1 - float16Bias
	}
	rounded, rest, half := mantissa>>shift, mantissa&(1<<shift-1), uint64(1)<<(shift-1)
	if rest > half || rest == half && rounded&1 == 1 {
		rounded++
	}
	// The leading bit of the mantissa adds the one that the exponent lacks, and a carry of the rounding goes there too.
	exponent := uint64(exp + float16Bias - 1) //nolint:gosec // from 0 to 29
	return sign | uint16((exponent<<float16Mantissa+rounded)&math.MaxUint16)
}

// Float16FromBits returns a NaN for every NaN.
func Float16FromBits(b uint16) float64 {
	const exponentMask, mantissaMask = 0x1F, 1<<float16Mantissa - 1
	exp, mantissa := uint64(b>>float16Mantissa&exponentMask), uint64(b&mantissaMask)
	switch {
	case exp == 0:
		return math.Copysign(float64(mantissa)*float16Least, math.Float64frombits(uint64(b)<<signShift))
	case exp == exponentMask && mantissa != 0:
		return math.NaN()
	case exp == exponentMask:
		exp += float64Bias - float16Bias // Makes the exponent that the next line computes the one of infinity.
	}
	bits := (exp+float64Bias-float16Bias)<<float64Mantissa | mantissa<<(float64Mantissa-float16Mantissa)
	return math.Float64frombits(uint64(b&float16Sign)<<signShift | bits)
}
