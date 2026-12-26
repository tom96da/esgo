// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Additional Properties of the Global Object (B.2.1).

var escapeBuiltin = es.BuiltinFunction[globalFunctions]{
	Intrinsic: es.Escape, Name: "escape", Length: 1, Method: globalFunctions.escape,
}

func (globalFunctions) escape(a *es.Agent, args []value.Value) value.Value {
	s := es.ToString(a, es.Argument(args, 0))
	var builder value.Builder
	start := 0 // Keeps the text between two escapes from being added one code unit at a time.
	for k := range s.Len() {
		a.Safepoint()
		c := s.CharCodeAt(k)
		if isEscapeUnescaped(c) {
			continue
		}
		addSubstring(a, &builder, s, start, k)
		builder.AddUnit('%')
		if c > 0xFF {
			builder.AddUnit('u')
			builder.AddUnit(uint16(uppercaseHexDigits[c>>12]))
			builder.AddUnit(uint16(uppercaseHexDigits[c>>8&0xF]))
		}
		builder.AddUnit(uint16(uppercaseHexDigits[c>>4&0xF]))
		builder.AddUnit(uint16(uppercaseHexDigits[c&0xF]))
		start = k + 1
	}
	addSubstring(a, &builder, s, start, s.Len())
	return buildString(a, &builder).Value()
}

func isEscapeUnescaped(c int) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	}
	return isOneOf(c, "_@*+-./")
}

var unescapeBuiltin = es.BuiltinFunction[globalFunctions]{
	Intrinsic: es.Unescape, Name: "unescape", Length: 1, Method: globalFunctions.unescape,
}

func (globalFunctions) unescape(a *es.Agent, args []value.Value) value.Value {
	s := es.ToString(a, es.Argument(args, 0))
	length := s.Len()
	var builder value.Builder
	start := 0 // Keeps the text between two escapes from being added one code unit at a time.
	for k := 0; k < length; k++ {
		a.Safepoint()
		if s.CharCodeAt(k) != '%' {
			continue
		}
		hexStart, hexLen := 0, 0
		switch {
		case k+5 < length && s.CharCodeAt(k+1) == 'u':
			hexStart, hexLen = k+2, 4
		case k+3 <= length:
			hexStart, hexLen = k+1, 2
		}
		unit, ok := hexUnit(s, hexStart, hexLen)
		if !ok {
			continue
		}
		addSubstring(a, &builder, s, start, k)
		builder.AddUnit(unit)
		k = hexStart + hexLen - 1
		start = k + 1
	}
	addSubstring(a, &builder, s, start, length)
	return buildString(a, &builder).Value()
}

// hexUnit returns the code unit that the n hexadecimal digits of s from start on give, and false when there are none
// or a code unit is no hexadecimal digit.
func hexUnit(s value.String, start, n int) (uint16, bool) {
	const radix = 16
	var unit uint16
	for i := range n {
		d := value.DigitAt(s, start+i)
		if d >= radix {
			return 0, false
		}
		unit = unit*radix + uint16(d) //nolint:gosec // d is a digit below the radix
	}
	return unit, n > 0
}
