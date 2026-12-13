// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

import (
	"unicode"
	"unicode/utf8"
)

const (
	tab                = '\t'
	lineTabulation     = '\v'
	formFeed           = '\f'
	noBreakSpace       = 0xA0
	zeroWidthNoBreak   = 0xFEFF
	zeroWidthNonJoiner = 0x200C
	zeroWidthJoiner    = 0x200D
	lineSeparator      = 0x2028
	paragraphSeparator = 0x2029
	maxBMP             = 0xFFFF
	maxCodePoint       = 0x10FFFF
)

// lineSeparatorUTF8 is LS, and PS differs from it only in its last byte.
const lineSeparatorUTF8 = "\u2028"

// isLSOrPSAt reports whether LS or PS starts at text[i].
func isLSOrPSAt(text string, i int) bool {
	return i+2 < len(text) && text[i] == lineSeparatorUTF8[0] && text[i+1] == lineSeparatorUTF8[1] &&
		(text[i+2] == lineSeparatorUTF8[2] || text[i+2] == lineSeparatorUTF8[2]+1)
}

func isLineTerminator(r rune) bool {
	return r == '\n' || r == '\r' || r == lineSeparator || r == paragraphSeparator
}

// isLineTerminatorAt reports whether a line terminator starts at text[i].
func isLineTerminatorAt(text string, i int) bool {
	return text[i] == '\n' || text[i] == '\r' || isLSOrPSAt(text, i)
}

func isWhiteSpace(r rune) bool {
	switch r {
	case tab, lineTabulation, formFeed, ' ', noBreakSpace, zeroWidthNoBreak:
		return true
	}
	return r >= utf8.RuneSelf && unicode.Is(unicode.Zs, r)
}

func isASCIIIDStart[C byte | rune](c C) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || c == '$' || c == '_'
}

func isASCIIIDPart[C byte | rune](c C) bool { return isASCIIIDStart(c) || isDecimalDigit(c) }

func isDecimalDigit[C byte | rune](c C) bool { return '0' <= c && c <= '9' }

// isIDStart is IdentifierStartChar, where UnicodeIDStart is the ID_Start property of Unicode.
func isIDStart(r rune) bool {
	if r < utf8.RuneSelf {
		return isASCIIIDStart(r)
	}
	return unicode.In(r, unicode.L, unicode.Nl, unicode.Other_ID_Start) &&
		!unicode.In(r, unicode.Pattern_Syntax, unicode.Pattern_White_Space)
}

// isIDPart is IdentifierPartChar, where UnicodeIDContinue is the ID_Continue property of Unicode.
func isIDPart(r rune) bool {
	if r < utf8.RuneSelf {
		return isASCIIIDPart(r)
	}
	if r == zeroWidthNonJoiner || r == zeroWidthJoiner {
		return true
	}
	return unicode.In(r, unicode.L, unicode.Nl, unicode.Other_ID_Start, unicode.Mn, unicode.Mc, unicode.Nd,
		unicode.Pc, unicode.Other_ID_Continue) &&
		!unicode.In(r, unicode.Pattern_Syntax, unicode.Pattern_White_Space)
}

const (
	minSurrogate        = 0xD800
	minLowSurrogate     = 0xDC00
	maxSurrogate        = 0xDFFF
	firstSupplementary  = 0x10000
	surrogateBits       = 10
	wtf8SurrogateLen    = 3
	wtf8SurrogateLead   = 0xED
	wtf8SurrogateSecond = 0xA0 // The least second byte of a surrogate.
	wtf8LeadSecondMax   = 0xAF // The greatest second byte of a lead surrogate.
	threeByteLead       = 0xE0
	continuationMin     = 0x80
	continuationBits    = 0x3F
	continuationShift   = 6
	leadShift           = 12
)

// hexValue returns the value of a hexadecimal digit, and -1 for another byte.
func hexValue(c byte) rune {
	switch {
	case '0' <= c && c <= '9':
		return rune(c - '0')
	case 'a' <= c && c <= 'f':
		return rune(c-'a') + decimalBase
	case 'A' <= c && c <= 'F':
		return rune(c-'A') + decimalBase
	}
	return -1
}

// appendCodeUnit appends a code point to WTF-8 text. A trail surrogate that follows a lead surrogate joins it into
// one code point, as the two code units of a string would.
func appendCodeUnit(b []byte, r rune) []byte {
	if r < minSurrogate || r > maxSurrogate {
		return utf8.AppendRune(b, r)
	}
	if r >= minLowSurrogate {
		if lead, ok := trailingLeadSurrogate(b); ok {
			b = b[:len(b)-wtf8SurrogateLen]
			return utf8.AppendRune(b, firstSupplementary+(lead-minSurrogate)<<surrogateBits+(r-minLowSurrogate))
		}
	}
	//nolint:gosec // each byte takes only the bits of the surrogate that belong to it
	return append(b, byte(threeByteLead|r>>leadShift),
		byte(continuationMin|(r>>continuationShift)&continuationBits), byte(continuationMin|r&continuationBits))
}

// trailingLeadSurrogate returns the lead surrogate that the WTF-8 text b ends with.
func trailingLeadSurrogate(b []byte) (rune, bool) {
	n := len(b)
	if n < wtf8SurrogateLen || b[n-3] != wtf8SurrogateLead || b[n-2] < wtf8SurrogateSecond || b[n-2] > wtf8LeadSecondMax {
		return 0, false
	}
	return minSurrogate | rune(b[n-2]&continuationBits)<<continuationShift | rune(b[n-1]&continuationBits), true
}

// hasLoneSurrogate reports whether WTF-8 text holds a surrogate code point, which a well-formed string does not.
func hasLoneSurrogate(s string) bool {
	for i := 0; i+2 < len(s); i++ {
		if s[i] == wtf8SurrogateLead && s[i+1] >= wtf8SurrogateSecond {
			return true
		}
	}
	return false
}
