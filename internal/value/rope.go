// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package value

import (
	"sync/atomic"
	"unsafe"
)

// ropeMin is the shortest concatenation that becomes a rope. Shorter ones are copied or appended in place.
const ropeMin = 256

// rope is a concatenation whose children are complete strings. Flattening stores the flat payload in flat before it
// clears the children, so a reader that loads the children and then finds flat still nil has read a consistent pair.
// Several agents may read and flatten the same rope without a lock.
type rope struct {
	flat          unsafe.Pointer
	left, right   unsafe.Pointer
	leftW, rightW uint64
}

func newRope(a, b String) String {
	r := &rope{left: a.p, leftW: a.w, right: b.p, rightW: b.w}
	flags := flagRope | a.w&b.w&(flagLatin1|flagASCII) | (a.w|b.w)&flagWide
	return String{p: unsafe.Pointer(r), w: lengthWord(a.Len()+b.Len()) | flags}
}

func (r *rope) children() (String, String, bool) {
	l := String{p: atomic.LoadPointer(&r.left), w: atomic.LoadUint64(&r.leftW)}
	rt := String{p: atomic.LoadPointer(&r.right), w: atomic.LoadUint64(&r.rightW)}
	return l, rt, atomic.LoadPointer(&r.flat) == nil
}

// flatWord returns the word of the flat form of a rope with word w.
func flatWord(w uint64) uint64 { return w&(lengthMask|flagLatin1|flagASCII|flagWide) | flagHeader }

// flatten returns the flat form of the rope s, building it on first use. Not inlining it keeps the rare rope path
// out of the callers that inline the flat check.
//
//go:noinline
func flatten(s String) String {
	r := (*rope)(s.p)
	if f := atomic.LoadPointer(&r.flat); f != nil {
		return String{p: f, w: flatWord(s.w)}
	}
	n := s.Len()
	var dst unsafe.Pointer
	if s.isLatin1() {
		_, b := allocLatin1(n)
		dst = unsafe.Pointer(&b[0])
	} else {
		_, u := allocUTF16(n)
		dst = unsafe.Pointer(&u[0])
	}
	writeRope(dst, s.isLatin1(), s)
	if !atomic.CompareAndSwapPointer(&r.flat, nil, dst) {
		return String{p: atomic.LoadPointer(&r.flat), w: flatWord(s.w)}
	}
	atomic.StorePointer(&r.left, nil)
	atomic.StoreUint64(&r.leftW, 0)
	atomic.StorePointer(&r.right, nil)
	atomic.StoreUint64(&r.rightW, 0)
	return String{p: dst, w: flatWord(s.w)}
}

type pending struct {
	s   String
	off int
}

// writeRope writes the units of s to dst, which is Latin-1 when latin1 is set. A chain that grows on one side needs
// no stack, as only a node with two rope children pushes one.
func writeRope(dst unsafe.Pointer, latin1 bool, s String) {
	var stackBuf [32]pending
	stack := stackBuf[:0]
	off := 0
	for {
		if !s.isRope() {
			putFlat(dst, latin1, off, s)
			if len(stack) == 0 {
				return
			}
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			s, off = top.s, top.off
			continue
		}
		r := (*rope)(s.p)
		if f := atomic.LoadPointer(&r.flat); f != nil {
			s = String{p: f, w: flatWord(s.w)}
			continue
		}
		left, right, ok := r.children()
		if !ok {
			continue // Flattened meanwhile by another agent, so the next round takes the flat payload.
		}
		switch {
		case !right.isRope():
			putFlat(dst, latin1, off+left.Len(), right)
			s = left
		case !left.isRope():
			putFlat(dst, latin1, off, left)
			off += left.Len()
			s = right
		default:
			stack = append(stack, pending{s: right, off: off + left.Len()})
			s = left
		}
	}
}

// putFlat copies the flat s into dst at unit offset off.
func putFlat(dst unsafe.Pointer, latin1 bool, off int, s String) {
	n := s.Len()
	if n == 0 {
		return
	}
	if latin1 {
		copy(unsafe.Slice((*byte)(unsafe.Add(dst, off)), n), s.bytes())
		return
	}
	d := unsafe.Slice((*uint16)(unsafe.Add(dst, bytesPerUnit*off)), n)
	if s.isLatin1() {
		for i, c := range s.bytes() {
			d[i] = uint16(c)
		}
		return
	}
	copy(d, s.units())
}

// put copies s of any form into dst at unit offset off.
func put(dst unsafe.Pointer, latin1 bool, off int, s String) {
	if !s.isRope() {
		putFlat(dst, latin1, off, s)
		return
	}
	if r := (*rope)(s.p); atomic.LoadPointer(&r.flat) != nil {
		putFlat(dst, latin1, off, flatten(s))
		return
	}
	if latin1 {
		writeRope(unsafe.Add(dst, off), true, s)
		return
	}
	writeRope(unsafe.Add(dst, bytesPerUnit*off), false, s)
}
