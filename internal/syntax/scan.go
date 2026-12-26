// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

import (
	"strings"
	"unicode/utf8"

	"github.com/tom96da/esgo/internal/chars"
)

// scanner reads the input elements of a source text. It is a value, so that the parser can look ahead by copying it.
// It scans with the goal InputElementDiv, and the parser rescans a / as a regular expression and a } as the rest of a
// template where the grammar expects them.
type scanner struct {
	file   *File
	text   string
	pos    int
	module bool // A module has no HTML-like comments.
	tok    token
	// The first token sets scanned, after which an HTML close comment starts only at the start of a line.
	scanned bool
	buf     []byte // Reused for decoding values with escapes.
}

func (s *scanner) fail(off int, msg string) {
	raise(NewError(s.file, Pos(off), msg, nil)) //nolint:gosec // a text is limited to what a Pos holds
}

func (s *scanner) setStart(off int) { s.tok.start = Pos(off) } //nolint:gosec // Parse limits the text to a Pos

func (s *scanner) setEnd(off int) {
	s.pos = off
	s.tok.end = Pos(off) //nolint:gosec // Parse limits the text to a Pos
}

// next scans the next token.
func (s *scanner) next() {
	newline := s.skipSpace()
	t := &s.tok
	*t = token{newline: newline}
	s.setStart(s.pos)
	s.scanned = true
	if s.pos >= len(s.text) {
		s.setEnd(s.pos)
		return
	}
	c := s.text[s.pos]
	switch {
	case c == '"' || c == '\'':
		s.scanString(c)
	case c == '`':
		s.scanTemplate(s.pos, true)
	case isDecimalDigit(c) || c == '.' && s.pos+1 < len(s.text) && isDecimalDigit(s.text[s.pos+1]):
		s.scanNumber()
	case c == '#':
		s.scanPrivateIdentifier()
	case isASCIIIDStart(c) || c == '\\' || c >= utf8.RuneSelf:
		s.scanIdentifierOrReservedWord()
	default:
		s.scanPunctuator(c)
	}
}

// punctuator is the spelling of a punctuator, where the candidates for one first byte are listed longest first.
type punctuator struct {
	text string
	kind tokenKind
}

//nolint:gochecknoglobals // a fixed table of the punctuators by their first byte, read for every punctuator
var punctuators = [utf8.RuneSelf][]punctuator{
	'{': {{"{", tokenLeftBrace}},
	'}': {{"}", tokenRightBrace}},
	'(': {{"(", tokenLeftParen}},
	')': {{")", tokenRightParen}},
	'[': {{"[", tokenLeftBracket}},
	']': {{"]", tokenRightBracket}},
	'.': {{"...", tokenEllipsis}, {".", tokenDot}},
	';': {{";", tokenSemicolon}},
	',': {{",", tokenComma}},
	'<': {{"<<=", tokenShiftLeftAssign}, {"<<", tokenShiftLeft}, {"<=", tokenLessEqual}, {"<", tokenLess}},
	'>': {
		{">>>=", tokenUnsignedShiftRightAssign},
		{">>>", tokenUnsignedShiftRight},
		{">>=", tokenShiftRightAssign},
		{">>", tokenShiftRight},
		{">=", tokenGreaterEqual},
		{">", tokenGreater},
	},
	'=': {{"===", tokenStrictEqual}, {"==", tokenEqual}, {"=>", tokenArrow}, {"=", tokenAssign}},
	'!': {{"!==", tokenStrictNotEqual}, {"!=", tokenNotEqual}, {"!", tokenBang}},
	'+': {{"++", tokenPlusPlus}, {"+=", tokenPlusAssign}, {"+", tokenPlus}},
	'-': {{"--", tokenMinusMinus}, {"-=", tokenMinusAssign}, {"-", tokenMinus}},
	'*': {{"**=", tokenStarStarAssign}, {"**", tokenStarStar}, {"*=", tokenStarAssign}, {"*", tokenStar}},
	'%': {{"%=", tokenPercentAssign}, {"%", tokenPercent}},
	'&': {{"&&=", tokenAmpersandAmpersandAssign}, {"&&", tokenAmpersandAmpersand}, {"&=", tokenAmpersandAssign}, {
		"&", tokenAmpersand,
	}},
	'|': {{"||=", tokenBarBarAssign}, {"||", tokenBarBar}, {"|=", tokenBarAssign}, {"|", tokenBar}},
	'^': {{"^=", tokenCaretAssign}, {"^", tokenCaret}},
	'~': {{"~", tokenTilde}},
	'?': {{"??=", tokenQuestionQuestionAssign}, {"??", tokenQuestionQuestion}, {"?.", tokenOptionalChainingPunctuator}, {
		"?", tokenQuestion,
	}},
	':': {{":", tokenColon}},
	'/': {{"/=", tokenSlashAssign}, {"/", tokenSlash}},
}

