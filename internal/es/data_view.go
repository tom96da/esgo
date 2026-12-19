// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/value"

// DataView Objects (25.3).

type DataView struct {
	Object

	buffer     *ArrayBuffer
	byteOffset int
	byteLength int // AutoLength for the length that its buffer gives it.
}

//nolint:gochecknoglobals // a kind is a fixed table that every agent shares
var dataViewKind = &ObjectKind{Name: "DataView"}

// AsDataView returns the DataView in v, and false when v is none.
func AsDataView(_ *Agent, v value.Value) (*DataView, bool) {
	return OfKind[DataView](v, dataViewKind)
}

// NewDataView returns a DataView of byteLength bytes, which start at byteOffset of buffer.
func NewDataView(c *Agent, proto *Object, buffer *ArrayBuffer, byteOffset, byteLength int) *DataView {
	return Create(c, proto, dataViewKind, &DataView{buffer: buffer, byteOffset: byteOffset, byteLength: byteLength})
}

// Bytes returns the bytes of the view, until the buffer is resized or detached. It reports false when
// IsViewOutOfBounds.
func (view *DataView) Bytes() ([]byte, bool) {
	return view.buffer.viewed(view.byteOffset, view.byteLength, byteShift)
}

// Buffer returns [[ViewedArrayBuffer]].
func (view *DataView) Buffer() *ArrayBuffer { return view.buffer }

// ByteOffset returns [[ByteOffset]].
func (view *DataView) ByteOffset() int { return view.byteOffset }
