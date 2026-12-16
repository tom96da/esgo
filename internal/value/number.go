// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package value

import (
	"math"
	"math/big"
	"strconv"
	"strings"
)

const (
	exponentFrom     = 21      // Number::toString uses an exponent from 1e21 on.
	smallFrom        = -6      // Number::toString uses an exponent below 1e-6.
	exactIntegerTop  = 1 << 53 // The integers up to this are exact doubles.
	two32            = 1 << 32
	numberBufferSize = 32
	digitsBufferSize = 24
	float64Bits      = 64
	mantissaBits     = 53
	minExponent      = -1074 // The exponent of the mantissa as an integer in the smallest doubles.
	gapShift         = 2     // Scales a mantissa so that a quarter of the gap between two doubles is an integer.
	halfGap          = 1 << (gapShift - 1)
)

// MaxSafeInteger is 2^53 - 1, the largest integer n for which n + 1 is exact.
const MaxSafeInteger = exactIntegerTop - 1

const shiftMask = 31 // A shift count takes the low five bits of its operand.

// NumberExponentiate is Number::exponentiate, which differs from math.Pow for a NaN exponent and for a base of
// magnitude 1 with an infinite exponent.
func NumberExponentiate(base, exponent float64) float64 {
	if math.IsNaN(exponent) || math.IsInf(exponent, 0) && math.Abs(base) == 1 {
		return math.NaN()
	}
	return math.Pow(base, exponent)
}

// NumberLeftShift is Number::leftShift.
func NumberLeftShift(x, y float64) float64 {
	return float64(ToInt32(x) << (ToUint32(y) & shiftMask))
}

// NumberSignedRightShift is Number::signedRightShift.
func NumberSignedRightShift(x, y float64) float64 {
	return float64(ToInt32(x) >> (ToUint32(y) & shiftMask))
}

// NumberUnsignedRightShift is Number::unsignedRightShift.
func NumberUnsignedRightShift(x, y float64) float64 {
	return float64(ToUint32(x) >> (ToUint32(y) & shiftMask))
}

// NumberToString returns Number::toString(f) in base 10.
func NumberToString(f float64) String {
	var buf [numberBufferSize]byte
	b := AppendNumber(buf[:0], f)
	if len(b) == 1 {
		return unitStrings[b[0]]
	}
	s, d := allocLatin1(len(b))
	copy(d, b)
	s.w |= flagASCII
	return s
}

// radixDigits are the digits of Number::toString in a radix up to 36.
const radixDigits = "0123456789abcdefghijklmnopqrstuvwxyz"

// NumberToStringRadix returns Number::toString(num, radix) for a radix from 2 to 36.
func NumberToStringRadix(num float64, radix int) String {
	if radix == radixDecimal || math.IsNaN(num) || math.IsInf(num, 0) || num == 0 {
		return NumberToString(num)
	}
	var b []byte
	if num < 0 {
		b = append(b, '-')
		num = -num
	}
	if num < exactIntegerTop && num == math.Trunc(num) {
		b = strconv.AppendInt(b, int64(num), radix) // No other integer reads as num, so that its own digits are the fewest.
	} else {
		b = appendFewestDigits(b, num, radix)
	}
	s, d := allocLatin1(len(b))
	copy(d, b)
	s.w |= flagASCII
	return s
}

// readingRange is the reals that read as a double, from below under it to above over it. The numbers are integers over
// unit.
type readingRange struct {
	num, below, above, unit *big.Int
	ends                    bool // Whether the two ends read as the double too.
}

// newReadingRange takes a positive double.
func newReadingRange(num float64) *readingRange {
	fraction, exp := math.Frexp(num)
	mantissa := int64(math.Ldexp(fraction, mantissaBits))
	exp -= mantissaBits
	if exp < minExponent {
		mantissa >>= minExponent - exp
		exp = minExponent
	}
	r := &readingRange{
		num: big.NewInt(mantissa << gapShift), below: big.NewInt(halfGap), above: big.NewInt(halfGap), unit: big.NewInt(1),
		ends: mantissa&1 == 0, // A real halfway between two doubles reads as the one with the even mantissa.
	}
	if mantissa == 1<<(mantissaBits-1) && exp > minExponent {
		r.below.Rsh(r.below, 1) // The doubles below a power of two are twice as close.
	}
	exp -= gapShift
	if exp < 0 {
		r.unit.Lsh(r.unit, uint(-exp))
		return r
	}
	r.scale(new(big.Int).Lsh(big.NewInt(1), uint(exp)))
	return r
}

func (r *readingRange) scale(by *big.Int) {
	r.num.Mul(r.num, by)
	r.below.Mul(r.below, by)
	r.above.Mul(r.above, by)
}

// within reports whether a real at distance from the double reads as it, on the side where end is the distance of the
// end.
func (r *readingRange) within(distance, end *big.Int) bool {
	order := distance.Cmp(end)
	return order < 0 || r.ends && order == 0
}

