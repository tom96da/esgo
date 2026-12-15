// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

import (
	"strings"
	"unicode/utf8"

	"github.com/tom96da/esgo/internal/chars"
)

const (
	hexBase     = 16
	octalBase   = 8
	binaryBase  = 2
	decimalBase = 10
	hex2Digits  = 2
	hex4Digits  = 4
)

const (
	maxOctalEscape  = 3    // A LegacyOctalEscapeSequence has at most three digits.
	firstShortOctal = '4'  // A LegacyOctalEscapeSequence that starts with 4 to 7 has at most two digits.
	lastOctalDigit  = '7'  // The greatest digit of base 8.
	nulCharacter    = 0x00 // The value of the escape \0.
	escapeSize      = 2    // A backslash and the character after it.
)

// scanString scans a StringLiteral quoted by q.
func (s *scanner) scanString(quote byte) {
	start := s.pos
	text := s.text
	i := start + 1
	for i < len(text) && text[i] != quote && text[i] != '\\' && text[i] != '\n' && text[i] != '\r' {
		i++
	}
	if i < len(text) && text[i] == quote { // Avoids copying a string without escapes, whose value is its source text.
		s.tok.kind = tokenString
		s.tok.value = text[start+1 : i]
		s.setEnd(i + 1)
		return
	}
	buf := s.buf[:0]
	buf = append(buf, text[start+1:i]...)
	for {
		if i >= len(text) || text[i] == '\n' || text[i] == '\r' {
			s.fail(start, "unterminated string literal")
		}
		if text[i] == quote {
			break
		}
		if text[i] != '\\' {
			buf = append(buf, text[i])
			i++
			continue
		}
		buf, i = s.stringEscape(buf, i)
	}
	s.buf = buf
	s.tok.kind = tokenString
	s.tok.value = string(buf)
	s.setEnd(i + 1)
}

// stringEscape decodes the escape sequence or line continuation of a string at i, which holds the backslash.
func (s *scanner) stringEscape(buf []byte, i int) ([]byte, int) {
	if i+1 >= len(s.text) {
		s.fail(i, "unterminated string literal")
	}
	if value, size, ok := s.commonEscape(i + 1); ok {
		return chars.AppendRune(buf, value), i + 1 + size
	}
	c := s.text[i+1]
	switch {
	case c == 'x' || c == 'u':
		s.fail(i, "invalid escape sequence")
	case c == '0' && !s.digitAt(i+escapeSize):
		return append(buf, nulCharacter), i + escapeSize
	case '0' <= c && c <= lastOctalDigit:
		s.tok.flags |= flagOctalEscape
		return s.legacyOctalEscape(buf, i+1)
	case c == '8' || c == '9':
		s.tok.flags |= flagOctalEscape // A NonOctalDecimalEscapeSequence, which strict mode code also forbids.
		return append(buf, c), i + escapeSize
	}
	return s.characterEscape(buf, i+1)
}

func (s *scanner) digitAt(i int) bool { return i < len(s.text) && isDecimalDigit(s.text[i]) }

// commonEscape decodes the escapes that strings and templates share, a single character escape and a valid \x or \u
// escape, at i after the backslash. It returns the value and the length after the backslash.
func (s *scanner) commonEscape(i int) (rune, int, bool) {
	c := s.text[i]
	switch c {
	case 'b':
		return '\b', 1, true
	case 't':
		return '\t', 1, true
	case 'n':
		return '\n', 1, true
	case 'v':
		return '\v', 1, true
	case 'f':
		return '\f', 1, true
	case 'r':
		return '\r', 1, true
	case 'x':
		if i+hex2Digits < len(s.text) {
			if hi, lo := chars.DigitValue(s.text[i+1]), chars.DigitValue(s.text[i+2]); hi < hexBase && lo < hexBase {
				return rune(hi*hexBase + lo), 1 + hex2Digits, true //nolint:gosec // two digits below 16 make a byte
			}
		}
	case 'u':
		if r, end, ok := s.unicodeEscape(i + 1); ok {
			return r, end - i, true
		}
	}
	return 0, 0, false
}

// legacyOctalEscape decodes the LegacyOctalEscapeSequence at i.
func (s *scanner) legacyOctalEscape(buf []byte, i int) ([]byte, int) {
	digits := maxOctalEscape
	if s.text[i] >= firstShortOctal {
		digits--
	}
	var value rune
	j := i
	for ; j < i+digits && j < len(s.text) && '0' <= s.text[j] && s.text[j] <= lastOctalDigit; j++ {
		value = value*octalBase + rune(s.text[j]-'0')
	}
	return chars.AppendRune(buf, value), j
}

// characterEscape decodes a NonEscapeCharacter or a line continuation at i.
func (s *scanner) characterEscape(buf []byte, i int) ([]byte, int) {
	c := s.text[i]
	switch {
	case c == '\r' && s.startsWith(i, "\r\n"):
		return buf, i + len("\r\n")
	case c == '\r' || c == '\n':
		return buf, i + 1
	case c < utf8.RuneSelf:
		return append(buf, c), i + 1
	}
	r, size := utf8.DecodeRuneInString(s.text[i:])
	if r == lineSeparator || r == paragraphSeparator {
		return buf, i + size
	}
	return utf8.AppendRune(buf, r), i + size
}

