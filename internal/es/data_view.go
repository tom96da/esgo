// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/value"

// DataView Objects (25.3).

type DataView struct {
	Object

	viewedArrayBuffer *ArrayBuffer
	byteLength        int // AutoLength for the length that its buffer gives it.
	byteOffset        int
}

//nolint:gochecknoglobals // a kind is a fixed table that every agent shares
var dataViewKind = &ObjectKind{Name: "DataView"}

// AsDataView returns the DataView in v, and false when v is none.
func AsDataView(_ *Agent, v value.Value) (*DataView, bool) {
	return OfKind[DataView](v, dataViewKind)
}

// NewDataView returns a DataView of byteLength bytes, which start at byteOffset of buffer.
func NewDataView(a *Agent, proto *Object, buffer *ArrayBuffer, byteOffset, byteLength int) *DataView {
	view := &DataView{viewedArrayBuffer: buffer, byteLength: byteLength, byteOffset: byteOffset}
	return Create(a, proto, dataViewKind, view)
}

// Bytes returns the bytes of the view, until the buffer is resized or detached. It reports false when
// IsViewOutOfBounds.
func (view *DataView) Bytes() ([]byte, bool) {
	return view.viewedArrayBuffer.viewed(view.byteOffset, view.byteLength, byteShift)
}

// ViewedArrayBuffer returns [[ViewedArrayBuffer]].
func (view *DataView) ViewedArrayBuffer() *ArrayBuffer { return view.viewedArrayBuffer }

// ByteOffset returns [[ByteOffset]].
func (view *DataView) ByteOffset() int { return view.byteOffset }
