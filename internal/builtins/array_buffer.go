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

// arrayBufferPrototype is the ArrayBuffer that a method of ArrayBuffer.prototype is called on.
type arrayBufferPrototype struct{ *es.ArrayBuffer }

func asArrayBufferPrototype(a *es.Agent, v value.Value) (arrayBufferPrototype, bool) {
	buf, ok := es.AsArrayBuffer(a, v)
	return arrayBufferPrototype{buf}, ok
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
	Prototype: &es.BuiltinObject[arrayBufferPrototype]{
		Intrinsic: es.ArrayBufferPrototype,
		This:      asArrayBufferPrototype,
		What:      "an ArrayBuffer",
		Properties: []es.Property[arrayBufferPrototype]{
			{Name: "byteLength", Getter: arrayBufferPrototype.byteLength},
			{Name: "constructor", Value: es.ArrayBufferConstructor},
			{Name: "detached", Getter: arrayBufferPrototype.detached},
			{Name: "maxByteLength", Getter: arrayBufferPrototype.maxByteLength},
			{Name: "resizable", Getter: arrayBufferPrototype.resizable},
			{Name: "resize", Length: 1, Method: arrayBufferPrototype.resize},
			{Name: "slice", Length: 2, Method: arrayBufferPrototype.slice},
			{Name: "transfer", Method: arrayBufferPrototype.transfer},
			{Name: "transferToFixedLength", Method: arrayBufferPrototype.transferToFixedLength},
			{Symbol: value.SymbolToStringTag, Value: "ArrayBuffer", Attrs: es.ConfigurableAttrs},
		},
	},
}

func (arrayBufferConstructor) construct(a *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget == nil {
		es.ThrowConstructorCall(a, "ArrayBuffer")
	}
	byteLength := es.ToIndex(a, es.Argument(args, 0), "the length of ArrayBuffer")
	maxByteLength := getArrayBufferMaxByteLengthOption(a, es.Argument(args, 1))
	return es.AllocateArrayBuffer(a, newTarget, byteLength, maxByteLength).Value()
}

func getArrayBufferMaxByteLengthOption(a *es.Agent, options value.Value) float64 {
	obj := es.ObjectOf(options)
	if obj == nil {
		return es.FixedLength
	}
	maxByteLength := obj.Get(a, keyMaxByteLength, options)
	if maxByteLength.IsUndefined() {
		return es.FixedLength
	}
	return es.ToIndex(a, maxByteLength, "the maxByteLength option of ArrayBuffer")
}

func (arrayBufferConstructor) isView(_ *es.Agent, args []value.Value) value.Value {
	return value.Bool(es.HasViewedArrayBuffer(es.Argument(args, 0)))
}

func (ctor arrayBufferConstructor) species(*es.Agent) value.Value { return ctor.this }

func (buf arrayBufferPrototype) byteLength(*es.Agent) value.Value {
	return value.Number(float64(len(buf.Bytes())))
}

func (buf arrayBufferPrototype) detached(*es.Agent) value.Value {
	return value.Bool(buf.IsDetachedBuffer())
}

func (buf arrayBufferPrototype) maxByteLength(a *es.Agent) value.Value {
	if buf.IsDetachedBuffer() || buf.IsFixedLengthArrayBuffer() {
		return buf.byteLength(a)
	}
	return value.Number(buf.MaxByteLength())
}

func (buf arrayBufferPrototype) resizable(*es.Agent) value.Value {
	return value.Bool(!buf.IsFixedLengthArrayBuffer())
}

// requireAttached throws TypeError for a detached buffer.
func requireAttached(a *es.Agent, buf *es.ArrayBuffer) {
	if buf.IsDetachedBuffer() {
		a.ThrowTypeError("the ArrayBuffer is detached")
	}
}

func (buf arrayBufferPrototype) resize(a *es.Agent, args []value.Value) value.Value {
	if buf.IsFixedLengthArrayBuffer() {
		a.ThrowTypeError("the ArrayBuffer is not resizable")
	}
	byteLength := es.ToIndex(a, es.Argument(args, 0), "the new length of ArrayBuffer.prototype.resize")
	requireAttached(a, buf.ArrayBuffer)
	if byteLength > buf.MaxByteLength() {
		a.ThrowRangeError(
			"the new length of ArrayBuffer.prototype.resize is greater than the maximum length of the ArrayBuffer")
	}
	buf.Resize(a, byteLength)
	return value.Undefined()
}

func (buf arrayBufferPrototype) slice(a *es.Agent, args []value.Value) value.Value {
	requireAttached(a, buf.ArrayBuffer)
	length := float64(len(buf.Bytes()))
	first := es.ToClampedIndex(a, es.Argument(args, 0), length)
	count := max(toClampedEnd(a, es.Argument(args, 1), length)-first, 0)
	ctor := es.SpeciesConstructor(a, &buf.Object, a.Realm().Intrinsic(es.ArrayBufferConstructor))
	result := es.Construct(a, ctor, []value.Value{value.Number(count)}, nil)
	target, ok := es.AsArrayBuffer(a, result)
	if !ok {
		a.ThrowTypeError(es.NotA("the result of the species constructor", result, "an ArrayBuffer"))
	}
	requireAttached(a, target)
	if target == buf.ArrayBuffer {
		a.ThrowTypeError("the species constructor returned the ArrayBuffer to slice")
	}
	if float64(len(target.Bytes())) < count {
		a.ThrowTypeError("the ArrayBuffer from the species constructor is too short")
	}
	requireAttached(a, buf.ArrayBuffer) // The calls of the program may have detached or resized it.
	if source := buf.Bytes(); first < float64(len(source)) {
		copy(target.Bytes()[:int(count)], source[int(first):])
	}
	return result
}

func (buf arrayBufferPrototype) transfer(a *es.Agent, args []value.Value) value.Value {
	return buf.arrayBufferCopyAndDetach(a, args, buf.MaxByteLength(), "the new length of ArrayBuffer.prototype.transfer")
}

func (buf arrayBufferPrototype) transferToFixedLength(a *es.Agent, args []value.Value) value.Value {
	return buf.arrayBufferCopyAndDetach(a, args, es.FixedLength,
		"the new length of ArrayBuffer.prototype.transferToFixedLength")
}

func (buf arrayBufferPrototype) arrayBufferCopyAndDetach(
	a *es.Agent, args []value.Value, maxByteLength float64, role string,
) value.Value {
	byteLength := float64(len(buf.Bytes()))
	if newLength := es.Argument(args, 0); !newLength.IsUndefined() {
		byteLength = es.ToIndex(a, newLength, role)
	}
	requireAttached(a, buf.ArrayBuffer)
	return buf.ArrayBufferCopyAndDetach(a, byteLength, maxByteLength).Value()
}
