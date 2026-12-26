// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package value

import (
	"math"
	"strconv"
)

const (
	maxIndexDigits = 10
	indexLimit     = 1<<32 - 1 // Array indices are below 2^32 - 1.
)

// Key is a property key, either an array index or an atom. Keys are normalized once, when they are made, so equal
// keys have equal fields.
type Key struct {
	atom  *Atom
	index uint32
}

func IndexKey(i uint32) Key  { return Key{index: i} }
func AtomKey(atom *Atom) Key { return Key{atom: atom} }

func (k Key) IsIndex() bool  { return k.atom == nil }
func (k Key) Index() uint32  { return k.index }
func (k Key) Atom() *Atom    { return k.atom }
func (k Key) IsSymbol() bool { return k.atom != nil && k.atom.symbol }

// KeyFromGo returns the key of the Go text g, which is a name known to the engine.
func KeyFromGo(g string) Key {
	if i, ok := indexOfGo(g); ok {
		return IndexKey(i)
	}
	return AtomKey(Intern(g))
}

// KeyFromString interns s unless it spells an array index.
func KeyFromString(s String) Key {
	if a := cachedAtom(s); a != nil && !a.isIndex {
		return AtomKey(a) // Avoids hashing a string that was used as a key before.
	}
	s = s.flat()
	if i, ok := arrayIndex(s); ok {
		return IndexKey(i)
	}
	return AtomKey(internString(s))
}

// KeyFromNumber gives every integer below 2^32 - 1 an index key, -0 included.
func KeyFromNumber(f float64) Key {
	if i := uint32(f); float64(i) == f && i != indexLimit {
		return IndexKey(i)
	}
	return KeyFromString(NumberToString(f))
}

// Value turns an index key into its string.
func (k Key) Value() Value {
	switch {
	case k.atom == nil:
		return NumberToString(float64(k.index)).Value()
	case k.atom.symbol:
		return FromSymbol(k.atom)
	}
	return k.atom.str.Value()
}

func (k Key) String() string {
	if k.atom == nil {
		return strconv.FormatUint(uint64(k.index), radixDecimal)
	}
	if k.atom.symbol {
		return "Symbol(" + k.atom.str.ToGo() + ")"
	}
	return k.atom.str.ToGo()
}

// indexOfGo returns the array index that text spells in canonical form, and false if it spells none.
func indexOfGo(text string) (uint32, bool) {
	n := len(text)
	if n == 0 || n > maxIndexDigits || text[0] < '0' || text[0] > '9' {
		return 0, false
	}
	if text[0] == '0' {
		return 0, n == 1
	}
	var v uint64
	for i := range n {
		c := text[i] - '0'
		if c > '9'-'0' {
			return 0, false
		}
		v = v*radixDecimal + uint64(c)
	}
	return uint32(v & maxUint32), v < indexLimit
}

// arrayIndex returns the array index that the flat s spells in canonical form, and false if it spells none.
func arrayIndex(s String) (uint32, bool) {
	n := s.Len()
	if n == 0 || n > maxIndexDigits {
		return 0, false
	}
	var buf [maxIndexDigits]byte
	for i := range n {
		c := s.unit(i)
		if c < '0' || c > '9' {
			return 0, false
		}
		buf[i] = byte(c)
	}
	return indexOfGo(string(buf[:n]))
}

// canonicalNumericIndexString takes a flat string, and returns false where the operation returns undefined.
func canonicalNumericIndexString(s String) (float64, bool) {
	n := s.Len()
	if n == 0 {
		return 0, false
	}
	c := s.unit(0)
	if n == 2 && c == '-' && s.unit(1) == '0' {
		return math.Copysign(0, -1), true
	}
	if (c < '0' || c > '9') && c != '-' && c != 'I' && c != 'N' && c != '.' {
		return 0, false // Avoids converting a string that cannot be a number.
	}
	f := StringToNumber(s)
	return f, Equal(NumberToString(f), s)
}