func (s *scanner) scanPunctuator(c byte) {
	rest := s.text[s.pos:]
	if c < utf8.RuneSelf {
		for _, p := range punctuators[c] {
			if !strings.HasPrefix(rest, p.text) {
				continue
			}
			// An OptionalChainingPunctuator is not followed by a DecimalDigit, so that a?.5:b stays a conditional.
			if p.kind == tokenOptionalChainingPunctuator && len(rest) > 2 && isDecimalDigit(rest[2]) {
				continue
			}
			s.tok.kind = p.kind
			s.setEnd(s.pos + len(p.text))
			return
		}
	}
	s.fail(s.pos, "unexpected character")
}

// skipSpace skips white space, line terminators and comments, and reports whether a line terminator was among them.
func (s *scanner) skipSpace() bool {
	newline := false
	for s.pos < len(s.text) {
		skipped, terminator := s.skipOne(newline)
		if !skipped {
			return newline
		}
		newline = newline || terminator
	}
	return newline
}

// skipOne skips one white space, line terminator or comment, where newline tells that a line terminator precedes
// it. It reports whether it skipped one and whether that held a line terminator.
func (s *scanner) skipOne(newline bool) (bool, bool) {
	c := s.text[s.pos]
	switch {
	case c == ' ' || c == tab || c == lineTabulation || c == formFeed:
		s.pos++
		return true, false
	case c == '\n' || c == '\r':
		s.pos++
		return true, true
	case c == '/' && s.startsWith(s.pos+1, "/"):
		s.skipSingleLineComment(s.pos + len("//"))
		return true, false
	case c == '/' && s.startsWith(s.pos+1, "*"):
		return true, s.skipMultiLineComment()
	case c == '<' || c == '-':
		return s.htmlComment(c, newline), false
	case c < utf8.RuneSelf:
		return false, false
	}
	terminator, ok := s.skipUnicodeSpace()
	return ok, terminator
}

// skipUnicodeSpace skips a non-ASCII white space or line terminator, and reports whether it was a line terminator
// and whether it skipped one.
func (s *scanner) skipUnicodeSpace() (bool, bool) {
	r, size := utf8.DecodeRuneInString(s.text[s.pos:])
	terminator := chars.IsLineTerminator(r)
	if !terminator && !chars.IsWhiteSpace(r) {
		return false, false
	}
	s.pos += size
	return terminator, true
}

// htmlComment skips an HTML-like comment (B.1.1), which only scripts have. A close comment starts only where
// nothing but white space and comments precede it on its line.
func (s *scanner) htmlComment(c byte, newline bool) bool {
	switch {
	case s.module:
		return false
	case c == '<' && s.startsWith(s.pos, "<!--"):
		s.skipSingleLineComment(s.pos + len("<!--"))
	case c == '-' && (newline || !s.scanned) && s.startsWith(s.pos, "-->"):
		s.skipSingleLineComment(s.pos + len("-->"))
	default:
		return false
	}
	return true
}

func (s *scanner) startsWith(off int, prefix string) bool {
	return off <= len(s.text) && strings.HasPrefix(s.text[off:], prefix)
}

// skipSingleLineComment skips to the line terminator that ends a comment starting before off.
func (s *scanner) skipSingleLineComment(off int) {
	for off < len(s.text) && !isLineTerminatorAt(s.text, off) {
		off++
	}
	s.pos = off
}

// skipMultiLineComment reports whether the comment holds a line terminator.
func (s *scanner) skipMultiLineComment() bool {
	start := s.pos
	end := strings.Index(s.text[start+len("/*"):], "*/")
	if end < 0 {
		s.fail(start, "unterminated comment")
	}
	end += start + len("/*")
	s.pos = end + len("*/")
	body := s.text[start:end]
	return strings.ContainsAny(body, "\n\r\u2028\u2029")
}

