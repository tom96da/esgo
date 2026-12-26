// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package value

import (
	"bytes"
	"slices"
	"unsafe"

	"github.com/tom96da/esgo/internal/ucd"
)

const caseDistance = 'a' - 'A'

// The characters of Latin-1 around its letters, and those whose uppercase is elsewhere.
const (
	microSign          = 0xB5
	firstAccented      = 0xC0
	multiplicationSign = 0xD7
	sharpS             = 0xDF
	divisionSign       = 0xF7
	yDiaeresis         = 0xFF
)

// ToLower returns s in lowercase, by the mappings that do not depend on a language.
//
// It calls checkpoint all along for a text that is not Latin-1, and reports false if the result would be longer
// than the longest string.
func (s String) ToLower(checkpoint func()) (String, bool) {
	str := s.flat()
	if str.isLatin1() {
		return str.mapLatin1(lowerLatin1), true
	}
	return str.converted(ucd.ToLower(str.units(), MaxLength, checkpoint))
}

// ToUpper returns s in uppercase, by the mappings that do not depend on a language.
//
// It calls checkpoint all along for a text that is not Latin-1, and reports false if the result would be longer
// than the longest string.
func (s String) ToUpper(checkpoint func()) (String, bool) {
	str := s.flat()
	if !str.isLatin1() {
		return str.converted(ucd.ToUpper(str.units(), MaxLength, checkpoint))
	}
	if slices.ContainsFunc(str.bytes(), upperLeavesLatin1) {
		return str.converted(ucd.ToUpper(str.ToUTF16(), MaxLength, checkpoint))
	}
	if count := bytes.Count(str.bytes(), []byte{sharpS}); count > 0 {
		return str.upperWithSharpS(count)
	}
	return str.mapLatin1(upperLatin1), true
}

// upperWithSharpS is for a flat Latin-1 s that has the sharp s count times, each of which becomes two letters.
func (s String) upperWithSharpS(count int) (String, bool) {
	if s.Len() > MaxLength-count {
		return String{}, false
	}
	out, mapped := allocLatin1(s.Len() + count)
	i := 0
	for _, c := range s.bytes() {
		if c == sharpS {
			mapped[i] = 'S'
			i++
			c = 's'
		}
		mapped[i] = upperLatin1(c)
		i++
	}
	return out, true
}

// Normalize calls checkpoint all along for a text that is not Latin-1, and reports false if the result would be longer
// than the longest string.
func (s String) Normalize(form ucd.Form, checkpoint func()) (String, bool) {
	str := s.flat()
	if !str.isLatin1() {
		return str.converted(ucd.Normalize(form, str.units(), MaxLength, checkpoint))
	}
	if form == ucd.NFC || !slices.ContainsFunc(str.bytes(), func(c byte) bool { return c >= asciiUnits }) {
		// Avoids the conversion, as no character of Latin-1 is composed with another, and ASCII has no mapping.
		return str, true
	}
	return str.converted(ucd.Normalize(form, str.ToUTF16(), MaxLength, checkpoint))
}

// converted returns the string of units, which is the flat s itself when units are its own. It passes on the report of
// a conversion that its result is too long.
func (s String) converted(units []uint16, ok bool) (String, bool) {
	if !ok {
		return String{}, false
	}
	if !s.isLatin1() && unsafe.SliceData(units) == unsafe.SliceData(s.units()) {
		return s, true
	}
	return FromUTF16(units)
}

// mapLatin1 returns the flat Latin-1 s with each character mapped, which is s itself when nothing changes.
func (s String) mapLatin1(mapping func(c byte) byte) String {
	if s.Len() == 0 {
		return s
	}
	units := s.bytes()
	first := slices.IndexFunc(units, func(c byte) bool { return mapping(c) != c })
	if first < 0 {
		return s
	}
	out, mapped := allocLatin1(len(units))
	copy(mapped, units[:first])
	for i, c := range units[first:] {
		mapped[first+i] = mapping(c)
	}
	out.w |= s.w & flagASCII
	return out
}

func lowerLatin1(c byte) byte {
	if c >= 'A' && c <= 'Z' || c >= firstAccented && c < sharpS && c != multiplicationSign {
		return c + caseDistance
	}
	return c
}

// upperLatin1 is not for the sharp s and the characters that leave Latin-1.
func upperLatin1(c byte) byte {
	if c >= 'a' && c <= 'z' || c > sharpS && c < yDiaeresis && c != divisionSign {
		return c - caseDistance
	}
	return c
}

func upperLeavesLatin1(c byte) bool { return c == microSign || c == yDiaeresis }
