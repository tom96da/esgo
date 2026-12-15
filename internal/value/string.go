// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package value

import (
	"math"
	"unsafe"
)

// String is an immutable ECMAScript string, safe to share between goroutines. Its two words are those of its Value
// without the string tag. The pointer p points at the first code unit of a flat payload, or at a rope node. The word w
// holds the length in UTF-16 code units in its low 32 bits and the flags above them. A flat payload holds Latin-1
// bytes or UTF-16 units, and both index code units in constant time.
type String struct {
	p unsafe.Pointer
	w uint64
}

const (
	lengthMask   uint64 = 1<<32 - 1
	maxUint32           = 1<<32 - 1
	wordShift           = 32
	bytesPerUnit        = 2
	growthFactor        = 2

	flagLatin1 uint64 = 1 << 32 // The payload is bytes, one per code unit.
	flagASCII  uint64 = 1 << 33 // Every unit is below 0x80. Only ever set together with flagLatin1.
	flagHeader uint64 = 1 << 34 // An 8-byte header before p holds the hash and the atom id.
	flagRope   uint64 = 1 << 35 // The pointer points at a rope node.
	flagAppend uint64 = 1 << 36 // A 16-byte append-buffer header before p.
	flagAtom   uint64 = 1 << 37 // The string is an atom, so its pointer identifies it.
	flagWide   uint64 = 1 << 38 // The payload is UTF-16 and known to hold a unit of 0x100 or above.

	headerSize       = 8
	appendHeaderSize = 16

	// MaxLength is the longest string in code units, so that a program written for Node meets the RangeError of a
	// long string at the length it expects.
	MaxLength = 1<<29 - 24

	latin1Units = 0x100
	byteMask    = 0xFF
	asciiUnits  = 0x80
)

//nolint:gochecknoglobals // the empty string and the one-unit strings are shared by every agent
var (
	emptyPayload [headerSize + 8]byte
	emptyString  = String{p: unsafe.Pointer(&emptyPayload[headerSize]), w: flagLatin1 | flagASCII | flagHeader}
	unitStrings  = makeUnitStrings()
)

func makeUnitStrings() *[latin1Units]String {
	var t [latin1Units]String
	for i := range t {
		s, b := allocLatin1(1)
		b[0] = byte(i)
		if i < asciiUnits {
			s.w |= flagASCII
		}
		t[i] = s
	}
	return &t
}

func Empty() String { return emptyString }

// allocLatin1 requires that n is from 1 to MaxLength. The caller fills the payload before the string escapes.
func allocLatin1(n int) (String, []byte) {
	buf := make([]byte, headerSize+n)
	b := buf[headerSize:]
	return String{p: unsafe.Pointer(&b[0]), w: lengthWord(n) | flagLatin1 | flagHeader}, b
}

// allocUTF16 requires that n is from 1 to MaxLength. The caller fills the payload before the string escapes.
func allocUTF16(n int) (String, []uint16) {
	buf := make([]byte, headerSize+bytesPerUnit*n) // Avoids a second allocation for the header.
	p := unsafe.Pointer(&buf[headerSize])
	return String{p: p, w: lengthWord(n) | flagHeader}, unsafe.Slice((*uint16)(p), n)
}

func (s String) Value() Value { return Value{p: s.p, n: math.Float64frombits(s.w | stringTag)} }

func (s String) Len() int { return int(s.w & lengthMask) }

// Latin1 shares the payload of a Latin-1 string, which the caller must not change, and reports false for UTF-16.
func (s String) Latin1() ([]byte, bool) {
	str := s.flat()
	if !str.isLatin1() {
		return nil, false
	}
	if str.Len() == 0 {
		return nil, true
	}
	return str.bytes(), true
}

// UTF16 shares the payload of a UTF-16 string, which the caller must not change, and reports false for Latin-1.
func (s String) UTF16() ([]uint16, bool) {
	str := s.flat()
	if str.isLatin1() {
		return nil, false
	}
	return str.units(), true
}

// ToUTF16 returns a copy that the caller may change.
func (s String) ToUTF16() []uint16 {
	str := s.flat()
	out := make([]uint16, str.Len())
	if str.isLatin1() {
		for i, c := range str.bytes() {
			out[i] = uint16(c)
		}
		return out
	}
	copy(out, str.units())
	return out
}

// FromLatin1 takes each byte of b as one code unit, and reports false if b is longer than MaxLength.
func FromLatin1(b []byte) (String, bool) {
	switch n := len(b); {
	case n == 0:
		return emptyString, true
	case n == 1:
		return unitStrings[b[0]], true
	case n > MaxLength:
		return String{}, false
	}
	s, d := allocLatin1(len(b))
	copy(d, b)
	if isASCII(b) {
		s.w |= flagASCII
	}
	return s, true
}

// FromUTF16 reports false if units is longer than MaxLength. The string is Latin-1 when every unit fits a byte.
func FromUTF16(units []uint16) (String, bool) {
	n := len(units)
	if n > MaxLength {
		return String{}, false
	}
	var or uint16
	for _, c := range units {
		or |= c
	}
	if or < latin1Units {
		return narrow(units), true
	}
	s, d := allocUTF16(n)
	copy(d, units)
	s.w |= flagWide
	return s, true
}

// narrow requires that every unit is below 0x100.
func narrow(units []uint16) String {
	switch len(units) {
	case 0:
		return emptyString
	case 1:
		return unitStrings[units[0]]
	}
	s, d := allocLatin1(len(units))
	var or uint16
	for i, c := range units {
		d[i] = byte(c & byteMask)
		or |= c
	}
	if or < asciiUnits {
		s.w |= flagASCII
	}
	return s
}

// FromUnit allocates only for a unit of 0x100 or above.
func FromUnit(c uint16) String {
	if c < latin1Units {
		return unitStrings[c]
	}
	s, d := allocUTF16(1)
	d[0] = c
	s.w |= flagWide
	return s
}

func (s String) isLatin1() bool { return s.w&flagLatin1 != 0 }
func (s String) rope() bool     { return s.w&flagRope != 0 }

// bytes requires a flat Latin-1 string.
func (s String) bytes() []byte { return unsafe.Slice((*byte)(s.p), s.Len()) }

// units requires a flat UTF-16 string.
func (s String) units() []uint16 { return unsafe.Slice((*uint16)(s.p), s.Len()) }

// unit requires a flat string.
func (s String) unit(i int) uint16 {
	if s.isLatin1() {
		return uint16(*(*byte)(unsafe.Add(s.p, i)))
	}
	return *(*uint16)(unsafe.Add(s.p, bytesPerUnit*i))
}

// flat returns a rope's flat form, and any other string as it is.
func (s String) flat() String {
	if s.rope() {
		return flatten(s)
	}
	return s
}

// lengthWord requires that n is at most MaxLength.
func lengthWord(n int) uint64 { return uint64(n & maxUint32) }
