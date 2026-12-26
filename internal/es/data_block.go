// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

// Data Blocks (6.2.9).

// blockAlignment is the multiple that the capacity of a block is rounded up to, which aligns every element type.
const blockAlignment = 8

// questionSize is the size of a block from which the system is asked for the memory first. Keeps the common sizes free
// of system calls.
const questionSize = 64 << 20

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

func newBlock(size, capacity float64) ([]byte, bool) {
	if !addressesAvailable(capacity) {
		return nil, false
	}
	n := (int(capacity) + blockAlignment - 1) &^ (blockAlignment - 1)
	if !memoryAvailable(n) { // Keeps the allocation from ending the process, as no code can recover from that.
		return nil, false
	}
	return make([]byte, int(size), n), true
}

func addressesAvailable(size float64) bool {
	return size < questionSize || mappable(int(size), false)
}

func memoryAvailable(size int) bool {
	const (
		extra   = 64 << 20 // More than the heap maps beyond a block.
		records = 256      // The heap keeps one byte of records for each this many bytes of a block.
	)
	return size < questionSize || mappable(size+extra+size/records, true)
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
