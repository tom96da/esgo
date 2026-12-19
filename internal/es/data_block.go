// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

// Data Blocks (6.2.9).

// blockAlignment is the factor of the size of a block for which the allocator aligns every element type.
const blockAlignment = 8

// questionSize is the size of a block from which the system is asked for the memory first. Keeps the common sizes free
// of system calls.
const questionSize = 64 << 20

// CreateByteDataBlock returns size bytes of zero, and throws RangeError when they cannot be had.
func CreateByteDataBlock(c *Agent, size float64) []byte {
	block, ok := newBlock(size, size)
	if !ok {
		throwBlockTooLarge(c)
	}
	return block
}

func throwBlockTooLarge(c *Agent) {
	c.ThrowRangeError("there is not enough memory for the ArrayBuffer")
}

// newBlock returns size bytes of zero with room for capacity bytes, and false when they cannot be had.
func newBlock(size, capacity float64) ([]byte, bool) {
	if !addressesAvailable(capacity) {
		return nil, false
	}
	n := (int(capacity) + blockAlignment - 1) &^ (blockAlignment - 1)
	if !memoryAvailable(n) {
		return nil, false // Keeps the allocation from ending the process, as no code can recover from that.
	}
	return make([]byte, int(size), n), true
}

// addressesAvailable reports whether the system has the addresses to give for a block of size bytes.
func addressesAvailable(size float64) bool {
	return size < questionSize || mappable(int(size), false)
}

// memoryAvailable reports whether the system has the memory to give for a block of size bytes.
func memoryAvailable(size int) bool {
	const extra, records = 64 << 20, 256 // More than the heap maps beyond the block, with the records that it keeps of it.
	return size < questionSize || mappable(size+extra+size/records, true)
}

// resizeBlock returns block with size bytes, of which the added ones are zero, and false when they cannot be had. It
// may change block, whose bytes past its length are zero. The block never needs more than limit bytes.
func resizeBlock(block []byte, size, limit float64) ([]byte, bool) {
	const spare = 4 // Gives memory back once the block needs less than this part of it.
	if size < float64(cap(block)/spare) {
		if smaller, ok := newBlock(size, size); ok {
			copy(smaller, block)
			return smaller, true
		}
	}
	if size <= float64(cap(block)) {
		clear(block[min(int(size), len(block)):])
		return block[:int(size)], true
	}
	const growth = 2 // Avoids a copy at each step of a block that grows in many.
	grown, ok := newBlock(size, min(max(size, growth*float64(len(block))), limit))
	if !ok {
		grown, ok = newBlock(size, size)
	}
	copy(grown, block)
	return grown, ok
}
