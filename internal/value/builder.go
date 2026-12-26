// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package value

import (
	"unsafe"

	"github.com/tom96da/esgo/internal/chars"
)

const (
	// A chunk of a builder grows by doubling up to chunkCopied units. After that a new one follows it, as long as what
	// the builder holds and at most chunkMax, which keeps what is there from being copied again.
	chunkFirst  = 32
	chunkCopied = 1 << 12
	chunkMax    = 1 << 20
	// A chunk of which more than 1/wasteFraction is empty is copied to its size when it is done.
	wasteFraction = 4

	headerUnits = headerSize / bytesPerUnit
)

// Builder collects code units into a string. A long piece joins it as it is, and the units between gather in chunks
// that become parts of the string, so that building takes little more memory than the string. The zero Builder is
// empty.
type Builder struct {
	parts String   // What is done.
	b     []byte   // The current chunk while it is Latin-1, after room for a header.
	u     []uint16 // The current chunk once it is not.
	n     int      // The units in all, which go on counting past MaxLength while nothing is kept any more.

	parent String // The text whose pieces the string shares, and empty before the first.
}

func (bd *Builder) Len() int { return bd.n }

// AddString adds the units of s from i up to but not including j.
func (bd *Builder) AddString(s String, i, j int) {
	if i >= j || !bd.count(j-i) {
		return
	}
	if j-i >= ropeMin {
		bd.flush()
		if j-i < s.Len() { // Avoids flattening a string that joins as a whole.
			s = bd.piece(s.flat(), i, j)
		}
		bd.join(s)
		return
	}
	s = s.flat()
	if s.isLatin1() {
		if bd.u != nil {
			bd.roomWide(j - i)
			for _, c := range s.bytes()[i:j] {
				bd.u = append(bd.u, uint16(c))
			}
			return
		}
		bd.room(j - i)
		bd.b = append(bd.b, s.bytes()[i:j]...)
		return
	}
	bd.widen()
	bd.roomWide(j - i)
	bd.u = append(bd.u, s.units()[i:j]...)
}

// AddNumber adds Number::toString(num). Avoids a string of its own for the number.
func (bd *Builder) AddNumber(num float64) {
	var buf [numberBufferSize]byte
	digits := AppendNumber(buf[:0], num)
	if !bd.count(len(digits)) {
		return
	}
	if bd.u == nil {
		bd.room(len(digits))
		bd.b = append(bd.b, digits...)
		return
	}
	bd.roomWide(len(digits))
	for _, digit := range digits {
		bd.u = append(bd.u, uint16(digit))
	}
}

// AddUnit takes any unit, a lone surrogate included.
func (bd *Builder) AddUnit(c uint16) {
	if !bd.count(1) {
		return
	}
	if bd.u == nil && c < latin1Units {
		bd.room(1)
		bd.b = append(bd.b, byte(c))
		return
	}
	bd.widen()
	bd.roomWide(1)
	bd.u = append(bd.u, c)
}

// AddRune adds the code point r as one unit or a surrogate pair.
func (bd *Builder) AddRune(r rune) {
	if r <= maxUnit {
		bd.AddUnit(uint16(r & maxUnit))
		return
	}
	lead, trail := chars.Pair(r)
	bd.AddUnit(lead)
	bd.AddUnit(trail)
}

// Build reports false for more than MaxLength units. The builder is empty afterwards.
func (bd *Builder) Build() (String, bool) {
	if bd.n > MaxLength {
		return String{}, false
	}
	bd.flush()
	s := bd.parts
	if !keepsParent(bd.parent.Len(), bd.n) {
		s = copyFlat(s) // Keeps a short string from keeping a long text alive.
	}
	*bd = Builder{}
	if s.Len() == 0 {
		return emptyString, true
	}
	return s, true
}

// count counts k more units, and reports false when the string is too long to be kept.
func (bd *Builder) count(k int) bool {
	if bd.n += k; bd.n > MaxLength {
		bd.parts, bd.b, bd.u = String{}, nil, nil
		return false
	}
	return true
}

