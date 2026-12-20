// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package value

import (
	"bytes"
	"hash/maphash"
	"sync/atomic"
	"unicode"
	"unsafe"

	"github.com/tom96da/esgo/internal/chars"
)

const (
	// A substring of shareMin units or more shares its parent's payload instead of copying it.
	shareMin = 2
	// A parent of up to shareFreeParent units may be kept alive by any shared substring.
	shareFreeParent = 1 << 16
	// A longer parent is shared only by a substring of at least 1/shareFraction of its length, which bounds the
	// memory a small substring keeps alive.
	shareFraction = 16
)

// Sub returns the units from i up to but not including j, and requires 0 <= i <= j <= s.Len().
func (s String) Sub(i, j int) String {
	str := s.flat()
	n := j - i
	switch {
	case n == str.Len():
		return str
	case n <= 0:
		return emptyString
	case n == 1:
		return FromUnit(str.unit(i))
	case n >= shareMin && keepsParent(str.Len(), n):
		return str.share(i, n)
	}
	return str.copyUnits(i, n)
}

// SubOfLatin1 returns the units of s that part holds, where part is a slice of the bytes that s shares as Latin-1,
// sharing or copying them by the rule of a substring. A part that does not lie in those bytes is copied.
func (s String) SubOfLatin1(part []byte) String {
	if len(part) == 0 {
		return emptyString
	}
	str := s.flat()
	if str.isLatin1() {
		if i, ok := offsetIn(str, unsafe.Pointer(&part[0]), len(part), 1); ok {
			return str.Sub(i, i+len(part))
		}
	}
	out, _ := FromLatin1(part)
	return out
}

// SubOfUTF16 returns the units of s that part holds, where part is a slice of the units that s shares as UTF-16,
// sharing or copying them by the rule of a substring. A part that does not lie in those units is copied.
func (s String) SubOfUTF16(part []uint16) String {
	if len(part) == 0 {
		return emptyString
	}
	str := s.flat()
	if !str.isLatin1() {
		if i, ok := offsetIn(str, unsafe.Pointer(&part[0]), len(part), bytesPerUnit); ok {
			return str.Sub(i, i+len(part))
		}
	}
	out, _ := FromUTF16(part)
	return out
}

// offsetIn returns the unit at which n units of size bytes at p lie in the payload of the flat string s, and false
// when they do not lie in it.
func offsetIn(s String, p unsafe.Pointer, n, size int) (int, bool) {
	at := uintptr(p) - uintptr(s.p)
	if uintptr(p) < uintptr(s.p) || at%uintptr(size) != 0 {
		return 0, false
	}
	i := int(at / uintptr(size))
	return i, i+n <= s.Len()
}

// keepsParent reports whether shared units in all may keep a string of parent units alive.
func keepsParent(parent, shared int) bool {
	return parent <= shareFreeParent || shared*shareFraction >= parent
}

// copyUnits requires a flat string and n units from i in it.
func (s String) copyUnits(i, n int) String {
	if s.isLatin1() {
		out, b := allocLatin1(n)
		copy(b, s.bytes()[i:i+n])
		out.w |= s.w & flagASCII
		return out
	}
	out, _ := FromUTF16(s.units()[i : i+n])
	return out
}

// share requires a flat string and n units from i in it.
func (s String) share(i, n int) String {
	if s.isLatin1() {
		return String{p: unsafe.Add(s.p, i), w: lengthWord(n) | s.w&(flagLatin1|flagASCII)}
	}
	// Left without flagWide, as the part may lack a wide unit.
	return String{p: unsafe.Add(s.p, bytesPerUnit*i), w: lengthWord(n)}
}

// CharCodeAt returns the code unit at i, and -1 if i is out of range.
func (s String) CharCodeAt(i int) int {
	if s.w&(flagRope|flagLatin1) == flagLatin1 && uint(i) < uint(s.w&lengthMask) {
		return int(*(*byte)(unsafe.Add(s.p, i))) // Avoids flattening and the UTF-16 path for a flat Latin-1 string.
	}
	return s.charCodeAtSlow(i)
}

func (s String) charCodeAtSlow(i int) int {
	str := s.flat()
	if uint(i) >= uint(str.Len()) {
		return -1
	}
	return int(str.unit(i))
}

// CodePointAt returns the code point at i, which pairs a lead surrogate with the trail after it, and -1 if i is out
// of range.
func (s String) CodePointAt(i int) int {
	str := s.flat()
	n := str.Len()
	if uint(i) >= uint(n) {
		return -1
	}
	c := str.unit(i)
	if chars.IsLead(c) && i+1 < n && chars.IsTrail(str.unit(i+1)) {
		return int(chars.Combine(c, str.unit(i+1)))
	}
	return int(c)
}

// IndexOf returns the first index at or after from at which t occurs in s, and -1 if there is none.
func (s String) IndexOf(t String, from int) int {
	str, t := s.flat(), t.flat()
	n, m := str.Len(), t.Len()
	from = min(max(from, 0), n)
	if m == 0 {
		return from
	}
	if m > n-from {
		return -1
	}
	if str.isLatin1() {
		return indexLatin1(str.bytes(), t, from)
	}
	return indexUTF16(str.units(), t.ToUTF16(), from)
}

