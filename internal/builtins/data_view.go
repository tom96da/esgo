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

// dataViewPrototype is the DataView that a method of DataView.prototype is called on.
type dataViewPrototype struct{ *es.DataView }

func asDataViewPrototype(a *es.Agent, v value.Value) (dataViewPrototype, bool) {
	view, ok := es.AsDataView(a, v)
	return dataViewPrototype{view}, ok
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
	Prototype: &es.BuiltinObject[dataViewPrototype]{
		Intrinsic: es.DataViewPrototype,
		This:      asDataViewPrototype,
		What:      "a DataView",
		Properties: []es.Property[dataViewPrototype]{
			{Name: "buffer", Getter: dataViewPrototype.buffer},
			{Name: "byteLength", Getter: dataViewPrototype.byteLength},
			{Name: "byteOffset", Getter: dataViewPrototype.byteOffset},
			{Name: "constructor", Value: es.DataViewConstructor},
			{Name: "getBigInt64", Length: 1, Method: dataViewPrototype.getBigInt64},
			{Name: "getBigUint64", Length: 1, Method: dataViewPrototype.getBigUint64},
			{Name: "getFloat16", Length: 1, Method: dataViewPrototype.getFloat16},
			{Name: "getFloat32", Length: 1, Method: dataViewPrototype.getFloat32},
			{Name: "getFloat64", Length: 1, Method: dataViewPrototype.getFloat64},
			{Name: "getInt8", Length: 1, Method: dataViewPrototype.getInt8},
			{Name: "getInt16", Length: 1, Method: dataViewPrototype.getInt16},
			{Name: "getInt32", Length: 1, Method: dataViewPrototype.getInt32},
			{Name: "getUint8", Length: 1, Method: dataViewPrototype.getUint8},
			{Name: "getUint16", Length: 1, Method: dataViewPrototype.getUint16},
			{Name: "getUint32", Length: 1, Method: dataViewPrototype.getUint32},
			{Name: "setBigInt64", Length: 2, Method: dataViewPrototype.setBigInt64},
			{Name: "setBigUint64", Length: 2, Method: dataViewPrototype.setBigUint64},
			{Name: "setFloat16", Length: 2, Method: dataViewPrototype.setFloat16},
			{Name: "setFloat32", Length: 2, Method: dataViewPrototype.setFloat32},
			{Name: "setFloat64", Length: 2, Method: dataViewPrototype.setFloat64},
			{Name: "setInt8", Length: 2, Method: dataViewPrototype.setInt8},
			{Name: "setInt16", Length: 2, Method: dataViewPrototype.setInt16},
			{Name: "setInt32", Length: 2, Method: dataViewPrototype.setInt32},
			{Name: "setUint8", Length: 2, Method: dataViewPrototype.setUint8},
			{Name: "setUint16", Length: 2, Method: dataViewPrototype.setUint16},
			{Name: "setUint32", Length: 2, Method: dataViewPrototype.setUint32},
			{Symbol: value.SymbolToStringTag, Value: "DataView", Attrs: es.ConfigurableAttrs},
		},
	},
}

func (dataViewConstructor) construct(a *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget == nil {
		es.ThrowConstructorCall(a, "DataView")
	}
	buffer, ok := es.AsArrayBuffer(a, es.Argument(args, 0))
	if !ok {
		a.ThrowTypeError(es.NotA("the buffer of DataView", es.Argument(args, 0), "an ArrayBuffer"))
	}
	offset := es.ToIndex(a, es.Argument(args, 1), "the byte offset of DataView")
	requireAttached(a, buffer)
	bufferByteLength := float64(len(buffer.Bytes()))
	requireInBounds(a, offset, bufferByteLength)
	viewByteLength := float64(es.AutoLength)
	if byteLength := es.Argument(args, 2); !byteLength.IsUndefined() {
		viewByteLength = es.ToIndex(a, byteLength, "the byte length of DataView")
		requireInBounds(a, offset+viewByteLength, bufferByteLength)
	} else if buffer.IsFixedLengthArrayBuffer() {
		viewByteLength = bufferByteLength - offset
	}
	proto := es.GetPrototypeFromConstructor(a, newTarget, es.DataViewPrototype)
	requireAttached(a, buffer) // The calls of the program may have detached or resized it.
	requireInBounds(a, offset+max(viewByteLength, 0), float64(len(buffer.Bytes())))
	return es.NewDataView(a, proto, buffer, int(offset), int(viewByteLength)).Value()
}

// requireInBounds throws RangeError when a view that ends at end does not fit in a buffer of bufferByteLength bytes.
func requireInBounds(a *es.Agent, end, bufferByteLength float64) {
	if end > bufferByteLength {
		a.ThrowRangeError("the DataView is out of the bounds of the ArrayBuffer")
	}
}

func (view dataViewPrototype) buffer(*es.Agent) value.Value { return view.ViewedArrayBuffer().Value() }

func (view dataViewPrototype) byteLength(*es.Agent) value.Value {
	b, _ := view.Bytes()
	return value.Number(float64(len(b)))
}

func (view dataViewPrototype) byteOffset(*es.Agent) value.Value {
	if _, ok := view.Bytes(); !ok {
		return value.Number(0)
	}
	return value.Number(float64(view.ByteOffset()))
}

// validBytes returns the bytes of the view, and throws TypeError when IsViewOutOfBounds.
func (view dataViewPrototype) validBytes(a *es.Agent) []byte {
	b, ok := view.Bytes()
	if !ok {
		a.ThrowTypeError("the ArrayBuffer of the DataView is detached or too small for it")
	}
	return b
}

