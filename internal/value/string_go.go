// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package value

import (
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"
)

const (
	// An ASCII Go string of aliasMin bytes or more is shared instead of copied. Shorter ones get a header, which
	// keeps their hash and atom.
	aliasMin = 32

	highBits      uint64 = 0x8080_8080_8080_8080
	wordBytes            = 8
	surrogateLow         = 0xD800
	surrogateHigh        = 0xDC00
	surrogateEnd         = 0xE000
	firstAstral          = 0x10000
	surrogateBits        = 10
	surrogateMask        = 1<<surrogateBits - 1
	maxUnit              = 0xFFFF
	utf8TwoBytes         = 0x800
	utf8ThreeByte        = 3
	latin1UTF8Max        = 2
)

func asciiString(text string) bool {
	i := 0
	for ; i+wordBytes <= len(text); i += wordBytes {
		// Avoids a branch per byte.
		if *(*uint64)(unsafe.Pointer(unsafe.StringData(text[i:])))&highBits != 0 {
			return false
		}
	}
	for ; i < len(text); i++ {
		if text[i] >= asciiUnits {
			return false
		}
	}
	return true
}

func isASCII(b []byte) bool { return asciiString(unsafe.String(unsafe.SliceData(b), len(b))) }

// FromGo reports false for more than MaxLength code units. Invalid UTF-8 becomes U+FFFD, and a long ASCII text is
// shared, not copied.
func FromGo(text string) (String, bool) {
	n := len(text)
	if asciiString(text) {
		switch {
		case n == 0:
			return emptyString, true
		case n == 1:
			return unitStrings[text[0]], true
		case n > MaxLength:
			return String{}, false
		case n >= aliasMin:
			return String{p: unsafe.Pointer(unsafe.StringData(text)), w: lengthWord(n) | flagLatin1 | flagASCII}, true
		}
		s, b := allocLatin1(n)
		copy(b, text)
		s.w |= flagASCII
		return s, true
	}
	units, highest := 0, rune(0)
	for _, r := range text {
		units += utf16.RuneLen(r)
		highest = max(highest, r)
	}
	if units > MaxLength {
		return String{}, false
	}
	if highest < latin1Units {
		s, b := allocLatin1(units)
		i := 0
		for _, r := range text {
			b[i] = byte(r & byteMask)
			i++
		}
		return s, true
	}
	s, u := allocUTF16(units)
	u = u[:0] // The capacity is exactly units, so appending writes into the payload.
	for _, r := range text {
		u = utf16.AppendRune(u, r)
	}
	s.w |= flagWide
	return s, true
}

// ToGo returns s as UTF-8 text. A lone surrogate becomes U+FFFD. An ASCII s is returned without copying.
func (s String) ToGo() string {
	str := s.flat()
	if str.Len() == 0 {
		return ""
	}
	if str.isLatin1() {
		b := str.bytes()
		if str.w&flagASCII != 0 || isASCII(b) {
			return unsafe.String(&b[0], len(b))
		}
		out := make([]byte, 0, latin1UTF8Max*len(b))
		for _, c := range b {
			out = utf8.AppendRune(out, rune(c))
		}
		return unsafe.String(&out[0], len(out))
	}
	return utf16ToGo(str.units())
}

func utf16ToGo(units []uint16) string {
	size := 0
	for _, c := range units {
		switch {
		case c < asciiUnits:
			size++
		case c < utf8TwoBytes:
			size += 2
		default:
			size += utf8ThreeByte // A pair takes four bytes for its two units, and a lone surrogate three.
		}
	}
	out := make([]byte, 0, size) // Avoids growing the buffer while encoding.
	for i := 0; i < len(units); i++ {
		r := rune(units[i])
		if isLead(units[i]) && i+1 < len(units) && isTrail(units[i+1]) {
			r = combine(units[i], units[i+1])
			i++
		} else if isSurrogate(units[i]) {
			r = utf8.RuneError
		}
		out = utf8.AppendRune(out, r)
	}
	return unsafe.String(&out[0], len(out))
}

func isLead(c uint16) bool      { return c-surrogateLow < surrogateHigh-surrogateLow }
func isTrail(c uint16) bool     { return c-surrogateHigh < surrogateEnd-surrogateHigh }
func isSurrogate(c uint16) bool { return c-surrogateLow < surrogateEnd-surrogateLow }

func combine(lead, trail uint16) rune {
	return (rune(lead)-surrogateLow)<<surrogateBits + rune(trail) - surrogateHigh + firstAstral
}