// piece returns the units of the flat string s from i up to but not including j. The pieces of one text are shared
// whatever part of it each is, which keeps a string that has most of a text from copying it.
func (bd *Builder) piece(s String, i, j int) String {
	if bd.parent.Len() > 0 && bd.parent.p != s.p {
		return s.Sub(i, j)
	}
	bd.parent = s
	return s.share(i, j-i)
}

// join adds s to what is done.
func (bd *Builder) join(s String) {
	if bd.parts.Len() == 0 {
		bd.parts = s
		return
	}
	bd.parts = newRope(bd.parts, s) // Concat would copy into an append buffer with room to grow.
}

// nextChunk is how many units a chunk after a full one of size units takes when k units come.
func (bd *Builder) nextChunk(size, k int) int {
	if size < chunkCopied {
		return max(growthFactor*size, chunkFirst, size+k)
	}
	return max(min(bd.n, chunkMax), k)
}

// room makes room for k more units in a Latin-1 chunk.
func (bd *Builder) room(k int) {
	if len(bd.b)+k <= cap(bd.b) {
		return
	}
	size := max(len(bd.b)-headerSize, 0)
	next := bd.nextChunk(size, k)
	if size >= chunkCopied {
		bd.flush()
	}
	b := make([]byte, headerSize, headerSize+next)
	if len(bd.b) > headerSize {
		b = append(b, bd.b[headerSize:]...)
	}
	bd.b = b
}

// roomWide makes room for k more units in a UTF-16 chunk.
func (bd *Builder) roomWide(k int) {
	if bd.u != nil && len(bd.u)+k <= cap(bd.u) {
		return
	}
	size := max(len(bd.u)-headerUnits, 0)
	next := bd.nextChunk(size, k)
	if size >= chunkCopied {
		bd.flush()
	}
	u := make([]uint16, headerUnits, headerUnits+next)
	if len(bd.u) > headerUnits {
		u = append(u, bd.u[headerUnits:]...)
	}
	bd.u = u
}

// widen goes on in UTF-16. A short chunk is copied, and a long one stays Latin-1 as a part of its own.
func (bd *Builder) widen() {
	if bd.u != nil {
		return
	}
	if len(bd.b)-headerSize >= ropeMin {
		bd.flush()
	}
	u := make([]uint16, headerUnits, headerUnits+max(growthFactor*len(bd.b), chunkFirst))
	if len(bd.b) > headerSize {
		for _, c := range bd.b[headerSize:] {
			u = append(u, uint16(c))
		}
	}
	bd.b, bd.u = nil, u
}

// flush makes the current chunk a part of the string, which uses the memory of the chunk unless it wastes too much.
func (bd *Builder) flush() {
	b, u := bd.b, bd.u
	bd.b, bd.u = nil, nil
	var s String
	switch {
	case len(u) > headerUnits:
		units := u[headerUnits:]
		if len(u) < cap(u)-cap(u)/wasteFraction || !anyWide(units) {
			s, _ = FromUTF16(units)
			break
		}
		s = String{p: unsafe.Pointer(&units[0]), w: lengthWord(len(units)) | flagHeader | flagWide}
	case len(b) > headerSize:
		units := b[headerSize:]
		if len(units) < 2 || len(b) < cap(b)-cap(b)/wasteFraction {
			s, _ = FromLatin1(units)
			break
		}
		s = String{p: unsafe.Pointer(&units[0]), w: lengthWord(len(units)) | flagLatin1 | flagHeader}
		if isASCII(units) {
			s.w |= flagASCII
		}
	default:
		return
	}
	bd.join(s)
}

func anyWide(units []uint16) bool {
	var or uint16
	for _, c := range units {
		or |= c
	}
	return or >= latin1Units
}

// copyFlat returns the units of s in a payload of their own.
func copyFlat(s String) String {
	if s.isRope() {
		return flatten(s)
	}
	return s.copyUnits(0, s.Len())
}
