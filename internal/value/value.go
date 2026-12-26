// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

// Package value holds the representation of ECMAScript values.
package value

import (
	"math"
	"math/big"
	"unsafe"
)

// Value is an ECMAScript value in two words. A number has a nil pointer and its double in n. Every other kind keeps
// a real pointer in p, so that the collector sees it, and a tag in a NaN range of n that arithmetic never produces.
// The zero Value is the number +0.
type Value struct {
	_ [0]func() // Makes == a compile error, as two equal strings may differ in both words.
	p unsafe.Pointer
	n float64
}

type Kind uint8

// Undefined and null stay adjacent, as the nullish test with one compare relies on.
const (
	KindUndefined Kind = iota
	KindNull
	KindBoolean
	KindString
	KindSymbol
	KindNumber
	KindBigInt
	KindObject
)

// Markers are kinds that programs never see.
const (
	KindHole          Kind = KindObject + 1 + iota // An absent array element.
	KindUninitialized                              // A binding in its temporal dead zone.
	KindInternal                                   // A pointer for the object model, such as an accessor pair.
)

func (k Kind) String() string {
	switch k {
	case KindUndefined:
		return "undefined"
	case KindNull:
		return "null"
	case KindBoolean:
		return "boolean"
	case KindString:
		return "string"
	case KindSymbol:
		return "symbol"
	case KindNumber:
		return "number"
	case KindBigInt:
		return "bigint"
	case KindObject:
		return "object"
	case KindHole:
		return "hole"
	case KindUninitialized:
		return "uninitialized"
	case KindInternal:
		return "internal"
	}
	return "invalid"
}

const (
	tagBase   uint64 = 0xFFFE_0000_0000_0000
	stringTag uint64 = 0xFFFF_0000_0000_0000
	trueBit   uint64 = 1 << 8
	kindMask  uint64 = 0xFF

	tagUndefined     = tagBase | uint64(KindUndefined)
	tagNull          = tagBase | uint64(KindNull)
	tagFalse         = tagBase | uint64(KindBoolean)
	tagTrue          = tagFalse | trueBit
	tagSymbol        = tagBase | uint64(KindSymbol)
	tagObject        = tagBase | uint64(KindObject)
	tagBigInt        = tagBase | uint64(KindBigInt)
	tagHole          = tagBase | uint64(KindHole)
	tagUninitialized = tagBase | uint64(KindUninitialized)
	tagInternal      = tagBase | uint64(KindInternal)

	canonicalNaN uint64 = 0x7FF8_0000_0000_0000
)

//nolint:gochecknoglobals // the pointer word of undefined, null and the booleans needs one fixed address
var sentinel uint64

func special(tag uint64) Value {
	return Value{p: unsafe.Pointer(&sentinel), n: math.Float64frombits(tag)}
}

func Undefined() Value     { return special(tagUndefined) }
func Null() Value          { return special(tagNull) }
func True() Value          { return special(tagTrue) }
func False() Value         { return special(tagFalse) }
func Hole() Value          { return special(tagHole) }
func Uninitialized() Value { return special(tagUninitialized) }
func NaN() Value           { return Value{n: math.Float64frombits(canonicalNaN)} }

func Bool(b bool) Value {
	if b {
		return True()
	}
	return False()
}

// Number requires that the bits of a NaN f lie below 0xFFFE000000000000, where the tags of the other kinds begin, which
// holds for every NaN that arithmetic makes from such operands.
func Number(f float64) Value { return Value{n: f} }

// NumberFromBits turns every NaN into the canonical NaN, as a NaN with a payload could reach the tag range through a
// sign change.
func NumberFromBits(b uint64) Value {
	f := math.Float64frombits(b)
	if math.IsNaN(f) {
		return NaN()
	}
	return Value{n: f}
}

// FromObject requires that p points at an object.
func FromObject(p unsafe.Pointer) Value { return Value{p: p, n: math.Float64frombits(tagObject)} }

// FromSymbol requires that atom is a symbol, not an interned string.
func FromSymbol(atom *Atom) Value {
	return Value{p: unsafe.Pointer(atom), n: math.Float64frombits(tagSymbol)}
}

// FromBigInt requires that b does not change afterwards.
func FromBigInt(b *big.Int) Value {
	return Value{p: unsafe.Pointer(b), n: math.Float64frombits(tagBigInt)}
}

// FromInternal requires that p is not nil.
func FromInternal(p unsafe.Pointer) Value { return Value{p: p, n: math.Float64frombits(tagInternal)} }

func (v Value) Kind() Kind {
	if v.p == nil {
		return KindNumber
	}
	b := v.bits()
	if b >= stringTag {
		return KindString
	}
	return Kind(b & kindMask)
}

func (v Value) IsNumber() bool { return v.p == nil }

func BothNumbers(a, b Value) bool {
	return uintptr(a.p)|uintptr(b.p) == 0 // Avoids a second branch on the arithmetic fast path.
}

func (v Value) IsString() bool { return v.bits() >= stringTag }

func (v Value) IsObject() bool { return v.bits() == tagObject }

func (v Value) IsSymbol() bool { return v.bits() == tagSymbol }

func (v Value) IsBigInt() bool { return v.bits() == tagBigInt }

func (v Value) IsUndefined() bool { return v.bits() == tagUndefined }

func (v Value) IsNull() bool { return v.bits() == tagNull }

func (v Value) IsNullish() bool {
	return v.bits()-tagUndefined <= tagNull-tagUndefined // Avoids a second compare, as the two tags are adjacent.
}

func (v Value) IsBoolean() bool { return v.bits()&^trueBit == tagFalse }

func (v Value) IsTrue() bool { return v.bits() == tagTrue }

func (v Value) IsHole() bool { return v.bits() == tagHole }

func (v Value) IsUninitialized() bool { return v.bits() == tagUninitialized }

func (v Value) IsInternal() bool { return v.bits() == tagInternal }

// Float requires that v is a number.
func (v Value) Float() float64 { return v.n }

// Str requires that v is a string.
func (v Value) Str() String { return String{p: v.p, w: v.bits() &^ stringTag} }

// Symbol requires that v is a symbol.
func (v Value) Symbol() *Atom { return (*Atom)(v.p) }

// BigInt requires that v is a BigInt, and the result must not be changed.
func (v Value) BigInt() *big.Int { return (*big.Int)(v.p) }

// Pointer requires that v is an object or an internal marker.
func (v Value) Pointer() unsafe.Pointer { return v.p }

// identical compares the two words, so equal strings with different payloads are not identical.
func identical(a, b Value) bool { return a.p == b.p && a.bits() == b.bits() }

func (v Value) bits() uint64 { return math.Float64bits(v.n) }
