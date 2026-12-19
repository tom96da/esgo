// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"encoding/binary"
	"math"
	"math/big"

	"github.com/tom96da/esgo/internal/value"
)

// ElementType is a TypedArray element type. The elements of every type are little-endian in their buffer.
type ElementType uint8

// The element types in the order of the table of the TypedArray constructors (23.2).
const (
	Int8 ElementType = iota
	Uint8
	Uint8Clamped
	Int16
	Uint16
	Int32
	Uint32
	BigInt64
	BigUint64
	Float16
	Float32
	Float64
	ElementTypeCount
)

// The logarithms of the sizes of the elements in bytes.
const (
	byteShift = iota
	halfShift
	wordShift
	longShift
)

// Size is the Element Size of the type.
func (t ElementType) Size() int { return 1 << t.shift() }

// IsBigInt is IsBigIntElementType.
func (t ElementType) IsBigInt() bool { return t == BigInt64 || t == BigUint64 }

// IsFloat reports whether the elements are floating-point numbers.
func (t ElementType) IsFloat() bool { return t >= Float16 && t <= Float64 }

// Convert is ToBigInt for an element type of BigInts, and ToNumber otherwise.
func (t ElementType) Convert(c *Agent, v value.Value) value.Value {
	if v.IsNumber() && !t.IsBigInt() {
		return v // Avoids a conversion for the most common values.
	}
	if t.IsBigInt() {
		return value.FromBigInt(ToBigInt(c, v))
	}
	return value.Number(ToNumber(c, v))
}

// Bits returns the bits of the element that b starts with.
func (t ElementType) Bits(b []byte) uint64 {
	switch t.shift() {
	case byteShift:
		return uint64(b[0])
	case halfShift:
		return uint64(binary.LittleEndian.Uint16(b))
	case wordShift:
		return uint64(binary.LittleEndian.Uint32(b))
	}
	return binary.LittleEndian.Uint64(b)
}

// PutBits stores the bits of an element at the start of b.
//
//nolint:gosec // an element takes the low bits
func (t ElementType) PutBits(b []byte, bits uint64) {
	switch t.shift() {
	case byteShift:
		b[0] = byte(bits)
	case halfShift:
		binary.LittleEndian.PutUint16(b, uint16(bits))
	case wordShift:
		binary.LittleEndian.PutUint32(b, uint32(bits))
	default:
		binary.LittleEndian.PutUint64(b, bits)
	}
}

// FromBits is the part of RawBytesToNumeric that follows the order of the bytes.
//
//nolint:gosec // an element is in the low bits
func (t ElementType) FromBits(bits uint64) value.Value {
	switch t {
	case Int8:
		return value.Number(float64(int8(bits)))
	case Int16:
		return value.Number(float64(int16(bits)))
	case Int32:
		return value.Number(float64(int32(bits)))
	case BigInt64:
		return value.FromBigInt(big.NewInt(int64(bits)))
	case BigUint64:
		return value.FromBigInt(new(big.Int).SetUint64(bits))
	case Float16:
		return canonicalNumber(value.Float16FromBits(uint16(bits)))
	case Float32:
		return canonicalNumber(float64(math.Float32frombits(uint32(bits))))
	case Float64:
		return value.NumberFromBits(bits)
	case Uint8, Uint8Clamped, Uint16, Uint32, ElementTypeCount:
	}
	return value.Number(float64(bits))
}

// canonicalNumber keeps the payload of a NaN that a program wrote as bytes from standing for a value of another type.
func canonicalNumber(f float64) value.Value { return value.NumberFromBits(math.Float64bits(f)) }

// ToBits is the part of NumericToRawBytes that goes before the order of the bytes. The bits past the size of the
// element are not cleared.
func (t ElementType) ToBits(val value.Value) uint64 {
	switch t {
	case Uint8Clamped:
		return uint64(math.RoundToEven(min(max(zeroForNaN(val.Float()), 0), math.MaxUint8)))
	case BigInt64, BigUint64:
		return bigIntBits(val.BigInt())
	case Float16:
		return uint64(value.Float16Bits(val.Float()))
	case Float32:
		return uint64(math.Float32bits(float32(val.Float())))
	case Float64:
		return math.Float64bits(val.Float())
	case Int8, Uint8, Int16, Uint16, Int32, Uint32, ElementTypeCount:
	}
	return uint64(value.ToUint32(val.Float()))
}

func zeroForNaN(f float64) float64 {
	if math.IsNaN(f) {
		return 0
	}
	return f
}

// bigIntBits returns the low 64 bits of x in two's complement.
//
//nolint:gosec // the sign goes into the bits
func bigIntBits(x *big.Int) uint64 {
	if x.IsInt64() {
		return uint64(x.Int64()) // Avoids another BigInt for the most common values.
	}
	return new(big.Int).And(x, new(big.Int).SetUint64(math.MaxUint64)).Uint64()
}

// Get returns the element that b starts with.
func (t ElementType) Get(b []byte) value.Value { return t.FromBits(t.Bits(b)) }

// Set stores v, a BigInt or a Number as the element type has, at the start of b.
func (t ElementType) Set(b []byte, v value.Value) { t.PutBits(b, t.ToBits(v)) }

// shift returns the logarithm of the size of an element.
func (t ElementType) shift() uint {
	switch t {
	case Int8, Uint8, Uint8Clamped:
		return byteShift
	case Int16, Uint16, Float16:
		return halfShift
	case Int32, Uint32, Float32:
		return wordShift
	case BigInt64, BigUint64, Float64, ElementTypeCount:
	}
	return longShift
}
