// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package value

import (
	"errors"
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/tom96da/esgo/internal/bigint"
	"github.com/tom96da/esgo/internal/chars"
)

// maxExactDigits is the most decimal digits whose integer a float64 holds exactly.
const maxExactDigits = 15

const (
	radixBinary  = 2
	radixOctal   = 8
	radixDecimal = 10
	radixHex     = 16
	radixLargest = 36
	prefixLength = 2

	byteOrderMark      = 0xFEFF
	noBreakSpace       = 0xA0
	oghamSpace         = 0x1680
	enQuad             = 0x2000
	hairSpace          = 0x200A
	narrowNoBreakSpace = 0x202F
	mathSpace          = 0x205F
	ideographicSpace   = 0x3000
	lineSeparator      = 0x2028
	paragraphSeparator = 0x2029
)

// IsWhitespace reports whether the code unit c is WhiteSpace or a LineTerminator.
func IsWhitespace(c uint16) bool {
	switch c {
	case '\t', '\v', '\f', byteOrderMark, ' ', noBreakSpace, oghamSpace, narrowNoBreakSpace, mathSpace,
		ideographicSpace, '\n', '\r', lineSeparator, paragraphSeparator:
		return true
	}
	return c >= enQuad && c <= hairSpace
}

// Trim returns s without WhiteSpace and LineTerminators at its start, at its end, or both.
func (s String) Trim(start, end bool) String {
	str := s.flat()
	i, j := 0, str.Len()
	for start && i < j && IsWhitespace(str.unit(i)) {
		i++
	}
	for end && j > i && IsWhitespace(str.unit(j-1)) {
		j--
	}
	return str.Sub(i, j)
}

// asciiText returns the units of s as the bytes of a Go string, and false if a unit is above 0xFF. The grammars of
// numbers and BigInts reject every other non-ASCII byte later.
func (s String) asciiText() (string, bool) {
	if s.isLatin1() {
		return string(s.bytes()), true
	}
	b := narrowBytes(s.units())
	return string(b), b != nil
}

// StringToNumber returns StringToNumber of s.
func StringToNumber(s String) float64 {
	s = s.Trim(true, true)
	if s.Len() == 0 {
		return 0
	}
	text, ok := s.asciiText()
	if !ok {
		return math.NaN()
	}
	switch text {
	case "Infinity", "+Infinity":
		return math.Inf(1)
	case "-Infinity":
		return math.Inf(-1)
	}
	if radix, digits := radixPrefix(text); radix != radixDecimal {
		return parseRadix(digits, radix)
	}
	if !decimalSyntax(text) {
		return math.NaN()
	}
	f, err := strconv.ParseFloat(text, float64Bits)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return math.NaN()
	}
	return f
}

// ParseFloat is the parseFloat function (19.2.4) on a string.
func ParseFloat(s String) float64 {
	s = s.Trim(true, false)
	end := decimalPrefix(s)
	if end == 0 {
		return math.NaN()
	}
	// The error is only that of a magnitude out of range, for which num is the Infinity or zero that the
	// specification rounds to.
	num, _ := strconv.ParseFloat(s.Sub(0, end).ToWTF8(), float64Bits)
	return num
}

// decimalPrefix returns the length of the longest prefix of s that is a StrDecimalLiteral, and 0 for none.
func decimalPrefix(s String) int {
	start := 0
	if c := s.CharCodeAt(0); c == '+' || c == '-' {
		start = 1
	}
	const infinity = "Infinity"
	if s.Len() >= start+len(infinity) && s.Sub(start, start+len(infinity)).ToWTF8() == infinity {
		return start + len(infinity)
	}
	end := skipDigits(s, start)
	digits := end - start
	if s.CharCodeAt(end) == '.' {
		fractionEnd := skipDigits(s, end+1)
		digits += fractionEnd - (end + 1)
		end = fractionEnd
	}
	if digits == 0 {
		return 0
	}
	if c := s.CharCodeAt(end); c == 'e' || c == 'E' {
		exponent := end + 1
		if sign := s.CharCodeAt(exponent); sign == '+' || sign == '-' {
			exponent++
		}
		if exponentEnd := skipDigits(s, exponent); exponentEnd > exponent {
			end = exponentEnd
		}
	}
	return end
}

// skipDigits returns the first index from i on at which s has no decimal digit.
func skipDigits(s String, i int) int {
	for c := s.CharCodeAt(i); c >= '0' && c <= '9'; c = s.CharCodeAt(i) {
		i++
	}
	return i
}

// maxIntegerBits is how many bits the largest finite number has.
const maxIntegerBits = 1024

