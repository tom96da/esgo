// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

// Package ucd holds the case conversions and the normalization of the Unicode Standard, with the data that Go's
// unicode package does not have, of the Unicode version of that package.
package ucd

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/tom96da/esgo/internal/chars"
)

//go:generate go run ./gen -version 17.0.0 -tag go1.27 -out tables_17.go
//go:generate go run ./gen -version 15.0.0 -tag !go1.27 -out tables_15.go

// row says what neighboring characters from first on map to, one after the other. The text has a character for each, or
// parts between separators.
type row struct {
	first rune
	text  string
}

// separator is in no mapping to several characters.
const separator = "|"

// rowOf returns the last row that starts at r or before it, and false when there is none.
func rowOf(rows []row, r rune) (row, bool) {
	i, found := slices.BinarySearchFunc(rows, r, func(x row, r rune) int { return cmp.Compare(x.first, r) })
	if found {
		return rows[i], true
	}
	if i == 0 {
		return row{}, false
	}
	return rows[i-1], true
}

// single returns the character that r maps to in rows that have one for each, and false when r has no mapping.
func single(rows []row, r rune) (rune, bool) {
	found, ok := rowOf(rows, r)
	if !ok {
		return 0, false
	}
	at := found.first
	for _, to := range found.text {
		if at == r {
			return to, true
		}
		at++
	}
	return 0, false
}

// several returns the characters that r maps to in rows that have separators, and an empty string when r has no
// mapping.
func several(rows []row, r rune) string {
	found, ok := rowOf(rows, r)
	if !ok {
		return ""
	}
	text := found.text
	for range r - found.first {
		if _, text, ok = strings.Cut(text, separator); !ok {
			return ""
		}
	}
	text, _, _ = strings.Cut(text, separator)
	return text
}

const (
	surrogateFirst = 0xD800
	surrogateLast  = 0xDFFF
)

// pairUnits is the number of code units of a surrogate pair.
const pairUnits = 2

// codePointAt returns the code point at i, which is a lone surrogate by itself, and its number of code units.
func codePointAt(text []uint16, i int) (rune, int) {
	if chars.IsLead(text[i]) && i+1 < len(text) && chars.IsTrail(text[i+1]) {
		return chars.UTF16SurrogatePairToCodePoint(text[i], text[i+1]), pairUnits
	}
	return rune(text[i]), 1
}

// codePointBefore returns the code point that ends before i, which is a lone surrogate by itself, and its number of
// code units.
func codePointBefore(text []uint16, i int) (rune, int) {
	if i >= pairUnits && chars.IsTrail(text[i-1]) && chars.IsLead(text[i-2]) {
		return chars.UTF16SurrogatePairToCodePoint(text[i-2], text[i-1]), pairUnits
	}
	return rune(text[i-1]), 1
}

// appendCodePoint appends a code point, which may be a lone surrogate.
func appendCodePoint(text []uint16, r rune) []uint16 {
	if r <= math.MaxUint16 {
		return append(text, uint16(r)) //nolint:gosec // it fits in a code unit
	}
	return utf16.AppendRune(text, r)
}

func appendString(text []uint16, s string) []uint16 {
	for _, r := range s {
		text = appendCodePoint(text, r)
	}
	return text
}
