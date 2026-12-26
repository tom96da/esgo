// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package value

import "math"

func SameValue(a, b Value) bool {
	if BothNumbers(a, b) {
		if a.n == b.n {
			return a.n != 0 || math.Signbit(a.n) == math.Signbit(b.n)
		}
		return math.IsNaN(a.n) && math.IsNaN(b.n)
	}
	return sameValueNonNumber(a, b)
}

func SameValueZero(a, b Value) bool {
	if BothNumbers(a, b) {
		return a.n == b.n || math.IsNaN(a.n) && math.IsNaN(b.n)
	}
	return sameValueNonNumber(a, b)
}

func IsStrictlyEqual(a, b Value) bool {
	if BothNumbers(a, b) {
		return a.n == b.n
	}
	return sameValueNonNumber(a, b)
}

// sameValueNonNumber also returns false for values of different types, which the specification checks before it.
func sameValueNonNumber(a, b Value) bool {
	switch {
	case a.IsBigInt():
		return b.IsBigInt() && a.BigInt().Cmp(b.BigInt()) == 0
	case a.IsString():
		return b.IsString() && Equal(a.Str(), b.Str())
	}
	return identical(a, b)
}
