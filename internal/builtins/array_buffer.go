// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// ArrayBuffer Objects (25.1).

var keyMaxByteLength = value.KeyFromGo("maxByteLength")

// arrayBufferConstructor is the ArrayBuffer constructor. Its methods are the functions of ArrayBuffer, with the this
// value that they need.
type arrayBufferConstructor struct{ this value.Value }

func asArrayBufferConstructor(_ *es.Agent, v value.Value) (arrayBufferConstructor, bool) {
	return arrayBufferConstructor{v}, true
}

// arrayBuffer is the ArrayBuffer that a method of ArrayBuffer.prototype is called on.
type arrayBuffer struct{ *es.ArrayBuffer }

func asArrayBuffer(c *es.Agent, v value.Value) (arrayBuffer, bool) {
	buf, ok := es.AsArrayBuffer(c, v)
	return arrayBuffer{buf}, ok
}

var arrayBufferBuiltin = es.BuiltinClass{
	Name: "ArrayBuffer",
	Constructor: &es.BuiltinConstructor[arrayBufferConstructor]{
		Intrinsic: es.ArrayBufferConstructor,
		Length:    1,
		This:      asArrayBufferConstructor,
		Construct: arrayBufferConstructor.construct,
		Properties: []es.Property[arrayBufferConstructor]{
			{Name: "isView", Length: 1, Method: arrayBufferConstructor.isView},
			{Name: "prototype", Value: es.ArrayBufferPrototype, Attrs: es.ConstantAttrs},
			{Symbol: value.SymbolSpecies, Getter: arrayBufferConstructor.species},
		},
	},
	Prototype: &es.BuiltinObject[arrayBuffer]{
		Intrinsic: es.ArrayBufferPrototype,
		This:      asArrayBuffer,
		What:      "an ArrayBuffer",
		Properties: []es.Property[arrayBuffer]{
			{Name: "byteLength", Getter: arrayBuffer.byteLength},
			{Name: "constructor", Value: es.ArrayBufferConstructor},
			{Name: "detached", Getter: arrayBuffer.detached},
			{Name: "maxByteLength", Getter: arrayBuffer.maxByteLength},
			{Name: "resizable", Getter: arrayBuffer.resizable},
			{Name: "resize", Length: 1, Method: arrayBuffer.resize},
			{Name: "slice", Length: 2, Method: arrayBuffer.slice},
			{Name: "transfer", Method: arrayBuffer.transfer},
			{Name: "transferToFixedLength", Method: arrayBuffer.transferToFixedLength},
			{Symbol: value.SymbolToStringTag, Value: "ArrayBuffer", Attrs: es.ConfigurableOnly},
		},
	},
}

func (arrayBufferConstructor) construct(c *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget == nil {
		c.ThrowTypeError(es.QuoteName("ArrayBuffer") + " cannot be called without new")
	}
	byteLength := es.ToIndex(c, es.Argument(args, 0), "the length of the ArrayBuffer")
	maxByteLength := maxByteLengthOption(c, es.Argument(args, 1))
	return es.AllocateArrayBuffer(c, newTarget, byteLength, maxByteLength).Value()
}

// maxByteLengthOption is GetArrayBufferMaxByteLengthOption.
func maxByteLengthOption(c *es.Agent, options value.Value) float64 {
	obj := es.ObjectOf(options)
	if obj == nil {
		return es.FixedLength
	}
	maxByteLength := obj.Get(c, keyMaxByteLength, options)
	if maxByteLength.IsUndefined() {
		return es.FixedLength
	}
	return es.ToIndex(c, maxByteLength, "the maxByteLength option")
}

func (arrayBufferConstructor) isView(_ *es.Agent, args []value.Value) value.Value {
	return value.Bool(es.HasViewedArrayBuffer(es.Argument(args, 0)))
}

func (ctor arrayBufferConstructor) species(*es.Agent) value.Value { return ctor.this }

func (buf arrayBuffer) byteLength(*es.Agent) value.Value {
	return value.Number(float64(len(buf.Bytes())))
}

func (buf arrayBuffer) detached(*es.Agent) value.Value { return value.Bool(buf.IsDetached()) }

func (buf arrayBuffer) maxByteLength(c *es.Agent) value.Value {
	if buf.IsDetached() || buf.IsFixedLength() {
		return buf.byteLength(c)
	}
	return value.Number(buf.MaxByteLength())
}

func (buf arrayBuffer) resizable(*es.Agent) value.Value { return value.Bool(!buf.IsFixedLength()) }

// requireAttached throws TypeError for a detached buffer.
func requireAttached(c *es.Agent, buf *es.ArrayBuffer) {
	if buf.IsDetached() {
		c.ThrowTypeError("the ArrayBuffer is detached")
	}
}

func (buf arrayBuffer) resize(c *es.Agent, args []value.Value) value.Value {
	if buf.IsFixedLength() {
		c.ThrowTypeError("the ArrayBuffer is not resizable")
	}
	byteLength := es.ToIndex(c, es.Argument(args, 0), "the new length")
	requireAttached(c, buf.ArrayBuffer)
	if byteLength > buf.MaxByteLength() {
		c.ThrowRangeError("the new length is greater than the maximum length of the ArrayBuffer")
	}
	buf.Resize(c, byteLength)
	return value.Undefined()
}

func (buf arrayBuffer) slice(c *es.Agent, args []value.Value) value.Value {
	requireAttached(c, buf.ArrayBuffer)
	length := float64(len(buf.Bytes()))
	first := es.ToClampedIndex(c, es.Argument(args, 0), length)
	count := max(toClampedEnd(c, es.Argument(args, 1), length)-first, 0)
	ctor := es.SpeciesConstructor(c, &buf.Object, c.Realm().Intrinsic(es.ArrayBufferConstructor))
	result := es.Construct(c, ctor, []value.Value{value.Number(count)}, nil)
	target, ok := es.AsArrayBuffer(c, result)
	if !ok {
		c.ThrowTypeError(es.NotA("the result of the species constructor", result, "an ArrayBuffer"))
	}
	requireAttached(c, target)
	if target == buf.ArrayBuffer {
		c.ThrowTypeError("the species constructor returned the ArrayBuffer to slice")
	}
	if float64(len(target.Bytes())) < count {
		c.ThrowTypeError("the ArrayBuffer from the species constructor is too short")
	}
	requireAttached(c, buf.ArrayBuffer) // The calls of the program may have detached or resized it.
	if source := buf.Bytes(); first < float64(len(source)) {
		copy(target.Bytes()[:int(count)], source[int(first):])
	}
	return result
}

func (buf arrayBuffer) transfer(c *es.Agent, args []value.Value) value.Value {
	return buf.copyAndDetach(c, args, buf.MaxByteLength())
}

func (buf arrayBuffer) transferToFixedLength(c *es.Agent, args []value.Value) value.Value {
	return buf.copyAndDetach(c, args, es.FixedLength)
}

func (buf arrayBuffer) copyAndDetach(c *es.Agent, args []value.Value, maxByteLength float64) value.Value {
	byteLength := float64(len(buf.Bytes()))
	if newLength := es.Argument(args, 0); !newLength.IsUndefined() {
		byteLength = es.ToIndex(c, newLength, "the new length")
	}
	requireAttached(c, buf.ArrayBuffer)
	return buf.CopyAndDetach(c, byteLength, maxByteLength).Value()
}
