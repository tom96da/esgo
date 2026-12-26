// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

// Package chars holds the forms of text that both the frontend and the runtime read or write.
package chars

import (
	"cmp"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	leadMin       = 0xD800
	trailMin      = 0xDC00
	surrogateEnd  = 0xE000
	supplementary = 0x10000
	surrogateBits = 10
	surrogateMask = 1<<surrogateBits - 1
)

func IsLead(c uint16) bool      { return c-leadMin < trailMin-leadMin }
func IsTrail(c uint16) bool     { return c-trailMin < surrogateEnd-trailMin }
func IsSurrogate(c uint16) bool { return c-leadMin < surrogateEnd-leadMin }

// Combine returns the code point of a surrogate pair.
func Combine(lead, trail uint16) rune {
	return (rune(lead)-leadMin)<<surrogateBits + rune(trail) - trailMin + supplementary
}

// Pair returns the lead and the trail surrogate of a code point from U+10000 on.
func Pair(r rune) (uint16, uint16) {
	r -= supplementary
	return uint16(r>>surrogateBits&surrogateMask) + leadMin, uint16(r&surrogateMask) + trailMin
}

// WTF-8 is UTF-8 in which a lone surrogate takes the three bytes that UTF-8 gives other code points of its size. The
// frontend writes string literals in it, and the runtime reads them back without losing a lone surrogate.

// SurrogateLen is the length of a surrogate in WTF-8.
const SurrogateLen = 3

const (
	surrogateFirst    = 0xED // The first byte of every surrogate.
	surrogateSecond   = 0xA0 // The least second byte of a surrogate.
	leadSecondMax     = 0xAF // The greatest second byte of a lead surrogate.
	threeByteFirst    = 0xE0 // The marker of a first byte that starts three bytes.
	continuationMin   = 0x80 // The least continuation byte.
	continuationMax   = 0xBF // The greatest continuation byte.
	continuationBits  = 0x3F // The bits of a code point that a continuation byte holds.
	continuationShift = 6    // The bits that each continuation byte takes.
	firstShift        = 12   // The bits that the two continuation bytes of a three-byte form take.
)

// AppendRune appends a code point, which may be a surrogate, to WTF-8 text. A trail surrogate that follows a lead
// surrogate joins it into one code point, as the two code units of a string would.
func AppendRune(b []byte, r rune) []byte {
	if r < leadMin || r >= surrogateEnd {
		return utf8.AppendRune(b, r)
	}
	if r >= trailMin {
		if lead, ok := trailingLead(b); ok {
			return utf8.AppendRune(b[:len(b)-SurrogateLen], Combine(lead, uint16(r)))
		}
	}
	return AppendSurrogate(b, uint16(r))
}

// AppendSurrogate appends the WTF-8 form of a lone surrogate.
func AppendSurrogate(b []byte, c uint16) []byte {
	//nolint:gosec // each byte takes only the bits of the surrogate that belong to it
	return append(b, byte(threeByteFirst|c>>firstShift), byte(continuationMin|c>>continuationShift&continuationBits),
		byte(continuationMin|c&continuationBits))
}

// trailingLead returns the lead surrogate that the WTF-8 text b ends with.
func trailingLead(b []byte) (uint16, bool) {
	n := len(b)
	if n < SurrogateLen || b[n-3] != surrogateFirst || b[n-2] < surrogateSecond || b[n-2] > leadSecondMax {
		return 0, false
	}
	return leadMin | uint16(b[n-2]&continuationBits)<<continuationShift | uint16(b[n-1]&continuationBits), true
}

// SurrogateAt returns the surrogate that the three bytes of s at i encode, and false if they encode none.
func SurrogateAt(s string, i int) (uint16, bool) {
	if i+SurrogateLen > len(s) || s[i] != surrogateFirst || s[i+1] < surrogateSecond || s[i+1] > continuationMax ||
		s[i+2] < continuationMin || s[i+2] > continuationMax {
		return 0, false
	}
	return leadMin | uint16(s[i+1]&continuationBits)<<continuationShift | uint16(s[i+2]&continuationBits), true
}

// CompareCodeUnits compares two WTF-8 texts by the order of their UTF-16 code units.
func CompareCodeUnits(a, b string) int {
	left, right := unitReader{s: a}, unitReader{s: b}
	for {
		lunit, lok := left.next()
		runit, rok := right.next()
		switch {
		case !lok && !rok:
			return 0
		case !lok:
			return -1
		case !rok:
			return 1
		case lunit != runit:
			return cmp.Compare(lunit, runit)
		}
	}
}

// unitReader reads the UTF-16 code units of WTF-8 text. Avoids a copy of the text in UTF-16.
type unitReader struct {
	s     string
	i     int
	units [2]uint16
	n     int // The units of the last code point that are still to be read, from the end of units.
}

