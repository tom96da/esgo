// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package value

import (
	"slices"
	"sync/atomic"
	"unsafe"
)

// The append header before the payload holds four uint32 words, which are the hash, the length the hash belongs to,
// the units in use and the capacity.
const (
	appendUsedOffset = 8
	appendCapOffset  = 12
)

// allocAppend allocates an append buffer holding n units with room for at least capUnits, and returns the string and
// its payload. Both n and capUnits are at most MaxLength.
func allocAppend(n, capUnits int, latin1 bool) (String, unsafe.Pointer) {
	width := bytesPerUnit
	if latin1 {
		width = 1
	}
	buf := append([]byte(nil), make([]byte, appendHeaderSize+capUnits*width)...) // Avoids wasting the size class.
	buf = buf[:cap(buf)]
	capUnits = min((len(buf)-appendHeaderSize)/width, MaxLength)
	header := unsafe.Pointer(&buf[0])
	*(*uint32)(unsafe.Add(header, appendUsedOffset)) = uint32(n & maxUint32)
	*(*uint32)(unsafe.Add(header, appendCapOffset)) = uint32(capUnits & maxUint32)
	flags := flagAppend
	if latin1 {
		flags |= flagLatin1
	}
	payload := unsafe.Add(header, appendHeaderSize)
	return String{p: payload, w: lengthWord(n) | flags}, payload
}

// tryAppend appends tail in place when head ends where its buffer's used part ends and the buffer has room. The
// compare-and-swap on the used count lets exactly one of several strings sharing the prefix extend it.
func tryAppend(head, tail String) (String, bool) {
	headLen, tailLen := head.Len(), tail.Len()
	if head.isLatin1() && !tail.isLatin1() {
		return String{}, false
	}
	header := unsafe.Add(head.p, -appendHeaderSize)
	used := (*uint32)(unsafe.Add(header, appendUsedOffset))
	capUnits := int(*(*uint32)(unsafe.Add(header, appendCapOffset)))
	oldUsed, newUsed := uint32(headLen&maxUint32), uint32((headLen+tailLen)&maxUint32)
	if headLen+tailLen > capUnits || !atomic.CompareAndSwapUint32(used, oldUsed, newUsed) {
		return String{}, false
	}
	put(head.p, head.isLatin1(), headLen, tail)
	flags := head.w&^(lengthMask|flagASCII) | head.w&tail.w&flagASCII | tail.w&flagWide
	return String{p: head.p, w: lengthWord(headLen+tailLen) | flags}, true
}

// Concat reports false if the result would be longer than MaxLength.
func Concat(left, right String) (String, bool) {
	leftLen, rightLen := left.Len(), right.Len()
	switch n := leftLen + rightLen; {
	case leftLen == 0:
		return right, true
	case rightLen == 0:
		return left, true
	case n > MaxLength:
		return String{}, false
	case left.w&flagAppend != 0:
		if s, ok := tryAppend(left, right); ok {
			return s, true
		}
		return concatCopy(left, right, min(growthFactor*n, MaxLength)), true // Avoids quadratic copying in a loop of appends.
	case n >= ropeMin:
		return newRope(left, right), true
	default:
		return concatCopy(left, right, n), true
	}
}

// concatCopy copies a and b into a new append buffer with room for capUnits.
func concatCopy(a, b String, capUnits int) String {
	latin1 := a.w&b.w&flagLatin1 != 0
	s, dst := allocAppend(a.Len()+b.Len(), capUnits, latin1)
	put(dst, latin1, 0, a)
	put(dst, latin1, a.Len(), b)
	s.w |= a.w&b.w&flagASCII | (a.w|b.w)&flagWide
	return s
}

// ConcatN reports false if the result would be longer than MaxLength. It allocates once for short parts.
func ConcatN(parts ...String) (String, bool) {
	if slices.ContainsFunc(parts, func(p String) bool { return p.Len() >= ropeMin }) {
		var builder Builder // Avoids a copy of a long part, which a chain of calls would repeat.
		for _, p := range parts {
			builder.AddString(p, 0, p.Len())
		}
		return builder.Build()
	}
	return joinParts(parts, emptyString)
}

// Join allocates once, and reports false if the result would be longer than MaxLength.
func Join(parts []String, sep String) (String, bool) {
	return joinParts(parts, sep)
}

func joinParts(parts []String, sep String) (String, bool) {
	if len(parts) == 0 {
		return emptyString, true
	}
	n := sep.Len() * (len(parts) - 1)
	all, some := flagLatin1|flagASCII, uint64(0)
	if len(parts) > 1 { // A lone part is written without the separator, so its form must not count.
		all, some = sep.w, sep.w&flagWide
	}
	for _, p := range parts {
		n += p.Len()
		all &= p.w
		some |= p.w & flagWide
		if n > MaxLength {
			return String{}, false
		}
	}
	if n == 0 {
		return emptyString, true
	}
	latin1 := all&flagLatin1 != 0
	var s String
	var dst unsafe.Pointer
	if latin1 {
		var b []byte
		s, b = allocLatin1(n)
		dst = unsafe.Pointer(&b[0])
	} else {
		var u []uint16
		s, u = allocUTF16(n)
		dst = unsafe.Pointer(&u[0])
	}
	sep = sep.flat()
	off := 0
	for i, p := range parts {
		if i > 0 {
			putFlat(dst, latin1, off, sep)
			off += sep.Len()
		}
		put(dst, latin1, off, p)
		off += p.Len()
	}
	s.w |= all&flagASCII | some
	return s, true
}
