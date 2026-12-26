// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"math"
	"math/bits"
	"unicode/utf8"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// URI Handling Functions (19.2.6).

// uriReserved are the characters with a meaning in a whole URI, and the number sign.
const uriReserved = ";/?:@&=+$,#"

// escapeLength is the length of a percent sign with two hexadecimal digits.
const escapeLength = 3

const uppercaseHexDigits = "0123456789ABCDEF"

var decodeURIBuiltin = es.BuiltinFunction[globalFunctions]{
	Intrinsic: es.DecodeURI, Name: "decodeURI", Length: 1, Method: globalFunctions.decodeURI,
}

func (globalFunctions) decodeURI(a *es.Agent, args []value.Value) value.Value {
	return decode(a, es.ToString(a, es.Argument(args, 0)), uriReserved)
}

var decodeURIComponentBuiltin = es.BuiltinFunction[globalFunctions]{
	Intrinsic: es.DecodeURIComponent, Name: "decodeURIComponent", Length: 1,
	Method: globalFunctions.decodeURIComponent,
}

func (globalFunctions) decodeURIComponent(a *es.Agent, args []value.Value) value.Value {
	return decode(a, es.ToString(a, es.Argument(args, 0)), "")
}

var encodeURIBuiltin = es.BuiltinFunction[globalFunctions]{
	Intrinsic: es.EncodeURI, Name: "encodeURI", Length: 1, Method: globalFunctions.encodeURI,
}

func (globalFunctions) encodeURI(a *es.Agent, args []value.Value) value.Value {
	return encode(a, es.ToString(a, es.Argument(args, 0)), uriReserved)
}

var encodeURIComponentBuiltin = es.BuiltinFunction[globalFunctions]{
	Intrinsic: es.EncodeURIComponent, Name: "encodeURIComponent", Length: 1,
	Method: globalFunctions.encodeURIComponent,
}

func (globalFunctions) encodeURIComponent(a *es.Agent, args []value.Value) value.Value {
	return encode(a, es.ToString(a, es.Argument(args, 0)), "")
}

// encode is Encode.
func encode(a *es.Agent, s value.String, extraUnescaped string) value.Value {
	var builder value.Builder
	var buffer [utf8.UTFMax]byte // Avoids an allocation for each escape.
	start := 0                   // Keeps the text between two escapes from being added one code unit at a time.
	for k := 0; k < s.Len(); {
		a.Safepoint()
		codePoint := s.CodePointAt(k)
		if isURIUnescaped(codePoint) || isOneOf(codePoint, extraUnescaped) {
			k++
			continue
		}
		addSubstring(a, &builder, s, start, k)
		char := rune(codePoint) //nolint:gosec // a code point is at most 0x10FFFF
		if !utf8.ValidRune(char) {
			throwMalformedURI(a)
		}
		k++
		if codePoint > math.MaxUint16 {
			k++
		}
		for _, octet := range utf8.AppendRune(buffer[:0], char) {
			builder.AddUnit('%')
			builder.AddUnit(uint16(uppercaseHexDigits[octet>>4]))
			builder.AddUnit(uint16(uppercaseHexDigits[octet&0xF]))
		}
		start = k
	}
	addSubstring(a, &builder, s, start, s.Len())
	return buildString(a, &builder).Value()
}

// isURIUnescaped reports whether codePoint is an ASCII word character or one of the marks that no function encodes.
func isURIUnescaped(codePoint int) bool {
	switch {
	case codePoint >= 'a' && codePoint <= 'z', codePoint >= 'A' && codePoint <= 'Z', codePoint >= '0' && codePoint <= '9':
		return true
	}
	return isOneOf(codePoint, "_-.!~*'()")
}

// isOneOf reports whether codePoint is one of the ASCII characters of set.
func isOneOf(codePoint int, set string) bool {
	for i := range len(set) {
		if codePoint == int(set[i]) {
			return true
		}
	}
	return false
}

// decode is Decode.
func decode(a *es.Agent, s value.String, preserveEscapeSet string) value.Value {
	var builder value.Builder
	var buffer [utf8.UTFMax]byte // Avoids an allocation for each escape.
	start := 0                   // Keeps the text between two escapes from being added one code unit at a time.
	for k := 0; k < s.Len(); {
		a.Safepoint()
		if s.CharCodeAt(k) != '%' {
			k++
			continue
		}
		escape := k
		octets := append(buffer[:0], parseEscape(a, s, k))
		for k += escapeLength; len(octets) < utf8Length(a, octets[0]); k += escapeLength {
			octets = append(octets, parseEscape(a, s, k))
		}
		codePoint, size := utf8.DecodeRune(octets)
		if size != len(octets) {
			throwMalformedURI(a)
		}
		if isOneOf(int(codePoint), preserveEscapeSet) {
			continue
		}
		addSubstring(a, &builder, s, start, escape)
		builder.AddRune(codePoint)
		start = k
	}
	addSubstring(a, &builder, s, start, s.Len())
	return buildString(a, &builder).Value()
}

// utf8Length returns how many octets the UTF-8 encoding that starts with first has, and throws URIError when none does.
func utf8Length(a *es.Agent, first byte) int {
	switch n := bits.LeadingZeros8(^first); n {
	case 0:
		return 1
	case 2, 3, utf8.UTFMax:
		return n
	}
	throwMalformedURI(a)
	return 0
}

// parseEscape returns the octet of the escape at k, and throws URIError when there is none.
func parseEscape(a *es.Agent, s value.String, k int) byte {
	if k+escapeLength > s.Len() || s.CharCodeAt(k) != '%' {
		throwMalformedURI(a)
	}
	octet, ok := parseHexOctet(s, k+1)
	if !ok {
		throwMalformedURI(a)
	}
	return octet
}

// parseHexOctet is ParseHexOctet, and returns false where that returns a List of errors.
func parseHexOctet(s value.String, position int) (byte, bool) {
	const radix = 16
	high, low := value.DigitAt(s, position), value.DigitAt(s, position+1)
	if high >= radix || low >= radix {
		return 0, false
	}
	return byte(high*radix + low), true //nolint:gosec // two hexadecimal digits fit in a byte
}

func throwMalformedURI(a *es.Agent) { a.ThrowError(es.URIError, "malformed URI") }
