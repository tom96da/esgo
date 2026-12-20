// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package ucd

import (
	"cmp"
	"slices"
)

// Form is a normalization form.
type Form uint8

const (
	NFC Form = iota
	NFD
	NFKC
	NFKD
)

// composes reports whether the form has composites.
func (f Form) composes() bool { return f == NFC || f == NFKC }

// compatibility reports whether the form takes compatibility decompositions.
func (f Form) compatibility() bool { return f == NFKC || f == NFKD }

// classRange is a range of characters with the same Canonical_Combining_Class.
type classRange struct {
	first, last rune
	class       uint8
}

// Normalize returns the text in the form, which is the text itself when none of it can change. It calls checkpoint all
// along, and reports false once the result is longer than limit.
func Normalize(form Form, text []uint16, limit int, checkpoint func()) ([]uint16, bool) {
	stable := stableInForms[form].get(func(s *stableSet) { s.removeUnstable(form) })
	end := stable.prefix(text, checkpoint)
	if end == len(text) {
		return text, len(text) <= limit
	}
	n := normalizer{form: form, out: make([]uint16, 0, len(text)), checkpoint: checkpoint}
	for start := 0; start < len(text) && len(n.out) <= limit; end = start + stable.prefix(text[start:], checkpoint) {
		if last := end - 1; last > start {
			n.flush()
			n.out = append(n.out, text[start:last]...) // Avoids the tables for characters that stay as they are.
			start = last
		}
		for first := true; start < len(text) && (first || !stable.has(text[start])); first = false {
			checkpoint()
			r, size := codePointAt(text, start)
			n.decompose(r)
			start += size
		}
	}
	n.flush()
	return n.out, len(n.out) <= limit
}

// normalizer takes characters and writes the normalized text.
type normalizer struct {
	form    Form
	out     []uint16
	pending []character // A starter and what follows it, which a later character may still change.

	checkpoint func()
}

// character is a character in the low bits with its Canonical_Combining_Class above them, which is 0 for a starter. One
// word for both keeps a long run of marks small.
type character uint32

const (
	classShift    = 24
	characterMask = 1<<classShift - 1
)

func newCharacter(r rune, class uint8) character {
	return character(class)<<classShift | character(r) //nolint:gosec // a character has 21 bits
}

func (c character) rune() rune   { return rune(c & characterMask) }
func (c character) class() uint8 { return uint8(c >> classShift) }

// The Hangul syllables, whose mappings are computed (3.12 of the Unicode Standard).
// The trailing consonants count none as their first.
const (
	syllableFirst = 0xAC00
	leadingFirst  = 0x1100
	vowelFirst    = 0x1161
	trailingNone  = 0x11A7
	leadingCount  = 19
	vowelCount    = 21
	trailingCount = 28
	perLeading    = vowelCount * trailingCount
	syllableCount = leadingCount * perLeading
)

// firstMapped is the first character with a decomposition.
const firstMapped = 0xA0

// decompose adds the full decomposition of r, whose characters are in canonical order in the tables.
func (n *normalizer) decompose(r rune) {
	if r < firstMapped {
		n.add(r)
		return
	}
	if i := r - syllableFirst; i >= 0 && i < syllableCount {
		n.add(leadingFirst + i/perLeading)
		n.add(vowelFirst + i%perLeading/trailingCount)
		if trailing := i % trailingCount; trailing != 0 {
			n.add(trailingNone + trailing)
		}
		return
	}
	if n.form.compatibility() && n.addMapping(compatibilitySingle, compatibilitySeveral, r) {
		return
	}
	if !n.addMapping(canonicalSingle, canonicalSeveral, r) {
		n.add(r)
	}
}

// addMapping adds what r maps to in one of the tables, and reports whether it has a mapping.
func (n *normalizer) addMapping(singles, severals []row, r rune) bool {
	if to, ok := single(singles, r); ok {
		n.add(to)
		return true
	}
	mapping := several(severals, r)
	for _, to := range mapping {
		n.add(to)
	}
	return mapping != ""
}

// add takes a character that has no decomposition.
func (n *normalizer) add(r rune) {
	class := combiningClass(r)
	if class == 0 {
		n.settle()
		if n.form.composes() && len(n.pending) == 1 && n.pending[0].class() == 0 {
			if composite, ok := compose(n.pending[0].rune(), r); ok {
				n.pending[0] = newCharacter(composite, 0)
				return
			}
		}
		n.flush()
	}
	n.pending = append(n.pending, newCharacter(r, class))
}

func combiningClass(r rune) uint8 {
	if r < combiningClasses[0].first {
		return 0
	}
	i, found := slices.BinarySearchFunc(combiningClasses, r, func(x classRange, r rune) int {
		if r >= x.first && r <= x.last {
			return 0
		}
		return cmp.Compare(x.first, r)
	})
	if !found {
		return 0
	}
	return combiningClasses[i].class
}

// settle puts the marks after the starter in canonical order, and composes them with it for a form that does.
func (n *normalizer) settle() {
	if len(n.pending) == 0 {
		return
	}
	byClass := func(x, y character) int { return cmp.Compare(x.class(), y.class()) }
	if !slices.IsSortedFunc(n.pending, byClass) {
		slices.SortStableFunc(n.pending, func(x, y character) int {
			n.checkpoint()
			return byClass(x, y)
		})
	}
	starter := &n.pending[0]
	if !n.form.composes() || starter.class() != 0 {
		return
	}
	kept, last := n.pending[:1], uint8(0)
	for _, mark := range n.pending[1:] {
		if mark.class() > last { // A mark before it of the same class blocks it.
			if composite, ok := compose(starter.rune(), mark.rune()); ok {
				*starter = newCharacter(composite, 0)
				continue
			}
		}
		last = mark.class()
		kept = append(kept, mark)
	}
	n.pending = kept
}

// composeHangul returns the syllable of a leading consonant and a vowel, or of a syllable without a trailing consonant
// and one, and false for other characters.
func composeHangul(starter, next rune) (rune, bool) {
	if l, v := starter-leadingFirst, next-vowelFirst; l >= 0 && l < leadingCount && v >= 0 && v < vowelCount {
		return syllableFirst + l*perLeading + v*trailingCount, true
	}
	syllable, trailing := starter-syllableFirst, next-trailingNone
	hasNoTrailing := syllable >= 0 && syllable < syllableCount && syllable%trailingCount == 0
	return starter + trailing, hasNoTrailing && trailing > 0 && trailing < trailingCount
}

// compose returns the primary composite of a starter and the character after it, and false when there is none.
func compose(starter, next rune) (rune, bool) {
	if composite, ok := composeHangul(starter, next); ok {
		return composite, true
	}
	found, ok := rowOf(compositions, next)
	if !ok || found.first != next {
		return 0, false
	}
	matched, isStarter := false, true
	for _, r := range found.text { // Pairs of a starter and the composite, by the starter.
		switch {
		case matched:
			return r, true
		case isStarter && r > starter:
			return 0, false
		case isStarter:
			matched = r == starter
		}
		isStarter = !isStarter
	}
	return 0, false
}

// flush writes what is pending, which no later character changes.
func (n *normalizer) flush() {
	n.settle()
	for _, c := range n.pending {
		n.out = appendCodePoint(n.out, c.rune())
	}
	n.pending = n.pending[:0]
}