// scanTemplate scans the template characters after the backtick or the brace at start, up to a backtick or a
// substitution. The token starts with a backtick when head is set.
func (s *scanner) scanTemplate(start int, head bool) {
	s.setStart(start)
	text := s.text
	i := start + 1
	buf := s.buf[:0]
	for {
		if i >= len(text) {
			s.fail(start, "unterminated template literal")
		}
		c := text[i]
		switch {
		case c == '`':
			s.endTemplate(head, false, buf, i+1)
			return
		case c == '$' && s.startsWith(i+1, "{"):
			s.endTemplate(head, true, buf, i+len("${"))
			return
		case c == '\r':
			// The TV of a template normalizes CR and CRLF to LF.
			buf = append(buf, '\n')
			i++
			if s.startsWith(i, "\n") {
				i++
			}
		case c == '\\':
			buf, i = s.templateEscape(buf, i)
		default:
			buf = append(buf, c)
			i++
		}
	}
}

func (s *scanner) endTemplate(head, substitution bool, buf []byte, end int) {
	s.buf = buf
	switch {
	case head && substitution:
		s.tok.kind = tokenTemplateHead
	case head:
		s.tok.kind = tokenNoSubstitutionTemplate
	case substitution:
		s.tok.kind = tokenTemplateMiddle
	default:
		s.tok.kind = tokenTemplateTail
	}
	if s.tok.flags&flagNotEscape == 0 {
		s.tok.value = string(buf)
	}
	s.setEnd(end)
}

// templateEscape decodes the escape at i of a template. A NotEscapeSequence leaves the cooked value undefined, which
// only a tagged template allows.
func (s *scanner) templateEscape(buf []byte, i int) ([]byte, int) {
	if i+1 >= len(s.text) {
		s.fail(i, "unterminated template literal")
	}
	if value, size, ok := s.commonEscape(i + 1); ok {
		return chars.AppendRune(buf, value), i + 1 + size
	}
	c := s.text[i+1]
	switch {
	case c == '0' && !s.digitAt(i+escapeSize):
		return append(buf, nulCharacter), i + escapeSize
	case isDecimalDigit(c) || c == 'x' || c == 'u':
		s.notEscape(i)
		return buf, i + escapeSize
	}
	return s.characterEscape(buf, i+1)
}

func (s *scanner) notEscape(i int) {
	if s.tok.flags&flagNotEscape == 0 {
		s.tok.flags |= flagNotEscape
		s.tok.notEscapeAt = Pos(i) //nolint:gosec // Parse limits the text to a Pos
	}
}

// rescanTemplate scans the } token at rbrace as the start of a TemplateMiddle or a TemplateTail.
func (s *scanner) rescanTemplate(rbrace Pos) {
	newline := s.tok.newline
	s.tok = token{newline: newline}
	s.scanTemplate(int(rbrace), false)
}

// rescanRegExp scans the / or /= token at start as a RegularExpressionLiteral. The parser validates the pattern.
func (s *scanner) rescanRegExp(start Pos) {
	end := s.regExpBodyEnd(int(start))
	flagsStart := end + 1
	s.pos = flagsStart
	for s.pos < len(s.text) && s.atIdentifierPart() {
		if s.text[s.pos] == '\\' {
			s.fail(s.pos, "a regular expression flag cannot be an escape")
		}
		_, size := utf8.DecodeRuneInString(s.text[s.pos:])
		s.pos += size
	}
	s.tok.kind = tokenRegExp
	s.tok.value = s.text[int(start)+1 : end]
	s.tok.regExpFlags = s.text[flagsStart:s.pos]
	s.setEnd(s.pos)
}

// regExpBodyEnd returns the offset of the / that ends the body of a regular expression literal starting at start.
func (s *scanner) regExpBodyEnd(start int) int {
	inClass := false
	for i := start + 1; ; i++ {
		if i >= len(s.text) || isLineTerminatorAt(s.text, i) {
			s.fail(start, "unterminated regular expression literal")
		}
		switch s.text[i] {
		case '\\':
			i++
			if i >= len(s.text) || isLineTerminatorAt(s.text, i) {
				s.fail(start, "unterminated regular expression literal")
			}
		case '[':
			inClass = true
		case ']':
			inClass = false
		case '/':
			if !inClass {
				return i
			}
		}
	}
}

// atIdentifierPart reports whether an IdentifierPartChar or a backslash is at the current position.
func (s *scanner) atIdentifierPart() bool {
	c := s.text[s.pos]
	if c == '\\' || c < utf8.RuneSelf {
		return c == '\\' || isASCIIIDPart(c)
	}
	r, _ := utf8.DecodeRuneInString(s.text[s.pos:])
	return isIDPart(r)
}

// templateRaw returns the TRV of template characters as they appear in the source, where CR and CRLF become LF.
func templateRaw(text string) string {
	if !strings.Contains(text, "\r") {
		return text
	}
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}
