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
