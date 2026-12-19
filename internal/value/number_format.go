// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package value

import (
	"math"
	"math/bits"
	"strconv"
	"strings"
)

// The formats of the methods of Number.prototype (21.1.3) for a finite number. A number halfway between two results
// takes the one farther from zero, where strconv takes the even one.

const (
	fixedTop      = 1e21 // From here on, toFixed gives the same text as toString.
	smallestFixed = -6   // The smallest exponent that toPrecision writes without exponential notation.
)

// ToExponential returns num in exponential notation with fraction digits after the decimal point, or with as many as
// tell num from every other number when fraction is negative.
func ToExponential(num float64, fraction int) string {
	sign, num := splitSign(num)
	digits, exponent := exponentialParts(num, fraction)
	return sign + digits + exponentText(exponent)
}

// ToFixed returns num with fraction digits after the decimal point.
func ToFixed(num float64, fraction int) string {
	if math.Abs(num) >= fixedTop {
		return string(AppendNumber(nil, num))
	}
	sign, num := splitSign(num)
	if !isHalfway(num, fraction) {
		return sign + strconv.FormatFloat(num, 'f', fraction, float64Bits)
	}
	digits := strconv.FormatFloat(num, 'f', fraction+1, float64Bits)
	return sign + roundUp(digits)
}

// ToPrecision returns num with precision digits, in exponential notation when it is too small or too large for them.
func ToPrecision(num float64, precision int) string {
	sign, num := splitSign(num)
	digits, exponent := exponentialParts(num, precision-1)
	if exponent < smallestFixed || exponent >= precision {
		return sign + digits + exponentText(exponent)
	}
	digits = strings.Replace(digits, ".", "", 1)
	switch {
	case exponent == precision-1:
		return sign + digits
	case exponent >= 0:
		return sign + digits[:exponent+1] + "." + digits[exponent+1:]
	}
	return sign + "0." + strings.Repeat("0", -exponent-1) + digits
}

// splitSign returns the sign of num as text, which -0 does not have, and the absolute value.
func splitSign(num float64) (string, float64) {
	if num < 0 {
		return "-", -num
	}
	return "", math.Abs(num)
}

// exponentialParts returns the digits of num, with a decimal point after the first and fraction digits after that, and
// its decimal exponent. A negative fraction stands for as many digits as tell num from every other number.
func exponentialParts(num float64, fraction int) (string, int) {
	digits, exponent := formatExponential(num, fraction)
	if fraction < 0 {
		return digits, exponent
	}
	// A number halfway between two results has exactly one digit more than they do.
	exact, exactExponent := formatExponential(num, fraction+1)
	if !isHalfway(num, fraction-exactExponent) {
		return digits, exponent
	}
	digits = roundUp(exact)
	if strings.HasPrefix(digits, "10") {
		return strings.TrimSuffix("1."+strings.Replace(digits[1:], ".", "", 1)[:fraction], "."), exactExponent + 1
	}
	return digits, exactExponent
}

func formatExponential(num float64, fraction int) (string, int) {
	digits, exponent, _ := strings.Cut(strconv.FormatFloat(num, 'e', fraction, float64Bits), "e")
	n, _ := strconv.Atoi(exponent)
	return digits, n
}

func exponentText(exponent int) string {
	if exponent < 0 {
		return "e" + strconv.Itoa(exponent)
	}
	return "e+" + strconv.Itoa(exponent)
}

// maxFiveFactors is how often an integer of 53 bits can be divisible by 5.
const maxFiveFactors = 22

// isHalfway reports whether num lies exactly halfway between two numbers of fraction decimal digits, where a negative
// fraction counts digits before the decimal point.
func isHalfway(num float64, fraction int) bool {
	if num == 0 {
		return false
	}
	frac, exp := math.Frexp(num)
	mantissa := uint64(math.Ldexp(frac, mantissaBits))
	zeros := bits.TrailingZeros64(mantissa)
	// An odd integer times a power of 2 is halfway when twice its product with 10^fraction is odd again.
	if exp-mantissaBits+zeros != -(fraction + 1) {
		return false
	}
	if -fraction > maxFiveFactors {
		return false
	}
	odd := mantissa >> zeros
	for range -fraction {
		if odd%5 != 0 {
			return false
		}
		odd /= 5
	}
	return true
}

// roundUp takes the last digit off digits, and adds one to the digit before it.
func roundUp(digits string) string {
	b := []byte(strings.TrimSuffix(digits[:len(digits)-1], "."))
	for i := len(b) - 1; i >= 0; i-- {
		switch b[i] {
		case '.':
		case '9':
			b[i] = '0'
		default:
			b[i]++
			return string(b)
		}
	}
	return "1" + string(b)
}
