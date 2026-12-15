// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package bigint

import "math/big"

// Exp returns x^exponent for an exponent not negative, squaring and multiplying from its top bit down.
func Exp(x *big.Int, exponent int, poll func()) *big.Int {
	if shift := x.BitLen() - 1; shift > 0 && int(x.TrailingZeroBits()) == shift {
		// A power of two raises to a shift.
		r := new(big.Int).Lsh(big.NewInt(1), uint(shift*exponent))
		if x.Sign() < 0 && exponent&1 != 0 {
			r.Neg(r)
		}
		return r
	}
	if x.BitLen()*exponent <= mulThreshold {
		return new(big.Int).Exp(x, big.NewInt(int64(exponent)), nil)
	}
	top := 1
	for top <= exponent>>1 {
		top <<= 1
	}
	r := new(big.Int).Set(x)
	for bit := top >> 1; bit > 0; bit >>= 1 {
		r = Mul(r, r, poll)
		if exponent&bit != 0 {
			r = Mul(r, x, poll)
		}
	}
	return r
}
