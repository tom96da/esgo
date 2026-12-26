// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

import (
	"unicode/utf8"

	"github.com/tom96da/esgo/internal/chars"
)

// scanNumber scans a NumericLiteral, which may be a BigInt literal.
func (s *scanner) scanNumber() {
	start := s.pos
	text := s.text
	if text[start] == '0' && start+1 < len(text) {
		switch text[start+1] | ('a' - 'A') {
		case 'x':
			s.scanNonDecimal(start, hexBase)
			return
		case 'o':
			s.scanNonDecimal(start, octalBase)
			return
		case 'b':
			s.scanNonDecimal(start, binaryBase)
			return
		}
		if s.startsWith(start+1, "_") {
			s.fail(start+1, "a numeric separator cannot follow a leading 0")
		}
		if s.digitAt(start + 1) {
			s.scanLegacyOctalLike(start)
			return
		}
	}
	s.scanDecimal(start, start, false)
}

// scanNonDecimal scans a NonDecimalIntegerLiteral in base, which may have the BigInt suffix.
func (s *scanner) scanNonDecimal(start, base int) {
	digitsStart := start + len("0x")
	end := s.scanDigits(digitsStart, base)
	if end == digitsStart {
		s.fail(start, "missing digits after the base prefix")
	}
	if s.startsWith(end, "n") {
		s.finishNumber(tokenBigInt, start, end+1)
		return
	}
	s.finishNumber(tokenNumeric, start, end)
}

// scanLegacyOctalLike scans a LegacyOctalIntegerLiteral, or a NonOctalDecimalIntegerLiteral and what may follow it as
// a DecimalLiteral.
func (s *scanner) scanLegacyOctalLike(start int) {
	end := start + 1
	octal := true
	for end < len(s.text) && isDecimalDigit(s.text[end]) {
		octal = octal && s.text[end] <= lastOctalDigit
		end++
	}
	if s.startsWith(end, "_") {
		s.fail(end, "a legacy octal-like literal cannot have numeric separators")
	}
	if !octal {
		s.scanDecimal(start, end, true)
		return
	}
	if s.startsWith(end, "n") {
		s.fail(start, "a BigInt literal cannot be legacy octal")
	}
	s.finishNumber(tokenNumeric, start, end)
	s.tok.flags |= flagLegacyOctal
}

// scanDecimal scans a DecimalLiteral or a DecimalBigIntegerLiteral from start, whose integer part continues at i. A
// NonOctalDecimalIntegerLiteral, which legacy marks, allows no BigInt suffix.
func (s *scanner) scanDecimal(start, i int, legacy bool) {
	if i == start {
		i = s.scanDigits(i, decimalBase)
	}
	fraction := false
	if s.startsWith(i, ".") {
		fraction = true
		i = s.scanFraction(i + 1)
	}
	if i < len(s.text) && s.text[i]|('a'-'A') == 'e' {
		fraction = true
		i = s.scanExponent(start, i+1)
	}
	if s.startsWith(i, "n") {
		if fraction || legacy {
			s.fail(start, "invalid BigInt literal")
		}
		s.finishNumber(tokenBigInt, start, i+1)
		return
	}
	s.finishNumber(tokenNumeric, start, i)
	if legacy {
		s.tok.flags |= flagLegacyOctal
	}
}

func (s *scanner) scanFraction(i int) int {
	if s.startsWith(i, "_") {
		s.fail(i, "a numeric separator cannot follow the decimal point")
	}
	end := s.scanDigits(i, decimalBase)
	return end
}

func (s *scanner) scanExponent(start, i int) int {
	if s.startsWith(i, "+") || s.startsWith(i, "-") {
		i++
	}
	if s.startsWith(i, "_") {
		s.fail(i, "a numeric separator cannot start an exponent")
	}
	end := s.scanDigits(i, decimalBase)
	if end == i {
		s.fail(start, "missing exponent digits")
	}
	return end
}

// scanDigits scans digits of base with numeric separators from i, and returns where they end.
func (s *scanner) scanDigits(i, base int) int {
	separators := false
	digit := false
	for ; i < len(s.text); i++ {
		c := s.text[i]
		if c == '_' {
			if !digit {
				s.fail(i, "a numeric separator must sit between digits")
			}
			separators, digit = true, false
			continue
		}
		if chars.DigitValue(c) >= base {
			break
		}
		digit = true
	}
	if separators && !digit {
		s.fail(i-1, "a numeric literal cannot end with a numeric separator")
	}
	return i
}

// finishNumber ends a numeric token at end, where no IdentifierStart or digit may follow.
func (s *scanner) finishNumber(kind tokenKind, start, end int) {
	if end < len(s.text) {
		c := s.text[end]
		r, _ := utf8.DecodeRuneInString(s.text[end:])
		if isDecimalDigit(c) || c == '\\' || isIdentifierStartChar(r) {
			s.fail(end, "an identifier starts right after a numeric literal")
		}
	}
	s.tok.kind = kind
	s.tok.value = s.text[start:end]
	s.setEnd(end)
}
