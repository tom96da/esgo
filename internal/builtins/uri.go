// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"math/bits"
	"slices"
	"unicode/utf8"

	"github.com/tom96da/esgo/internal/chars"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// URI Handling Functions (19.2.6).

// reservedAndNumberSign are the characters with a meaning in a whole URI, and the number sign.
const reservedAndNumberSign = ";/?:@&=+$,#"

const asciiWordCharacters = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_"

const alwaysUnescaped = asciiWordCharacters + "-.!~*'()"

var (
	encodeURIComponentUnescapedSet      = asciiSet(alwaysUnescaped)
	encodeURIUnescapedSet               = asciiSet(alwaysUnescaped + reservedAndNumberSign)
	decodeURIComponentPreserveEscapeSet = asciiSet("")
	decodeURIPreserveEscapeSet          = asciiSet(reservedAndNumberSign)
)

// asciiSet returns the ASCII characters in set as a table. It avoids a search of set for each code unit.
func asciiSet(set string) *[utf8.RuneSelf]bool {
	var table [utf8.RuneSelf]bool
	for i := range len(set) {
		table[set[i]] = true
	}
	return &table
}

// escapeLength is the length of a percent sign with two hexadecimal digits.
const escapeLength = 3

const uppercaseHexDigits = "0123456789ABCDEF"

var decodeURIBuiltin = es.BuiltinFunction[globalFunctions]{
	Intrinsic: es.DecodeURI, Name: "decodeURI", Length: 1, Method: globalFunctions.decodeURI,
}

func (globalFunctions) decodeURI(a *es.Agent, args []value.Value) value.Value {
	return decode(a, es.ToString(a, es.Argument(args, 0)), decodeURIPreserveEscapeSet)
}

var decodeURIComponentBuiltin = es.BuiltinFunction[globalFunctions]{
	Intrinsic: es.DecodeURIComponent, Name: "decodeURIComponent", Length: 1,
	Method: globalFunctions.decodeURIComponent,
}

func (globalFunctions) decodeURIComponent(a *es.Agent, args []value.Value) value.Value {
	return decode(a, es.ToString(a, es.Argument(args, 0)), decodeURIComponentPreserveEscapeSet)
}

var encodeURIBuiltin = es.BuiltinFunction[globalFunctions]{
	Intrinsic: es.EncodeURI, Name: "encodeURI", Length: 1, Method: globalFunctions.encodeURI,
}

func (globalFunctions) encodeURI(a *es.Agent, args []value.Value) value.Value {
	return encode(a, es.ToString(a, es.Argument(args, 0)), encodeURIUnescapedSet)
}

var encodeURIComponentBuiltin = es.BuiltinFunction[globalFunctions]{
	Intrinsic: es.EncodeURIComponent, Name: "encodeURIComponent", Length: 1,
	Method: globalFunctions.encodeURIComponent,
}

func (globalFunctions) encodeURIComponent(a *es.Agent, args []value.Value) value.Value {
	return encode(a, es.ToString(a, es.Argument(args, 0)), encodeURIComponentUnescapedSet)
}

// encode is Encode.
func encode(a *es.Agent, s value.String, unescapedSet *[utf8.RuneSelf]bool) value.Value {
	var builder value.Builder
	if units, ok := s.Latin1(); ok { // Avoids converting Latin-1 text to UTF-16.
		encodeUnits(a, &builder, s, units, unescapedSet)
	} else {
		encodeUnits(a, &builder, s, sharedUTF16(s), unescapedSet)
	}
	return buildString(a, &builder).Value()
}

// encodeUnits adds Encode of s, whose code units are units, to builder.
func encodeUnits[T byte | uint16](
	a *es.Agent, builder *value.Builder, s value.String, units []T, unescapedSet *[utf8.RuneSelf]bool,
) {
	var buffer [utf8.UTFMax]byte // Avoids an allocation for each escape.
	start := 0                   // Keeps the text between two escapes from being added one code unit at a time.
	safepoint := 0
	for k := 0; k < len(units); k++ {
		if k >= safepoint { // Avoids a safepoint for each code unit.
			a.Safepoint()
			safepoint = k + unitBlock
		}
		unit := uint16(units[k])
		if unit < utf8.RuneSelf && unescapedSet[unit] {
			continue
		}
		addSubstring(a, builder, s, start, k)
		char := rune(unit)
		if chars.IsLead(unit) && k+1 < len(units) && chars.IsTrail(uint16(units[k+1])) {
			char = chars.UTF16SurrogatePairToCodePoint(unit, uint16(units[k+1]))
			k++
		} else if chars.IsSurrogate(unit) {
			throwMalformedURI(a)
		}
		for _, octet := range utf8.AppendRune(buffer[:0], char) {
			builder.AddUnit('%')
			builder.AddUnit(uint16(uppercaseHexDigits[octet>>4]))
			builder.AddUnit(uint16(uppercaseHexDigits[octet&0xF]))
		}
		start = k + 1
	}
	addSubstring(a, builder, s, start, len(units))
}

func decode(a *es.Agent, s value.String, preserveEscapeSet *[utf8.RuneSelf]bool) value.Value {
	var builder value.Builder
	if units, ok := s.Latin1(); ok { // Avoids converting Latin-1 text to UTF-16.
		decodeUnits(a, &builder, s, units, preserveEscapeSet)
	} else {
		decodeUnits(a, &builder, s, sharedUTF16(s), preserveEscapeSet)
	}
	return buildString(a, &builder).Value()
}

// decodeUnits adds Decode of s, whose code units are units, to builder.
func decodeUnits[T byte | uint16](
	a *es.Agent, builder *value.Builder, s value.String, units []T, preserveEscapeSet *[utf8.RuneSelf]bool,
) {
	var buffer [utf8.UTFMax]byte // Avoids an allocation for each escape.
	start := 0                   // Keeps the text between two escapes from being added one code unit at a time.
	safepoint := 0
	for k := 0; k < len(units); {
		if k >= safepoint { // Avoids a safepoint for each code unit.
			a.Safepoint()
			safepoint = k + unitBlock
		}
		block := units[k:min(safepoint, len(units))]
		i := slices.Index(block, '%') // Avoids the work of the loop for each code unit before the next escape.
		if i < 0 {
			k += len(block)
			continue
		}
		k += i
		escape := k
		octets := append(buffer[:0], parsePercentEscape(a, s, k))
		for k += escapeLength; len(octets) < utf8Length(a, octets[0]); k += escapeLength {
			octets = append(octets, parsePercentEscape(a, s, k))
		}
		codePoint, size := utf8.DecodeRune(octets)
		if size != len(octets) {
			throwMalformedURI(a)
		}
		if codePoint < utf8.RuneSelf && preserveEscapeSet[codePoint] {
			continue
		}
		addSubstring(a, builder, s, start, escape)
		builder.AddRune(codePoint)
		start = k
	}
	addSubstring(a, builder, s, start, len(units))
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

// parsePercentEscape returns the octet of the escape at k, and throws URIError when there is none.
func parsePercentEscape(a *es.Agent, s value.String, k int) byte {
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
