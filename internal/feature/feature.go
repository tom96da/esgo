// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

// Package feature holds the flags of the proposals that esgo implements.
package feature

import (
	"errors"
	"fmt"
	"strings"
)

// Flag names a proposal that esgo implements. A flag is added with the first implementation of its proposal.
type Flag int

const flagCount = 0

const wordBits = 64

//nolint:gochecknoglobals // a fixed table of the Test262 names of every flag, where a proposal may have several
var names = map[string]Flag{}

// Lookup returns the flag of a name in the features metadata of Test262, and false for a name that is not a flag.
func Lookup(name string) (Flag, bool) {
	f, ok := names[name]
	return f, ok
}

// ErrUnknown reports a name that is not the Test262 name of a flag.
var ErrUnknown = errors.New("not a proposal flag")

// Parse reads a list of Test262 names separated by commas into a Set. Spaces around a name and empty items are
// ignored.
func Parse(list string) (Set, error) {
	var s Set
	for name := range strings.SplitSeq(list, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		f, ok := Lookup(name)
		if !ok {
			return Set{}, fmt.Errorf("%w: %q", ErrUnknown, name)
		}
		s.Add(f)
	}
	return s, nil
}

// Set is a set of flags. The zero Set enables none.
type Set struct {
	words [(flagCount + wordBits - 1) / wordBits]uint64
}

func (s *Set) Has(f Flag) bool { return s.words[f/wordBits]&(1<<(f%wordBits)) != 0 }
func (s *Set) Add(f Flag)      { s.words[f/wordBits] |= 1 << (f % wordBits) }
