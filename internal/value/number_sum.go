// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package value

import (
	"math"
	"math/big"
)

// ExactSum is a sum of numbers without rounding, and -0 before the first.
type ExactSum struct {
	special float64 // The sum of the infinities and NaN, and 0 without any.
	started bool    // Whether a number other than -0 was added.
	units   big.Int // The sum of the finite numbers in units of the smallest number.
	term    big.Int
}

// Add adds n to the sum.
func (sum *ExactSum) Add(n float64) {
	switch {
	case math.IsInf(n, 0), math.IsNaN(n):
		sum.special += n
	case n != 0:
		fraction, exp := math.Frexp(n)
		mantissa := int64(math.Ldexp(fraction, mantissaBits))
		shift := exp - mantissaBits - minExponent
		if shift < 0 {
			mantissa, shift = mantissa>>-shift, 0 // The bits that fall out are zero in the smallest numbers.
		}
		sum.term.SetInt64(mantissa)
		sum.units.Add(&sum.units, sum.term.Lsh(&sum.term, uint(shift)))
	}
	sum.started = sum.started || n != 0 || !math.Signbit(n)
}

// Float64 returns the number nearest the sum.
func (sum *ExactSum) Float64() float64 {
	if sum.special != 0 {
		return sum.special
	}
	if !sum.started {
		return math.Copysign(0, -1)
	}
	exact := new(big.Float).SetInt(&sum.units)
	n, _ := exact.SetMantExp(exact, minExponent).Float64()
	return n
}