// getViewValue is GetViewValue with the arguments of a method.
func (view dataViewPrototype) getViewValue(a *es.Agent, args []value.Value, t es.ElementType, role string) value.Value {
	index := es.ToIndex(a, es.Argument(args, 0), role)
	element := view.element(a, index, t, role)
	return t.FromBits(inByteOrder(t.Bits(element), t, es.Argument(args, 1)))
}

// setViewValue is SetViewValue with the arguments of a method.
func (view dataViewPrototype) setViewValue(a *es.Agent, args []value.Value, t es.ElementType, role string) value.Value {
	index := es.ToIndex(a, es.Argument(args, 0), role)
	v := t.Convert(a, es.Argument(args, 1))
	element := view.element(a, index, t, role)
	t.PutBits(element, inByteOrder(t.ToBits(v), t, es.Argument(args, 2)))
	return value.Undefined()
}

// element returns the bytes of an element of type t at index, and throws when the view does not have them. A message
// names index by role.
func (view dataViewPrototype) element(a *es.Agent, index float64, t es.ElementType, role string) []byte {
	b := view.validBytes(a)
	if index+float64(t.Size()) > float64(len(b)) {
		a.ThrowRangeError(role + " is outside the bounds of the DataView")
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

func (view dataViewPrototype) getBigInt64(a *es.Agent, args []value.Value) value.Value {
	return view.getViewValue(a, args, es.BigInt64, "the byte offset of DataView.prototype.getBigInt64")
}

func (view dataViewPrototype) getBigUint64(a *es.Agent, args []value.Value) value.Value {
	return view.getViewValue(a, args, es.BigUint64, "the byte offset of DataView.prototype.getBigUint64")
}

func (view dataViewPrototype) getFloat16(a *es.Agent, args []value.Value) value.Value {
	return view.getViewValue(a, args, es.Float16, "the byte offset of DataView.prototype.getFloat16")
}

func (view dataViewPrototype) getFloat32(a *es.Agent, args []value.Value) value.Value {
	return view.getViewValue(a, args, es.Float32, "the byte offset of DataView.prototype.getFloat32")
}

func (view dataViewPrototype) getFloat64(a *es.Agent, args []value.Value) value.Value {
	return view.getViewValue(a, args, es.Float64, "the byte offset of DataView.prototype.getFloat64")
}

func (view dataViewPrototype) getInt8(a *es.Agent, args []value.Value) value.Value {
	return view.getViewValue(a, args, es.Int8, "the byte offset of DataView.prototype.getInt8")
}

func (view dataViewPrototype) getInt16(a *es.Agent, args []value.Value) value.Value {
	return view.getViewValue(a, args, es.Int16, "the byte offset of DataView.prototype.getInt16")
}

func (view dataViewPrototype) getInt32(a *es.Agent, args []value.Value) value.Value {
	return view.getViewValue(a, args, es.Int32, "the byte offset of DataView.prototype.getInt32")
}

func (view dataViewPrototype) getUint8(a *es.Agent, args []value.Value) value.Value {
	return view.getViewValue(a, args, es.Uint8, "the byte offset of DataView.prototype.getUint8")
}

func (view dataViewPrototype) getUint16(a *es.Agent, args []value.Value) value.Value {
	return view.getViewValue(a, args, es.Uint16, "the byte offset of DataView.prototype.getUint16")
}

func (view dataViewPrototype) getUint32(a *es.Agent, args []value.Value) value.Value {
	return view.getViewValue(a, args, es.Uint32, "the byte offset of DataView.prototype.getUint32")
}

func (view dataViewPrototype) setBigInt64(a *es.Agent, args []value.Value) value.Value {
	return view.setViewValue(a, args, es.BigInt64, "the byte offset of DataView.prototype.setBigInt64")
}

func (view dataViewPrototype) setBigUint64(a *es.Agent, args []value.Value) value.Value {
	return view.setViewValue(a, args, es.BigUint64, "the byte offset of DataView.prototype.setBigUint64")
}

func (view dataViewPrototype) setFloat16(a *es.Agent, args []value.Value) value.Value {
	return view.setViewValue(a, args, es.Float16, "the byte offset of DataView.prototype.setFloat16")
}

func (view dataViewPrototype) setFloat32(a *es.Agent, args []value.Value) value.Value {
	return view.setViewValue(a, args, es.Float32, "the byte offset of DataView.prototype.setFloat32")
}

func (view dataViewPrototype) setFloat64(a *es.Agent, args []value.Value) value.Value {
	return view.setViewValue(a, args, es.Float64, "the byte offset of DataView.prototype.setFloat64")
}

func (view dataViewPrototype) setInt8(a *es.Agent, args []value.Value) value.Value {
	return view.setViewValue(a, args, es.Int8, "the byte offset of DataView.prototype.setInt8")
}

func (view dataViewPrototype) setInt16(a *es.Agent, args []value.Value) value.Value {
	return view.setViewValue(a, args, es.Int16, "the byte offset of DataView.prototype.setInt16")
}

func (view dataViewPrototype) setInt32(a *es.Agent, args []value.Value) value.Value {
	return view.setViewValue(a, args, es.Int32, "the byte offset of DataView.prototype.setInt32")
}

func (view dataViewPrototype) setUint8(a *es.Agent, args []value.Value) value.Value {
	return view.setViewValue(a, args, es.Uint8, "the byte offset of DataView.prototype.setUint8")
}

func (view dataViewPrototype) setUint16(a *es.Agent, args []value.Value) value.Value {
	return view.setViewValue(a, args, es.Uint16, "the byte offset of DataView.prototype.setUint16")
}

func (view dataViewPrototype) setUint32(a *es.Agent, args []value.Value) value.Value {
	return view.setViewValue(a, args, es.Uint32, "the byte offset of DataView.prototype.setUint32")
}