func (r *unitReader) next() (uint16, bool) {
	if r.n > 0 {
		r.n--
		return r.units[1], true
	}
	if r.i >= len(r.s) {
		return 0, false
	}
	if c, ok := SurrogateAt(r.s, r.i); ok {
		r.i += SurrogateLen
		return c, true
	}
	c, size := utf8.DecodeRuneInString(r.s[r.i:])
	r.i += size
	units := utf16.AppendRune(r.units[:0], c)
	r.n = len(units) - 1
	return units[0], true
}

// HasSurrogate reports whether WTF-8 text encodes a surrogate, which a well-formed string does not.
func HasSurrogate(s string) bool {
	for i := range len(s) {
		if _, ok := SurrogateAt(s, i); ok {
			return true
		}
	}
	return false
}

// NotDigit is what DigitValue returns for a character that is no digit in any radix up to 36.
const NotDigit = 36

// DigitValue returns the value of a digit in any radix up to 36, in either case, and NotDigit for any other byte.
func DigitValue(c byte) int {
	const letters = 10
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'z':
		return int(c-'a') + letters
	case c >= 'A' && c <= 'Z':
		return int(c-'A') + letters
	}
	return NotDigit
}

const (
	zeroWidthNoBreakSpace = 0xFEFF
	noBreakSpace          = 0xA0
	oghamSpace            = 0x1680
	enQuad                = 0x2000
	hairSpace             = 0x200A
	narrowNoBreakSpace    = 0x202F
	mathSpace             = 0x205F
	ideographicSpace      = 0x3000
	lineSeparator         = 0x2028
	paragraphSeparator    = 0x2029
)

func IsWhiteSpace(r rune) bool {
	// The characters of Zs, from the space on, are written out, which avoids a search of a table for each character.
	switch r {
	case '\t', '\v', '\f', zeroWidthNoBreakSpace,
		' ', noBreakSpace, oghamSpace, narrowNoBreakSpace, mathSpace, ideographicSpace:
		return true
	}
	return r >= enQuad && r <= hairSpace
}

func IsLineTerminator(r rune) bool {
	return r == '\n' || r == '\r' || r == lineSeparator || r == paragraphSeparator
}

func IsStrWhiteSpaceChar(r rune) bool { return IsWhiteSpace(r) || IsLineTerminator(r) }

// MaxQuotedUnits is how many UTF-16 code units a message keeps of a name or a string as a JavaScript string literal
// writes it, so that a quoted value fits in one line of a traditional terminal of 80 columns.
const MaxQuotedUnits = 75

// Quote returns s in double quotes for a message, as a JavaScript string literal writes it, cut after MaxQuotedUnits
// code units of that form, with "..." before the closing quote.
func Quote(s string) string {
	kept, cut := Cut(s)
	if cut {
		return `"` + kept + `..."`
	}
	return `"` + kept + `"`
}

// Cut returns s as a JavaScript string literal writes it, without the quotes, cut after MaxQuotedUnits code units of
// that form where it splits neither an escape nor a surrogate pair, and whether it cut any. It escapes the controls and
// the line and paragraph separators too. The text then stays on one line and cannot steer a terminal.
func Cut(s string) (string, bool) {
	plain := 0
	for plain < len(s) && plain <= MaxQuotedUnits && isPlainASCII(s[plain]) { // Avoids building a plain ASCII name.
		plain++
	}
	if plain > MaxQuotedUnits {
		return s[:MaxQuotedUnits], true
	}
	if plain == len(s) {
		return s, false
	}
	var b strings.Builder
	b.WriteString(s[:plain])
	units := plain
	for i := plain; i < len(s); {
		written, size := literalAt(s, i)
		n := 0
		for _, r := range written {
			n += utf16.RuneLen(r)
		}
		if units+n > MaxQuotedUnits {
			return b.String(), true
		}
		b.WriteString(written)
		units, i = units+n, i+size
	}
	return b.String(), false
}

// isPlainASCII reports whether a JavaScript string literal writes the byte c as it is, as one code unit.
func isPlainASCII(c byte) bool { return c >= ' ' && c < utf8.RuneSelf-1 && c != '"' && c != '\\' }

// literalAt returns how a JavaScript string literal writes the character of s at i, and its size in s.
func literalAt(s string, i int) (string, int) {
	if u, ok := SurrogateAt(s, i); ok {
		return fmt.Sprintf(`\u%04x`, u), SurrogateLen
	}
	r, size := utf8.DecodeRuneInString(s[i:])
	switch r {
	case '"':
		return `\"`, size
	case '\\':
		return `\\`, size
	case '\b':
		return `\b`, size
	case '\t':
		return `\t`, size
	case '\n':
		return `\n`, size
	case '\v':
		return `\v`, size
	case '\f':
		return `\f`, size
	case '\r':
		return `\r`, size
	}
	if unicode.IsControl(r) || r == lineSeparator || r == paragraphSeparator {
		return fmt.Sprintf(`\u%04x`, r), size
	}
	return s[i : i+size], size
}
