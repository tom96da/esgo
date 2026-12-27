// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/system"

// Data Blocks (6.2.9).

// blockAlignment is the multiple that the capacity of a block is rounded up to, which aligns every element type.
const blockAlignment = 8

func CreateByteDataBlock(a *Agent, size float64) []byte {
	block, ok := newBlock(size, size)
	if !ok {
		throwBlockTooLarge(a)
	}
	return block
}

func throwBlockTooLarge(a *Agent) {
	a.ThrowRangeError("there is not enough memory for the ArrayBuffer")
}

// newBlock asks the system for the memory before it makes the block.
func newBlock(size, capacity float64) ([]byte, bool) {
	n := (int(capacity) + blockAlignment - 1) &^ (blockAlignment - 1)
	return system.Allocate[byte](int(size), n)
}

// resizeBlock requires and keeps the bytes of block past its length at zero, and may change block. The block never
// needs more than limit bytes.
func resizeBlock(block []byte, size, limit float64) ([]byte, bool) {
	const spare = 4
	if size < float64(cap(block)/spare) { // Avoids holding much more memory than the block needs.
		if smaller, ok := newBlock(size, size); ok {
			copy(smaller, block)
			return smaller, true
		}
	}
	if size <= float64(cap(block)) {
		clear(block[min(int(size), len(block)):])
		return block[:int(size)], true
	}
	capacity := min(max(size, 2*float64(len(block))), limit) //nolint:mnd // a doubling spares a copy at each step
	grown, ok := newBlock(size, capacity)
	if !ok {
		grown, ok = newBlock(size, size)
	}
	copy(grown, block)
	return grown, ok
}