func (s *scanner) scanPrivateIdentifier() {
	start := s.pos
	s.pos++
	if s.pos >= len(s.text) || !s.atIdentifierStart() {
		s.fail(start, `unexpected character "#"`)
	}
	name, escaped := s.scanIdentifierName()
	s.tok.kind = tokenPrivateIdentifier
	s.tok.value = name
	if escaped {
		s.tok.flags |= flagEscaped
	}
	s.setEnd(s.pos)
}

func (s *scanner) atIdentifierStart() bool {
	c := s.text[s.pos]
	return isASCIIIDStart(c) || c == '\\' || c >= utf8.RuneSelf
}

func (s *scanner) scanIdentifierOrReservedWord() {
	name, escaped := s.scanIdentifierName()
	s.tok.kind = tokenIdentifier
	s.tok.value = name
	if escaped {
		s.tok.flags |= flagEscaped
	} else if kind, ok := reservedWordKinds[name]; ok {
		s.tok.kind = kind
	}
	s.setEnd(s.pos)
}

// scanIdentifierName returns the StringValue of the IdentifierName at the current position, and whether it was
// written with escapes.
func (s *scanner) scanIdentifierName() (string, bool) {
	start := s.pos
	i := start
	for i < len(s.text) && isASCIIIDPart(s.text[i]) {
		i++
	}
	// Avoids decoding and copying an ASCII name without escapes, whose value is its source text.
	if i > start && (i == len(s.text) || s.text[i] != '\\' && s.text[i] < utf8.RuneSelf) {
		s.pos = i
		return s.text[start:i], false
	}
	return s.scanIdentifierNameSlow(start, i)
}

// scanIdentifierNameSlow continues at i an IdentifierName that has escapes or non-ASCII characters.
func (s *scanner) scanIdentifierNameSlow(start, i int) (string, bool) {
	buf := s.buf[:0]
	buf = append(buf, s.text[start:i]...)
	escaped := false
	for i < len(s.text) {
		first := i == start
		r, size := utf8.DecodeRuneInString(s.text[i:])
		if s.text[i] == '\\' {
			escaped = true
			r, size = s.identifierEscape(i)
		}
		ok := first && isIdentifierStartChar(r) || !first && isIdentifierPartChar(r)
		switch {
		case ok:
		case s.text[i] == '\\':
			s.fail(i, "the escaped character cannot be part of an identifier")
		case first:
			s.fail(i, "unexpected character")
		}
		if !ok {
			break
		}
		buf = utf8.AppendRune(buf, r)
		i += size
	}
	s.pos = i
	s.buf = buf
	return string(buf), escaped
}

// identifierEscape reads the \u escape at i of an identifier and returns its code point and length.
func (s *scanner) identifierEscape(i int) (rune, int) {
	if !s.startsWith(i, `\u`) {
		s.fail(i, `an identifier allows only "\u" escapes`)
	}
	r, end, ok := s.unicodeEscape(i + len(`\u`))
	if !ok {
		s.fail(i, "invalid Unicode escape sequence")
	}
	return r, end - i
}

// unicodeEscape reads the rest of a UnicodeEscapeSequence after \u at i, as four hexadecimal digits or a code point
// in braces. It returns the code point and the offset after the escape.
func (s *scanner) unicodeEscape(i int) (rune, int, bool) {
	if i < len(s.text) && s.text[i] == '{' {
		return s.codePointEscape(i + 1)
	}
	if i+hex4Digits > len(s.text) {
		return 0, i, false
	}
	var r rune
	for _, c := range []byte(s.text[i : i+hex4Digits]) {
		d := chars.DigitValue(c)
		if d >= hexBase {
			return 0, i, false
		}
		r = r*hexBase + rune(d) //nolint:gosec // a digit value is below 16
	}
	return r, i + hex4Digits, true
}

// codePointEscape reads the code point and the } of \u{...} from i.
func (s *scanner) codePointEscape(i int) (rune, int, bool) {
	var r rune
	j := i
	for ; j < len(s.text) && s.text[j] != '}'; j++ {
		d := chars.DigitValue(s.text[j])
		if d >= hexBase {
			return 0, j, false
		}
		r = r*hexBase + rune(d) //nolint:gosec // a digit value is below 16
		if r > maxCodePoint {
			return 0, j, false
		}
	}
	if j >= len(s.text) || j == i {
		return 0, j, false
	}
	return r, j + 1, true
}
