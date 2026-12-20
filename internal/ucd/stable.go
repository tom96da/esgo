// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package ucd

import "sync"

const (
	unitCount   = 1 << 16
	bitsPerWord = 64
)

// checkpointEvery is the number of units that stay as they are between two calls of checkpoint.
const checkpointEvery = 1 << 16

// stableSet has the code units that a conversion leaves as they are. In a normalization form they do not join what is
// before them either, though those after them may still join them.
type stableSet [unitCount / bitsPerWord]uint64

func (s *stableSet) has(unit uint16) bool { return s[unit/bitsPerWord]>>(unit%bitsPerWord)&1 != 0 }

// prefix returns how many units at the start of the text are in the set.
func (s *stableSet) prefix(text []uint16, checkpoint func()) int {
	for start := 0; start < len(text); start += checkpointEvery {
		for i, unit := range text[start:min(start+checkpointEvery, len(text))] {
			if !s.has(unit) {
				return start + i
			}
		}
		checkpoint()
	}
	return len(text)
}

func (s *stableSet) set(r rune, stable bool) {
	if r >= unitCount {
		return
	}
	bit := uint64(1) << (r % bitsPerWord)
	if stable {
		s[r/bitsPerWord] |= bit
	} else {
		s[r/bitsPerWord] &^= bit
	}
}

func (s *stableSet) fill() {
	for i := range s {
		s[i] = ^uint64(0)
	}
}

func (s *stableSet) remove(first, last rune) {
	for r := first; r <= last; r++ {
		s.set(r, false)
	}
}

// removeMapped removes the characters that have a mapping in the rows.
func (s *stableSet) removeMapped(singles, severals []row) {
	for _, x := range singles {
		r := x.first
		for range x.text {
			s.set(r, false)
			r++
		}
	}
	for _, x := range severals {
		r := x.first
		s.set(r, false)
		for _, c := range x.text {
			if string(c) == separator {
				r++
				s.set(r, false)
			}
		}
	}
}

// removeUnstable removes the characters that the form changes or joins to what is before them.
func (s *stableSet) removeUnstable(form Form) {
	s.remove(surrogateFirst, surrogateLast) // A pair is looked up as a whole.
	s.removeMapped(canonicalSingle, canonicalSeveral)
	if form.composes() {
		s.allowComposites()
	} else {
		s.remove(syllableFirst, syllableFirst+syllableCount-1)
	}
	if form.compatibility() {
		s.removeMapped(compatibilitySingle, compatibilitySeveral)
	}
	for _, x := range combiningClasses {
		s.remove(x.first, x.last)
	}
}

// allowComposites puts back the characters whose decompositions are composed again, and removes those that join a
// starter before them.
func (s *stableSet) allowComposites() {
	for _, x := range compositions {
		isComposite := false
		for _, r := range x.text {
			if isComposite {
				s.set(r, true)
			}
			isComposite = !isComposite
		}
	}
	for _, x := range compositions {
		s.set(x.first, false)
	}
	s.remove(vowelFirst, vowelFirst+vowelCount-1)
	s.remove(trailingNone+1, trailingNone+trailingCount-1)
}

// lazyStableSet is made on first use.
type lazyStableSet struct {
	once sync.Once
	set  stableSet
}

//nolint:gochecknoglobals // made from the tables on first use, as they depend on nothing else
var stableInForms [NFKD + 1]lazyStableSet

// stableIn returns the characters that are stable in the form.
func stableIn(form Form) *stableSet {
	l := &stableInForms[form]
	l.once.Do(func() {
		l.set.fill()
		l.set.removeUnstable(form)
	})
	return &l.set
}
