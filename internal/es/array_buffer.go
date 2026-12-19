// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/value"

// ArrayBuffer Objects (25.1).

type ArrayBuffer struct {
	Object

	data          []byte  // Nil once the buffer is detached.
	maxByteLength float64 // Negative for a fixed-length buffer.
}

// FixedLength stands for a maximum byte length that is empty.
const FixedLength = -1

// AutoLength stands for the length of a view that is auto.
const AutoLength = -1

//nolint:gochecknoglobals // a kind is a fixed table that every agent shares
var arrayBufferKind = &ObjectKind{Name: "ArrayBuffer"}

// AsArrayBuffer returns the ArrayBuffer in v, and false when v is none.
func AsArrayBuffer(_ *Agent, v value.Value) (*ArrayBuffer, bool) {
	return OfKind[ArrayBuffer](v, arrayBufferKind)
}

// AllocateArrayBuffer throws RangeError when the buffer cannot be had.
func AllocateArrayBuffer(c *Agent, ctor *Object, byteLength, maxByteLength float64) *ArrayBuffer {
	if maxByteLength != FixedLength && byteLength > maxByteLength {
		c.ThrowRangeError("the length of the ArrayBuffer is greater than its maximum length")
	}
	proto := GetPrototypeFromConstructor(c, ctor, ArrayBufferPrototype)
	data := CreateByteDataBlock(c, byteLength)
	if !addressesAvailable(maxByteLength) {
		throwBlockTooLarge(c)
	}
	return createArrayBuffer(c, proto, data, maxByteLength)
}

// NewArrayBuffer returns a fixed-length ArrayBuffer of the current realm with the bytes of block. Those past its length
// are zero.
func NewArrayBuffer(c *Agent, block []byte) *ArrayBuffer {
	length := float64(len(block))
	block, _ = resizeBlock(block, length, length) // Keeps a short result from holding a large block.
	return createArrayBuffer(c, c.realm.Intrinsic(ArrayBufferPrototype), block, FixedLength)
}

func createArrayBuffer(c *Agent, proto *Object, data []byte, maxByteLength float64) *ArrayBuffer {
	return Create(c, proto, arrayBufferKind, &ArrayBuffer{data: data, maxByteLength: maxByteLength})
}

// Bytes returns the bytes of the buffer, which a resize replaces, and nil when it is detached.
func (buf *ArrayBuffer) Bytes() []byte { return buf.data }

// CopyAndDetach is ArrayBufferCopyAndDetach with a length that is converted already. It moves the bytes instead of
// copying them where it can.
func (buf *ArrayBuffer) CopyAndDetach(c *Agent, byteLength, maxByteLength float64) *ArrayBuffer {
	limit := maxByteLength
	if maxByteLength == FixedLength {
		limit = byteLength
	} else if byteLength > maxByteLength {
		c.ThrowRangeError("the new length is greater than the maximum length of the ArrayBuffer")
	}
	data, ok := resizeBlock(buf.data, byteLength, limit)
	if !ok {
		throwBlockTooLarge(c)
	}
	buf.Detach()
	return createArrayBuffer(c, c.realm.Intrinsic(ArrayBufferPrototype), data, maxByteLength)
}

// IsDetached is IsDetachedBuffer.
func (buf *ArrayBuffer) IsDetached() bool { return buf.data == nil }

// Detach is DetachArrayBuffer.
func (buf *ArrayBuffer) Detach() { buf.data = nil }

// IsFixedLength is IsFixedLengthArrayBuffer.
func (buf *ArrayBuffer) IsFixedLength() bool { return buf.maxByteLength == FixedLength }

// MaxByteLength returns FixedLength for a fixed-length buffer.
func (buf *ArrayBuffer) MaxByteLength() float64 { return buf.maxByteLength }

// Resize requires a resizable buffer that is not detached and a length up to its maximum. It throws RangeError when the
// memory cannot be had.
func (buf *ArrayBuffer) Resize(c *Agent, byteLength float64) {
	data, ok := resizeBlock(buf.data, byteLength, buf.maxByteLength)
	if !ok {
		throwBlockTooLarge(c)
	}
	buf.data = data
}

// viewed returns the bytes of a view of length elements, whose size has the logarithm shift, from byteOffset on. It
// reports false when the view is out of bounds. Nothing is kept, so that no view reads bytes that the buffer gave up.
func (buf *ArrayBuffer) viewed(byteOffset, length int, shift uint) ([]byte, bool) {
	if buf.data == nil || byteOffset > len(buf.data) {
		return nil, false
	}
	if length == AutoLength {
		length = (len(buf.data) - byteOffset) >> shift
	}
	end := byteOffset + length<<shift
	if end > len(buf.data) {
		return nil, false
	}
	return buf.data[byteOffset:end], true
}