// indexLatin1 returns the first index at or after from at which the flat t occurs in haystack, and -1 if none.
func indexLatin1(haystack []byte, t String, from int) int {
	needle, ok := latin1Needle(t)
	if !ok {
		return -1
	}
	if k := bytes.Index(haystack[from:], needle); k >= 0 {
		return from + k
	}
	return -1
}

// latin1Needle returns the units of the flat t as bytes, and false when one of them is not Latin-1, so that t occurs
// in no Latin-1 string.
func latin1Needle(t String) ([]byte, bool) {
	if t.isLatin1() {
		return t.bytes(), true
	}
	if t.w&flagWide != 0 {
		return nil, false
	}
	needle := narrowBytes(t.units())
	return needle, needle != nil
}

// indexUTF16 skips a match at an odd byte offset, which splits a unit.
func indexUTF16(haystack, needle []uint16, from int) int {
	h, nd := unitBytes(haystack), unitBytes(needle)
	off := bytesPerUnit * from
	for {
		k := bytes.Index(h[off:], nd) // Avoids a compare per unit by searching bytes.
		if k < 0 {
			return -1
		}
		if (off+k)%bytesPerUnit == 0 {
			return (off + k) / bytesPerUnit
		}
		off += k + 1
	}
}

// LastIndexOf returns the last index at or before from at which t occurs in s, and -1 if there is none.
func (s String) LastIndexOf(t String, from int) int {
	str, t := s.flat(), t.flat()
	limit := min(from, str.Len()-t.Len()) + t.Len() // The end of the last place where t may occur.
	if limit < t.Len() {
		return -1
	}
	if str.isLatin1() {
		needle, ok := latin1Needle(t)
		if !ok {
			return -1
		}
		return bytes.LastIndex(str.bytes()[:limit], needle)
	}
	haystack, needle := unitBytes(str.units()[:limit]), unitBytes(t.ToUTF16())
	end := len(haystack)
	for {
		k := bytes.LastIndex(haystack[:end], needle) // Avoids a compare per unit by searching bytes.
		if k < 0 {
			return -1
		}
		if k%bytesPerUnit == 0 {
			return k / bytesPerUnit
		}
		end = k + len(needle) - 1
	}
}

// HasAt reports whether t occurs in s at the index i.
func (s String) HasAt(t String, i int) bool {
	str, t := s.flat(), t.flat()
	if i < 0 || t.Len() > str.Len()-i {
		return false
	}
	end := i + t.Len()
	if str.isLatin1() && t.isLatin1() {
		return bytes.Equal(str.bytes()[i:end], t.bytes()) // Avoids a string for the part.
	}
	return Equal(str.Sub(i, end), t)
}

// Repeat returns n copies of s in a row. It reports false if the result would be longer than MaxLength.
func (s String) Repeat(n int) (String, bool) {
	str := s.flat()
	switch {
	case n == 0 || str.Len() == 0:
		return emptyString, true
	case n == 1:
		return str, true
	case n > MaxLength/str.Len():
		return String{}, false
	}
	if str.isLatin1() {
		out, b := allocLatin1(n * str.Len())
		fillRepeating(b, str.bytes())
		out.w |= str.w & flagASCII
		return out, true
	}
	out, units := allocUTF16(n * str.Len())
	fillRepeating(units, str.units())
	out.w |= str.w & flagWide
	return out, true
}

// fillRepeating fills out with copies of unit, whose length divides that of out.
func fillRepeating[T byte | uint16](out, unit []T) {
	for done := copy(out, unit); done < len(out); done *= 2 { // Avoids a step for each copy.
		copy(out[done:], out[:done])
	}
}

// IsWellFormed reports whether s has no lone surrogate.
func (s String) IsWellFormed() bool {
	units, ok := s.UTF16()
	return !ok || nextLone(units, 0) == len(units)
}

// ToWellFormed returns s with U+FFFD in the place of each lone surrogate.
func (s String) ToWellFormed() String {
	if s.IsWellFormed() {
		return s
	}
	units := s.ToUTF16()
	for i := nextLone(units, 0); i < len(units); i = nextLone(units, i+1) {
		units[i] = unicode.ReplacementChar
	}
	out, _ := FromUTF16(units)
	return out
}

// nextLone returns the index of the first lone surrogate from i on, where no pair ends, and the length when there is
// none.
func nextLone(units []uint16, i int) int {
	for ; i < len(units); i++ {
		switch {
		case chars.IsLead(units[i]) && i+1 < len(units) && chars.IsTrail(units[i+1]):
			i++
		case chars.IsLead(units[i]) || chars.IsTrail(units[i]):
			return i
		}
	}
	return len(units)
}

func unitBytes(u []uint16) []byte {
	if len(u) == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&u[0])), bytesPerUnit*len(u))
}