// ParseInt is the parseInt function (19.2.5) on a string, with a radix of 0 for none.
//
//nolint:cyclop // the specification's steps in order, to be checked against it
func ParseInt(s String, radix int) float64 {
	if radix != 0 && (radix < radixBinary || radix > radixLargest) {
		return math.NaN()
	}
	s = s.Trim(true, false)
	sign, start := float64(1), 0
	switch s.CharCodeAt(0) {
	case '-':
		sign, start = -1, 1
	case '+':
		start = 1
	}
	mark := s.CharCodeAt(start + 1)
	if (radix == 0 || radix == radixHex) && s.CharCodeAt(start) == '0' && (mark == 'x' || mark == 'X') {
		start, radix = start+prefixLength, radixHex
	}
	if radix == 0 {
		radix = radixDecimal
	}
	end := start
	for DigitAt(s, end) < radix {
		end++
	}
	if end == start {
		return math.NaN()
	}
	digits := strings.TrimLeft(s.Sub(start, end).ToWTF8(), "0")
	switch {
	case digits == "":
		return sign * 0
	case len(digits) > maxIntegerBits:
		return sign * math.Inf(1) // Avoids reading more digits than a finite number can have in any radix.
	}
	return sign * parseRadix(digits, radix)
}

// DigitAt returns the value of the digit or letter at i, and chars.NotDigit when there is none or i is out of range.
func DigitAt(s String, i int) int {
	unit := s.CharCodeAt(i)
	if unit < 0 || unit >= latin1Units {
		return chars.NotDigit
	}
	return chars.DigitValue(byte(unit & byteMask))
}

// decimalSyntax reports whether text holds only the characters of a decimal literal. It rejects what ParseFloat
// accepts beyond the grammar, such as "inf" and "0x1p3".
func decimalSyntax(text string) bool {
	for i := range len(text) {
		c := text[i]
		if (c < '0' || c > '9') && c != '.' && c != 'e' && c != 'E' && c != '+' && c != '-' {
			return false
		}
	}
	return true
}

// radixPrefix returns the radix of a 0x, 0o or 0b prefix with the digits after it, or 10 and text.
func radixPrefix(text string) (int, string) {
	if len(text) <= prefixLength || text[0] != '0' {
		return radixDecimal, text
	}
	switch text[1] {
	case 'x', 'X':
		return radixHex, text[prefixLength:]
	case 'o', 'O':
		return radixOctal, text[prefixLength:]
	case 'b', 'B':
		return radixBinary, text[prefixLength:]
	}
	return radixDecimal, text
}

// NumericValue returns the NumericValue of a NumericLiteral without the BigInt suffix, whose text the parser checked.
// The text is decimal, has a base prefix or is legacy octal, and may hold numeric separators.
func NumericValue(literal string) float64 {
	if strings.IndexByte(literal, '_') >= 0 {
		literal = strings.ReplaceAll(literal, "_", "")
	}
	if radix, digits := radixPrefix(literal); radix != radixDecimal {
		return parseRadix(digits, radix)
	}
	if legacyOctal(literal) {
		return parseRadix(literal[1:], radixOctal)
	}
	if len(literal) <= maxExactDigits && !strings.ContainsAny(literal, ".eE") {
		// Avoids ParseFloat for an integer that a float64 holds exactly.
		var v int64
		for _, c := range []byte(literal) {
			v = v*radixDecimal + int64(c-'0')
		}
		return float64(v)
	}
	// ParseFloat rounds to nearest as the MV does, and its only error here is an overflow to the infinity that the MV
	// rounds to, as the parser let through only the syntax that ParseFloat takes.
	v, _ := strconv.ParseFloat(literal, float64Bits)
	return v
}

// legacyOctal reports whether a decimal literal is a LegacyOctalIntegerLiteral, which is a 0 followed by octal digits
// only.
func legacyOctal(literal string) bool {
	if len(literal) < 2 || literal[0] != '0' {
		return false
	}
	for i := 1; i < len(literal); i++ {
		if literal[i] < '0' || literal[i] > '7' {
			return false
		}
	}
	return true
}

// parseRadix parses unsigned digits in a radix from 2 to 36, rounding correctly beyond 2^53.
func parseRadix(digits string, radix int) float64 {
	for i := range len(digits) {
		if chars.DigitValue(digits[i]) >= radix {
			return math.NaN()
		}
	}
	if u, err := strconv.ParseUint(digits, radix, float64Bits); err == nil {
		return float64(u) // Avoids a big.Int for digits that fit, as the conversion rounds to nearest once.
	} else if !errors.Is(err, strconv.ErrRange) {
		return math.NaN()
	}
	b, ok := new(big.Int).SetString(digits, radix)
	if !ok {
		return math.NaN()
	}
	f, _ := new(big.Float).SetInt(b).Float64()
	return f
}

// StringToBigInt returns StringToBigInt of s, and false where the specification returns undefined. It calls poll
// between the steps of a long conversion, and poll may panic to stop it.
func StringToBigInt(s String, poll func()) (*big.Int, bool) {
	s = s.Trim(true, true)
	if s.Len() == 0 {
		return new(big.Int), true
	}
	g, ok := s.asciiText()
	if !ok {
		return nil, false
	}
	radix, digits := radixPrefix(g)
	negative := false
	if radix == radixDecimal && (digits[0] == '+' || digits[0] == '-') {
		negative, digits = digits[0] == '-', digits[1:]
	}
	b, ok := bigint.Parse(digits, radix, poll)
	if ok && negative {
		b.Neg(b)
	}
	return b, ok
}