// appendFewestDigits appends the positive num in radix, with the fewest digits that read as num, and of those the
// digits nearest to it.
func appendFewestDigits(b []byte, num float64, radix int) []byte {
	r := newReadingRange(num)
	whole := 0 // The digits before the point.
	base, top := big.NewInt(int64(radix)), new(big.Int).Add(r.num, r.above)
	for r.within(r.unit, top) {
		r.unit.Mul(r.unit, base)
		whole++
	}
	if whole == 0 {
		b = append(b, '0')
	}
	// Each step takes a digit off num, and the last is the one where the digits so far, or the same with the last one
	// raised by one, read as num. That one is never the highest digit, as the step before would have been the last.
	digit, left := new(big.Int), new(big.Int)
	for place := 1; ; place++ {
		if place == whole+1 {
			b = append(b, '.')
		}
		r.scale(base)
		digit.QuoRem(r.num, r.unit, r.num)
		d := int(digit.Int64())
		left.Sub(r.unit, r.num)
		down, up := r.within(r.num, r.below), r.within(left, r.above)
		if up && (!down || left.Cmp(r.num) < 0) {
			d++
		}
		b = append(b, radixDigits[d])
		if down || up {
			return append(b, strings.Repeat("0", max(whole-place, 0))...)
		}
	}
}

// AppendNumber appends Number::toString(num) in base 10 to dst.
func AppendNumber(dst []byte, num float64) []byte {
	if num == math.Trunc(num) && num >= -exactIntegerTop && num <= exactIntegerTop {
		return strconv.AppendInt(dst, int64(num), radixDecimal) // Avoids the digit generation for integers. -0 prints as 0.
	}
	switch {
	case math.IsNaN(num):
		return append(dst, "NaN"...)
	case math.IsInf(num, 1):
		return append(dst, "Infinity"...)
	case math.IsInf(num, -1):
		return append(dst, "-Infinity"...)
	case num < 0:
		dst = append(dst, '-')
		num = -num
	}
	digits, point := shortestDigits(num)
	return appendDecimal(dst, digits, point)
}

// shortestDigits returns the shortest digits that round-trip f and the position of the decimal point after the first
// n digits, as Number::toString's n.
func shortestDigits(f float64) ([]byte, int) {
	var buf [numberBufferSize]byte
	e := strconv.AppendFloat(buf[:0], f, 'e', -1, float64Bits)
	digits := make([]byte, 0, digitsBufferSize)
	i := 0
	for ; e[i] != 'e'; i++ {
		if e[i] != '.' {
			digits = append(digits, e[i])
		}
	}
	exp, _ := strconv.Atoi(string(e[i+1:]))
	return digits, exp + 1
}

func appendDecimal(dst, digits []byte, n int) []byte {
	k := len(digits)
	switch {
	case k <= n && n <= exponentFrom:
		dst = append(dst, digits...)
		for range n - k {
			dst = append(dst, '0')
		}
		return dst
	case 0 < n && n <= exponentFrom:
		dst = append(dst, digits[:n]...)
		dst = append(dst, '.')
		return append(dst, digits[n:]...)
	case smallFrom < n && n <= 0:
		dst = append(dst, '0', '.')
		for range -n {
			dst = append(dst, '0')
		}
		return append(dst, digits...)
	}
	dst = append(dst, digits[0])
	if k > 1 {
		dst = append(dst, '.')
		dst = append(dst, digits[1:]...)
	}
	dst = append(dst, 'e')
	if n-1 < 0 {
		return strconv.AppendInt(append(dst, '-'), int64(1-n), radixDecimal)
	}
	return strconv.AppendInt(append(dst, '+'), int64(n-1), radixDecimal)
}

// IntegerOrInfinity returns ToIntegerOrInfinity of the number f.
func IntegerOrInfinity(f float64) float64 {
	if math.IsNaN(f) || f == 0 {
		return 0
	}
	return math.Trunc(f) + 0 // Adding +0 turns -0 into +0.
}

// ToInt32 returns ToInt32 of the number f.
func ToInt32(f float64) int32 {
	if i := int32(f); float64(i) == f {
		return i
	}
	return toInt32Wrapped(f) // Keeps the rare case out of the body that callers inline.
}

func toInt32Wrapped(f float64) int32 {
	u := ToUint32(f)
	if u <= math.MaxInt32 {
		return int32(u)
	}
	return -int32(^u&math.MaxInt32) - 1 // Wraps u to u - 2^32, which ^u + 1 negates.
}

// ToUint32 returns ToUint32 of the number num.
func ToUint32(num float64) uint32 {
	if u := uint32(num); float64(u) == num {
		return u
	}
	return toUint32Wrapped(num) // Keeps the rare case out of the body that callers inline.
}

func toUint32Wrapped(num float64) uint32 {
	if math.IsNaN(num) || math.IsInf(num, 0) {
		return 0
	}
	if num >= -exactIntegerTop && num <= exactIntegerTop {
		return uint32(int64(num) & maxUint32)
	}
	num = math.Mod(math.Trunc(num), two32)
	if num < 0 {
		num += two32
	}
	return uint32(num)
}
