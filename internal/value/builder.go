// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package value

import "slices"

// builderSlack is the room a builder adds beyond the units it holds when it widens.
const builderSlack = 16

// Builder collects code units into a string. It stays Latin-1 until a wide unit arrives. The zero Builder is empty.
type Builder struct {
	b    []byte
	u    []uint16
	wide bool
}

func (bd *Builder) Grow(n int) {
	if bd.wide {
		bd.u = slices.Grow(bd.u, n)
		return
	}
	bd.b = slices.Grow(bd.b, n)
}

func (bd *Builder) Len() int {
	if bd.wide {
		return len(bd.u)
	}
	return len(bd.b)
}

// AddString adds the units of s from i up to but not including j.
func (bd *Builder) AddString(s String, i, j int) {
	if i >= j {
		return
	}
	s = s.flat()
	if !bd.wide && s.isLatin1() {
		bd.b = append(bd.b, s.bytes()[i:j]...)
		return
	}
	bd.widen()
	if s.isLatin1() {
		for _, c := range s.bytes()[i:j] {
			bd.u = append(bd.u, uint16(c))
		}
		return
	}
	bd.u = append(bd.u, s.units()[i:j]...)
}

// AddUnit takes any unit, a lone surrogate included.
func (bd *Builder) AddUnit(c uint16) {
	if !bd.wide && c < latin1Units {
		bd.b = append(bd.b, byte(c))
		return
	}
	bd.widen()
	bd.u = append(bd.u, c)
}

// AddRune adds the code point r as one unit or a surrogate pair.
func (bd *Builder) AddRune(r rune) {
	if r < firstAstral {
		bd.AddUnit(uint16(r & maxUnit))
		return
	}
	r -= firstAstral
	bd.AddUnit(uint16((r>>surrogateBits)&surrogateMask) + surrogateLow)
	bd.AddUnit(uint16(r&surrogateMask) + surrogateHigh)
}

// Build reports false for more than MaxLength units.
func (bd *Builder) Build() (String, bool) {
	if bd.wide {
		return FromUTF16(bd.u)
	}
	return FromLatin1(bd.b)
}

func (bd *Builder) widen() {
	if bd.wide {
		return
	}
	bd.u = make([]uint16, len(bd.b), growthFactor*len(bd.b)+builderSlack)
	for i, c := range bd.b {
		bd.u[i] = uint16(c)
	}
	bd.b = nil
	bd.wide = true
}