// narrowBytes returns u as bytes, and nil if a unit is 0x100 or above.
func narrowBytes(u []uint16) []byte {
	b := make([]byte, len(u))
	for i, c := range u {
		if c >= latin1Units {
			return nil
		}
		b[i] = byte(c)
	}
	return b
}

// Equal reports whether a and b have the same code units.
func Equal(a, b String) bool {
	if a.p == b.p && a.w == b.w {
		return true
	}
	if a.Len() != b.Len() {
		return false
	}
	return equalSlow(a, b)
}

// equalSlow is not inlined, which keeps the comparison loop out of the callers that inline the identity check.
//
//go:noinline
func equalSlow(left, right String) bool {
	left, right = left.flat(), right.flat()
	if ha, hb := left.cachedHash(), right.cachedHash(); ha != 0 && hb != 0 && ha != hb {
		return false
	}
	switch {
	case left.isLatin1() && right.isLatin1():
		return bytes.Equal(left.bytes(), right.bytes())
	case !left.isLatin1() && !right.isLatin1():
		return bytes.Equal(unitBytes(left.units()), unitBytes(right.units()))
	case left.isLatin1():
		left, right = right, left
	}
	if left.w&flagWide != 0 {
		return false
	}
	u := left.units()
	for i, c := range right.bytes() {
		if u[i] != uint16(c) {
			return false
		}
	}
	return true
}

// Compare orders left and right by code units and returns -1, 0 or 1.
func Compare(left, right String) int {
	left, right = left.flat(), right.flat()
	if left.isLatin1() && right.isLatin1() {
		return bytes.Compare(left.bytes(), right.bytes())
	}
	n := min(left.Len(), right.Len())
	i := 0
	if !left.isLatin1() && !right.isLatin1() {
		i = equalPrefix(left, right, n)
	}
	for ; i < n; i++ {
		if x, y := left.unit(i), right.unit(i); x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	switch {
	case left.Len() < right.Len():
		return -1
	case left.Len() > right.Len():
		return 1
	}
	return 0
}

// equalPrefix returns how many units of the flat UTF-16 strings a and b, both at least n long, are equal in whole
// blocks of four.
func equalPrefix(a, b String, n int) int {
	i := 0
	for ; i+unitsPerWord <= n; i += unitsPerWord {
		wordA := *(*uint64)(unsafe.Add(a.p, bytesPerUnit*i)) // Avoids a compare per unit.
		if wordA != *(*uint64)(unsafe.Add(b.p, bytesPerUnit*i)) {
			break
		}
	}
	return i
}

//nolint:gochecknoglobals // one seed for the process, as atoms are shared by every agent
var hashSeed = maphash.MakeSeed()

const (
	hashBufSize  = 64
	unitsPerWord = 4
)

// cachedHash returns the hash kept in the header of s, and 0 if there is none.
func (s String) cachedHash() uint32 {
	switch {
	case s.w&flagHeader != 0:
		return atomic.LoadUint32((*uint32)(unsafe.Add(s.p, -headerSize)))
	case s.w&flagAppend != 0:
		v := atomic.LoadUint64((*uint64)(unsafe.Add(s.p, -appendHeaderSize)))
		if uint32(v>>wordShift) == uint32(s.w&lengthMask) {
			return uint32(v & lengthMask)
		}
	}
	return 0
}

// Hash returns a hash of the code units that does not depend on the form of s and is never 0. It is kept in the
// header when s has one.
func (s String) Hash() uint32 {
	str := s.flat()
	if h := str.cachedHash(); h != 0 {
		return h
	}
	h := computeHash(str)
	switch {
	case str.w&flagHeader != 0:
		atomic.StoreUint32((*uint32)(unsafe.Add(str.p, -headerSize)), h)
	case str.w&flagAppend != 0:
		atomic.StoreUint64((*uint64)(unsafe.Add(str.p, -appendHeaderSize)), str.w&lengthMask<<wordShift|uint64(h))
	}
	return h
}

func computeHash(s String) uint32 {
	switch {
	case s.isLatin1():
		return foldHash(maphash.Bytes(hashSeed, s.bytes()))
	case s.w&flagWide != 0:
		return foldHash(maphash.Bytes(hashSeed, unitBytes(s.units())))
	}
	units := s.units()
	for _, c := range units {
		if c >= latin1Units {
			return foldHash(maphash.Bytes(hashSeed, unitBytes(units)))
		}
	}
	var hasher maphash.Hash // A UTF-16 substring without wide units hashes as the Latin-1 string it equals.
	hasher.SetSeed(hashSeed)
	var buf [hashBufSize]byte
	for len(units) > 0 {
		k := min(len(units), len(buf))
		for i, c := range units[:k] {
			buf[i] = byte(c & byteMask)
		}
		_, _ = hasher.Write(buf[:k])
		units = units[k:]
	}
	return foldHash(hasher.Sum64())
}

func foldHash(h uint64) uint32 {
	r := uint32(h&lengthMask) ^ uint32(h>>wordShift)
	if r == 0 {
		return 1
	}
	return r
}
