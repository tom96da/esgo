// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"math/bits"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// DataView Objects (25.3).

// dataViewConstructor is the DataView constructor.
type dataViewConstructor struct{}

// dataView is the DataView that a method of DataView.prototype is called on.
type dataView struct{ *es.DataView }

func asDataView(c *es.Agent, v value.Value) (dataView, bool) {
	view, ok := es.AsDataView(c, v)
	return dataView{view}, ok
}

var dataViewBuiltin = es.BuiltinClass{
	Name: "DataView",
	Constructor: &es.BuiltinConstructor[dataViewConstructor]{
		Intrinsic: es.DataViewConstructor,
		Length:    1,
		Construct: dataViewConstructor.construct,
		Properties: []es.Property[dataViewConstructor]{
			{Name: "prototype", Value: es.DataViewPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[dataView]{
		Intrinsic: es.DataViewPrototype,
		This:      asDataView,
		What:      "a DataView",
		Properties: []es.Property[dataView]{
			{Name: "buffer", Getter: dataView.buffer},
			{Name: "byteLength", Getter: dataView.byteLength},
			{Name: "byteOffset", Getter: dataView.byteOffset},
			{Name: "constructor", Value: es.DataViewConstructor},
			{Name: "getBigInt64", Length: 1, Method: dataView.getBigInt64},
			{Name: "getBigUint64", Length: 1, Method: dataView.getBigUint64},
			{Name: "getFloat16", Length: 1, Method: dataView.getFloat16},
			{Name: "getFloat32", Length: 1, Method: dataView.getFloat32},
			{Name: "getFloat64", Length: 1, Method: dataView.getFloat64},
			{Name: "getInt8", Length: 1, Method: dataView.getInt8},
			{Name: "getInt16", Length: 1, Method: dataView.getInt16},
			{Name: "getInt32", Length: 1, Method: dataView.getInt32},
			{Name: "getUint8", Length: 1, Method: dataView.getUint8},
			{Name: "getUint16", Length: 1, Method: dataView.getUint16},
			{Name: "getUint32", Length: 1, Method: dataView.getUint32},
			{Name: "setBigInt64", Length: 2, Method: dataView.setBigInt64},
			{Name: "setBigUint64", Length: 2, Method: dataView.setBigUint64},
			{Name: "setFloat16", Length: 2, Method: dataView.setFloat16},
			{Name: "setFloat32", Length: 2, Method: dataView.setFloat32},
			{Name: "setFloat64", Length: 2, Method: dataView.setFloat64},
			{Name: "setInt8", Length: 2, Method: dataView.setInt8},
			{Name: "setInt16", Length: 2, Method: dataView.setInt16},
			{Name: "setInt32", Length: 2, Method: dataView.setInt32},
			{Name: "setUint8", Length: 2, Method: dataView.setUint8},
			{Name: "setUint16", Length: 2, Method: dataView.setUint16},
			{Name: "setUint32", Length: 2, Method: dataView.setUint32},
			{Symbol: value.SymbolToStringTag, Value: "DataView", Attrs: es.ConfigurableOnly},
		},
	},
}

func (dataViewConstructor) construct(c *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget == nil {
		c.ThrowTypeError(es.QuoteName("DataView") + " cannot be called without new")
	}
	buffer, ok := es.AsArrayBuffer(c, es.Argument(args, 0))
	if !ok {
		c.ThrowTypeError(es.NotA("the argument of DataView", es.Argument(args, 0), "an ArrayBuffer"))
	}
	offset := es.ToIndex(c, es.Argument(args, 1), "the byte offset")
	requireAttached(c, buffer)
	bufferByteLength := float64(len(buffer.Bytes()))
	requireInBounds(c, offset, bufferByteLength)
	viewByteLength := float64(es.AutoLength)
	if byteLength := es.Argument(args, 2); !byteLength.IsUndefined() {
		viewByteLength = es.ToIndex(c, byteLength, "the length of the DataView")
		requireInBounds(c, offset+viewByteLength, bufferByteLength)
	} else if buffer.IsFixedLength() {
		viewByteLength = bufferByteLength - offset
	}
	proto := es.GetPrototypeFromConstructor(c, newTarget, es.DataViewPrototype)
	requireAttached(c, buffer) // The calls of the program may have detached or resized it.
	requireInBounds(c, offset+max(viewByteLength, 0), float64(len(buffer.Bytes())))
	return es.NewDataView(c, proto, buffer, int(offset), int(viewByteLength)).Value()
}

// requireInBounds throws RangeError when a view that ends at end does not fit in a buffer of bufferByteLength bytes.
func requireInBounds(c *es.Agent, end, bufferByteLength float64) {
	if end > bufferByteLength {
		c.ThrowRangeError("the DataView is out of the bounds of the ArrayBuffer")
	}
}

func (view dataView) buffer(*es.Agent) value.Value { return view.Buffer().Value() }

func (view dataView) byteLength(*es.Agent) value.Value {
	b, _ := view.Bytes()
	return value.Number(float64(len(b)))
}

func (view dataView) byteOffset(*es.Agent) value.Value {
	if _, ok := view.Bytes(); !ok {
		return value.Number(0)
	}
	return value.Number(float64(view.ByteOffset()))
}

// validBytes returns the bytes of the view, and throws TypeError when IsViewOutOfBounds.
func (view dataView) validBytes(c *es.Agent) []byte {
	b, ok := view.Bytes()
	if !ok {
		c.ThrowTypeError("the DataView is out of the bounds of its ArrayBuffer, or that is detached")
	}
	return b
}

// getValue is GetViewValue with the arguments of a method.
func (view dataView) getValue(c *es.Agent, args []value.Value, t es.ElementType) value.Value {
	index := es.ToIndex(c, es.Argument(args, 0), "the byte offset")
	element := view.element(c, index, t)
	return t.FromBits(inByteOrder(t.Bits(element), t, es.Argument(args, 1)))
}

// setValue is SetViewValue with the arguments of a method.
func (view dataView) setValue(c *es.Agent, args []value.Value, t es.ElementType) value.Value {
	index := es.ToIndex(c, es.Argument(args, 0), "the byte offset")
	v := t.Convert(c, es.Argument(args, 1))
	element := view.element(c, index, t)
	t.PutBits(element, inByteOrder(t.ToBits(v), t, es.Argument(args, 2)))
	return value.Undefined()
}

// element returns the bytes of an element of type t at index, and throws when the view does not have them.
func (view dataView) element(c *es.Agent, index float64, t es.ElementType) []byte {
	b := view.validBytes(c)
	if index+float64(t.Size()) > float64(len(b)) {
		c.ThrowRangeError("the byte offset is outside the bounds of the DataView")
	}
	return b[int(index):]
}

// inByteOrder reverses the bytes of an element unless littleEndian is true.
func inByteOrder(element uint64, t es.ElementType, littleEndian value.Value) uint64 {
	if es.ToBoolean(littleEndian) {
		return element
	}
	const allBits = 64
	return bits.ReverseBytes64(element) >> (allBits - t.Size()*allBits/8)
}

func (view dataView) getBigInt64(c *es.Agent, args []value.Value) value.Value {
	return view.getValue(c, args, es.BigInt64)
}

func (view dataView) getBigUint64(c *es.Agent, args []value.Value) value.Value {
	return view.getValue(c, args, es.BigUint64)
}

func (view dataView) getFloat16(c *es.Agent, args []value.Value) value.Value {
	return view.getValue(c, args, es.Float16)
}

func (view dataView) getFloat32(c *es.Agent, args []value.Value) value.Value {
	return view.getValue(c, args, es.Float32)
}

func (view dataView) getFloat64(c *es.Agent, args []value.Value) value.Value {
	return view.getValue(c, args, es.Float64)
}

func (view dataView) getInt8(c *es.Agent, args []value.Value) value.Value {
	return view.getValue(c, args, es.Int8)
}

func (view dataView) getInt16(c *es.Agent, args []value.Value) value.Value {
	return view.getValue(c, args, es.Int16)
}

func (view dataView) getInt32(c *es.Agent, args []value.Value) value.Value {
	return view.getValue(c, args, es.Int32)
}

func (view dataView) getUint8(c *es.Agent, args []value.Value) value.Value {
	return view.getValue(c, args, es.Uint8)
}

func (view dataView) getUint16(c *es.Agent, args []value.Value) value.Value {
	return view.getValue(c, args, es.Uint16)
}

func (view dataView) getUint32(c *es.Agent, args []value.Value) value.Value {
	return view.getValue(c, args, es.Uint32)
}

func (view dataView) setBigInt64(c *es.Agent, args []value.Value) value.Value {
	return view.setValue(c, args, es.BigInt64)
}

func (view dataView) setBigUint64(c *es.Agent, args []value.Value) value.Value {
	return view.setValue(c, args, es.BigUint64)
}

func (view dataView) setFloat16(c *es.Agent, args []value.Value) value.Value {
	return view.setValue(c, args, es.Float16)
}

func (view dataView) setFloat32(c *es.Agent, args []value.Value) value.Value {
	return view.setValue(c, args, es.Float32)
}

func (view dataView) setFloat64(c *es.Agent, args []value.Value) value.Value {
	return view.setValue(c, args, es.Float64)
}

func (view dataView) setInt8(c *es.Agent, args []value.Value) value.Value {
	return view.setValue(c, args, es.Int8)
}

func (view dataView) setInt16(c *es.Agent, args []value.Value) value.Value {
	return view.setValue(c, args, es.Int16)
}

func (view dataView) setInt32(c *es.Agent, args []value.Value) value.Value {
	return view.setValue(c, args, es.Int32)
}

func (view dataView) setUint8(c *es.Agent, args []value.Value) value.Value {
	return view.setValue(c, args, es.Uint8)
}

func (view dataView) setUint16(c *es.Agent, args []value.Value) value.Value {
	return view.setValue(c, args, es.Uint16)
}

func (view dataView) setUint32(c *es.Agent, args []value.Value) value.Value {
	return view.setValue(c, args, es.Uint32)
}
