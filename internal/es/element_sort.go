// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"math"
	"slices"
	"unsafe"

	"github.com/tom96da/esgo/internal/value"
)

// Sort sorts the elements in place, in the order of CompareTypedArrayElements without a comparator. They must be
// aligned for their type, as those of a TypedArray are.
func (t ElementType) Sort(c *Agent, elements []byte) {
	switch t.shift() {
	case byteShift:
		sortAs[uint8](c, t, elements)
	case halfShift:
		sortAs[uint16](c, t, elements)
	case wordShift:
		sortAs[uint32](c, t, elements)
	default:
		sortAs[uint64](c, t, elements)
	}
}

// sortAs sorts the elements as integers T of their size that have the order of the elements.
func sortAs[T uint8 | uint16 | uint32 | uint64](c *Agent, t ElementType, elements []byte) {
	size := t.Size()
	// Avoids a block for the integers, which take the place of the elements.
	keys := unsafe.Slice((*T)(unsafe.Pointer(unsafe.SliceData(elements))), len(elements)/size)
	converted := 0
	defer func() { // Keeps the integers from staying in the array when an interrupt ends the sort.
		for i, key := range keys[:converted] {
			t.PutBits(elements[i*size:], t.fromSortKey(uint64(key)))
		}
	}()
	for i := range keys {
		c.Safepoint()
		keys[i] = T(t.sortKey(t.Bits(elements[i*size:])))
		converted++
	}
	if !slices.IsSorted(keys) {
		const partitions = 64 // Bounds the time for an order of the integers that the choice of the pivots does not suit.
		sortKeys(c, keys, partitions)
	}
}

// sortKeys sorts the integers with at most the given number of partitions inside one another.
func sortKeys[T uint8 | uint16 | uint32 | uint64](c *Agent, keys []T, partitions int) {
	const uninterrupted = 1 << 16 // Lets an interrupt end the sort of a long array.
	for ; len(keys) > uninterrupted && partitions > 0; partitions-- {
		lower, upper := partition(c, keys)
		sortKeys(c, keys[:lower], partitions-1)
		keys = keys[upper:]
	}
	slices.Sort(keys)
}

// partition moves the integers below a pivot to the front and those above it to the back. It returns the end of the
// first and the start of the last.
func partition[T uint8 | uint16 | uint32 | uint64](c *Agent, keys []T) (int, int) {
	const quarters = 4
	x, y, z := keys[len(keys)/quarters], keys[len(keys)/2], keys[len(keys)/quarters*3]
	pivot := max(min(x, y), min(max(x, y), z)) // The median.
	lower, upper := 0, len(keys)
	for i := 0; i < upper; {
		c.Safepoint()
		switch key := keys[i]; {
		case key < pivot:
			keys[lower], keys[i] = key, keys[lower]
			lower++
			i++
		case key > pivot:
			upper--
			keys[i], keys[upper] = keys[upper], key
		default:
			i++
		}
	}
	return lower, upper
}

// sortKey returns an integer for the bits of an element, which has no bits past its size.
func (t ElementType) sortKey(bits uint64) uint64 {
	sign := t.signBit()
	if !t.IsFloat() {
		return bits ^ sign
	}
	if infinity := t.ToBits(value.Number(math.Inf(1))); bits&^sign > infinity {
		return bits | sign // Puts each NaN last, also one with a sign.
	}
	if bits&sign != 0 {
		return ^bits & (sign<<1 - 1)
	}
	return bits | sign
}

// fromSortKey returns the bits of the element that key stands for, where a NaN has lost its sign.
func (t ElementType) fromSortKey(key uint64) uint64 {
	sign := t.signBit()
	if !t.IsFloat() || key&sign != 0 {
		return key ^ sign
	}
	return ^key & (sign<<1 - 1)
}

// signBit returns the bit of the sign of an element, and 0 for a type without one.
func (t ElementType) signBit() uint64 {
	switch t {
	case Uint8, Uint8Clamped, Uint16, Uint32, BigUint64:
		return 0
	case Int8, Int16, Int32, BigInt64, Float16, Float32, Float64, ElementTypeCount:
	}
	const bitsPerByte = 8
	return 1 << (t.Size()*bitsPerByte - 1)
}
