// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"math"
	"slices"
	"unicode/utf8"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Additional Properties of the Global Object (B.2.1).

var escapeBuiltin = es.BuiltinFunction[globalFunctions]{
	Intrinsic: es.Escape, Name: "escape", Length: 1, Method: globalFunctions.escape,
}

var escapeUnescapedSet = asciiSet(asciiWordCharacters + "@*+-./")

func (globalFunctions) escape(a *es.Agent, args []value.Value) value.Value {
	s := es.ToString(a, es.Argument(args, 0))
	var builder value.Builder
	if units, ok := s.Latin1(); ok { // Avoids converting Latin-1 text to UTF-16.
		escapeUnits(a, &builder, s, units)
	} else {
		escapeUnits(a, &builder, s, sharedUTF16(s))
	}
	return buildString(a, &builder).Value()
}

// escapeUnits adds escape of s, whose code units are units, to builder.
func escapeUnits[T byte | uint16](a *es.Agent, builder *value.Builder, s value.String, units []T) {
	start := 0 // Keeps the text between two escapes from being added one code unit at a time.
	safepoint := 0
	for k := range units {
		if k >= safepoint { // Avoids a safepoint for each code unit.
			a.Safepoint()
			safepoint = k + unitBlock
		}
		unit := uint16(units[k])
		if unit < utf8.RuneSelf && escapeUnescapedSet[unit] {
			continue
		}
		addSubstring(a, builder, s, start, k)
		builder.AddUnit('%')
		if unit > math.MaxUint8 {
			builder.AddUnit('u')
			builder.AddUnit(uint16(uppercaseHexDigits[unit>>12]))
			builder.AddUnit(uint16(uppercaseHexDigits[unit>>8&0xF]))
		}
		builder.AddUnit(uint16(uppercaseHexDigits[unit>>4&0xF]))
		builder.AddUnit(uint16(uppercaseHexDigits[unit&0xF]))
		start = k + 1
	}
	addSubstring(a, builder, s, start, len(units))
}

var unescapeBuiltin = es.BuiltinFunction[globalFunctions]{
	Intrinsic: es.Unescape, Name: "unescape", Length: 1, Method: globalFunctions.unescape,
}

func (globalFunctions) unescape(a *es.Agent, args []value.Value) value.Value {
	s := es.ToString(a, es.Argument(args, 0))
	var builder value.Builder
	if units, ok := s.Latin1(); ok { // Avoids converting Latin-1 text to UTF-16.
		unescapeUnits(a, &builder, s, units)
	} else {
		unescapeUnits(a, &builder, s, sharedUTF16(s))
	}
	return buildString(a, &builder).Value()
}

// unescapeUnits adds unescape of s, whose code units are units, to builder.
func unescapeUnits[T byte | uint16](a *es.Agent, builder *value.Builder, s value.String, units []T) {
	length := len(units)
	start := 0 // Keeps the text between two escapes from being added one code unit at a time.
	safepoint := 0
	for k := 0; k < length; k++ {
		if k >= safepoint { // Avoids a safepoint for each code unit.
			a.Safepoint()
			safepoint = k + unitBlock
		}
		// Avoids the work of the loop for each code unit before the next escape.
		i := slices.Index(units[k:min(safepoint, length)], '%')
		if i < 0 {
			k = min(safepoint, length) - 1
			continue
		}
		k += i
		hexStart, hexLen := 0, 0
		switch {
		case k+5 < length && units[k+1] == 'u':
			hexStart, hexLen = k+2, 4
		case k+3 <= length:
			hexStart, hexLen = k+1, 2
		}
		unit, ok := hexUnit(s, hexStart, hexLen)
		if !ok {
			continue
		}
		addSubstring(a, builder, s, start, k)
		builder.AddUnit(unit)
		k = hexStart + hexLen - 1
		start = k + 1
	}
	addSubstring(a, builder, s, start, length)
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
