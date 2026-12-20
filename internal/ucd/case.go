// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package ucd

import "unicode"

const (
	capitalSigma    = '\u03A3'
	smallFinalSigma = '\u03C2'
	capitalDottedI  = '\u0130'
	dottedI         = "i\u0307"
)

// ToLower returns the text in lowercase, by the mappings that do not depend on a language. This is the text itself when
// nothing changes. It calls checkpoint all along, and reports false once the result is longer than limit.
func ToLower(text []uint16, limit int, checkpoint func()) ([]uint16, bool) {
	stable := stableInLower.get(func(s *stableSet) { s.removeCased(unicode.ToLower) })
	i := stable.prefix(text, checkpoint)
	if i == len(text) {
		return text, len(text) <= limit
	}
	out := append(make([]uint16, 0, len(text)), text[:i]...)
	for i < len(text) && len(out) <= limit {
		if stable.has(text[i]) { // Avoids the lookups for a character that stays as it is.
			out = append(out, text[i])
			i++
			if i%checkpointEvery == 0 {
				checkpoint()
			}
			continue
		}
		checkpoint()
		r, size := codePointAt(text, i)
		switch {
		case r == capitalSigma && finalSigma(text, i, checkpoint):
			out = append(out, smallFinalSigma)
		case r == capitalDottedI:
			out = appendString(out, dottedI)
		default:
			out = appendCodePoint(out, unicode.ToLower(r))
		}
		i += size
	}
	return out, len(out) <= limit
}

// ToUpper returns the text in uppercase, by the mappings that do not depend on a language. This is the text itself when
// nothing changes. It calls checkpoint all along, and reports false once the result is longer than limit.
func ToUpper(text []uint16, limit int, checkpoint func()) ([]uint16, bool) {
	simple := simpleInUpper.get(func(s *stableSet) { s.removeMapped(nil, uppercase) })
	stable := stableInUpper.get(func(s *stableSet) {
		s.removeCased(unicode.ToUpper)
		s.removeMapped(nil, uppercase)
	})
	i := stable.prefix(text, checkpoint)
	if i == len(text) {
		return text, len(text) <= limit
	}
	out := append(make([]uint16, 0, len(text)), text[:i]...)
	for i < len(text) && len(out) <= limit {
		if stable.has(text[i]) { // Avoids the lookups for a character that stays as it is.
			out = append(out, text[i])
			i++
			if i%checkpointEvery == 0 {
				checkpoint()
			}
			continue
		}
		checkpoint()
		r, size := codePointAt(text, i)
		mapping := ""
		if size == 1 && !simple.has(text[i]) { // Avoids a search of the table, which has no pair, for each letter.
			mapping = several(uppercase, r)
		}
		if mapping != "" {
			out = appendString(out, mapping)
		} else {
			out = appendCodePoint(out, unicode.ToUpper(r))
		}
		i += size
	}
	return out, len(out) <= limit
}

// finalSigma is the condition Final_Sigma for the sigma at i. A cased letter stands before it, and none after it, where
// characters that are Case_Ignorable do not count.
func finalSigma(text []uint16, i int, checkpoint func()) bool {
	before := i
	for before > 0 {
		checkpoint()
		r, size := codePointBefore(text, before)
		if !caseIgnorable(r) {
			break
		}
		before -= size
	}
	if before == 0 {
		return false
	}
	if r, _ := codePointBefore(text, before); !cased(r) {
		return false
	}
	for after := i + 1; after < len(text); {
		checkpoint()
		r, size := codePointAt(text, after)
		if !caseIgnorable(r) {
			return !cased(r)
		}
		after += size
	}
	return true
}

// cased is the property Cased.
func cased(r rune) bool {
	return unicode.In(r, unicode.Ll, unicode.Lu, unicode.Lt, unicode.Other_Lowercase, unicode.Other_Uppercase)
}

// caseIgnorable is the property Case_Ignorable. The characters that are named have it as MidLetter, MidNumLet or
// Single_Quote of Word_Break.
func caseIgnorable(r rune) bool {
	switch r {
	case '\'', '.', ':', '\u00B7', '\u0387', '\u055F', '\u05F4', '\u2018', '\u2019', '\u2024', '\u2027', '\uFE13',
		'\uFE52', '\uFE55', '\uFF07', '\uFF0E', '\uFF1A':
		return true
	}
	return unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf, unicode.Lm, unicode.Sk)
}
