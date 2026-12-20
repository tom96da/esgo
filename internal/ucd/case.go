// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package ucd

import (
	"strings"
	"sync"
	"unicode"
	"unicode/utf16"

	"github.com/tom96da/esgo/internal/chars"
)

const (
	capitalSigma    = '\u03A3'
	smallFinalSigma = '\u03C2'
	capitalDottedI  = '\u0130'
	dottedI         = "i\u0307"
)

// ToLower returns the text in lowercase, by the mappings that do not depend on a language. This is the text itself when
// nothing changes. It calls checkpoint all along, and reports false once the result is longer than limit.
func ToLower(text []uint16, limit int, checkpoint func()) ([]uint16, bool) {
	lowerMapping.once.Do(func() { lowerMapping.fill(unicode.LowerCase, []row{{capitalDottedI, dottedI}}) })
	return lowerMapping.convert(text, limit, checkpoint)
}

// ToUpper returns the text in uppercase, by the mappings that do not depend on a language. This is the text itself when
// nothing changes. It calls checkpoint all along, and reports false once the result is longer than limit.
func ToUpper(text []uint16, limit int, checkpoint func()) ([]uint16, bool) {
	upperMapping.once.Do(func() { upperMapping.fill(unicode.UpperCase, uppercase) })
	return upperMapping.convert(text, limit, checkpoint)
}

// pageUnits is the number of units in a page. Letters that change are in few pages of this size.
const pageUnits = 1 << 8

// caseMapping is the conversion to one case, made on first use. It avoids a search of the tables for each letter.
type caseMapping struct {
	once   sync.Once
	to     int       // The case, as in the unicode package.
	stable stableSet // With the surrogates that begin no letter that changes.

	// What the units that are not stable map to. A unit that maps to several characters has the first surrogate plus its
	// index in severals.
	pages    [unitCount / pageUnits]*[pageUnits]uint16
	severals [][]uint16
}

//nolint:gochecknoglobals // made from the tables on first use, as they depend on nothing else
var lowerMapping, upperMapping caseMapping

// fill takes the mappings to one character from the unicode package, and those to several characters from rows.
func (m *caseMapping) fill(to int, rows []row) {
	m.to = to
	m.stable.fill()
	for _, x := range unicode.CaseRanges {
		for r := rune(x.Lo); r <= rune(x.Hi); r++ { //nolint:gosec // a character
			mapped := unicode.To(to, r)
			if mapped == r {
				continue
			}
			if r >= unitCount {
				lead, _ := utf16.EncodeRune(r)
				m.stable.set(lead, false)
				continue
			}
			m.set(r, uint16(mapped)) //nolint:gosec // no character of one unit maps to one of two
		}
	}
	for _, x := range rows {
		for i, mapping := range strings.Split(x.text, separator) {
			m.set(x.first+rune(i), uint16(surrogateFirst+len(m.severals))) //nolint:gosec // there are few of them
			m.severals = append(m.severals, appendString(nil, mapping))
		}
	}
}

func (m *caseMapping) set(r rune, to uint16) {
	page := &m.pages[r/pageUnits]
	if *page == nil {
		*page = new([pageUnits]uint16)
	}
	(*page)[r%pageUnits] = to
	m.stable.set(r, false)
}

func (m *caseMapping) convert(text []uint16, limit int, checkpoint func()) ([]uint16, bool) {
	i := m.stable.prefix(text, checkpoint)
	if i == len(text) {
		return text, len(text) <= limit
	}
	out := append(make([]uint16, 0, len(text)), text[:i]...)
	for i < len(text) && len(out) <= limit {
		unit := text[i]
		if m.stable.has(unit) { // Avoids the lookups for a character that stays as it is.
			out = append(out, unit)
			i++
			if i%checkpointEvery == 0 {
				checkpoint()
			}
			continue
		}
		checkpoint()
		if chars.IsSurrogate(unit) {
			r, size := codePointAt(text, i)
			out = appendCodePoint(out, unicode.To(m.to, r))
			i += size
			continue
		}
		to := m.pages[unit/pageUnits][unit%pageUnits]
		switch {
		case unit == capitalSigma && finalSigma(text, i, checkpoint): // It is stable in uppercase.
			out = append(out, smallFinalSigma)
		case chars.IsSurrogate(to):
			out = append(out, m.severals[to-surrogateFirst]...)
		default:
			out = append(out, to)
		}
		i++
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
