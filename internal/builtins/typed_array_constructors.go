// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// The TypedArray Constructors (23.2.5).

// typedArrayConstructor is the constructor of the TypedArrays of an element type.
type typedArrayConstructor struct{ elementType es.ElementType }

// typedArrayConstructors names the constructors in the order of their element types.
var typedArrayConstructors = [es.ElementTypeCount]struct {
	name        string
	ctor, proto es.Intrinsic
}{
	es.Int8:         {"Int8Array", es.Int8ArrayConstructor, es.Int8ArrayPrototype},
	es.Uint8:        {"Uint8Array", es.Uint8ArrayConstructor, es.Uint8ArrayPrototype},
	es.Uint8Clamped: {"Uint8ClampedArray", es.Uint8ClampedArrayConstructor, es.Uint8ClampedArrayPrototype},
	es.Int16:        {"Int16Array", es.Int16ArrayConstructor, es.Int16ArrayPrototype},
	es.Uint16:       {"Uint16Array", es.Uint16ArrayConstructor, es.Uint16ArrayPrototype},
	es.Int32:        {"Int32Array", es.Int32ArrayConstructor, es.Int32ArrayPrototype},
	es.Uint32:       {"Uint32Array", es.Uint32ArrayConstructor, es.Uint32ArrayPrototype},
	es.BigInt64:     {"BigInt64Array", es.BigInt64ArrayConstructor, es.BigInt64ArrayPrototype},
	es.BigUint64:    {"BigUint64Array", es.BigUint64ArrayConstructor, es.BigUint64ArrayPrototype},
	es.Float16:      {"Float16Array", es.Float16ArrayConstructor, es.Float16ArrayPrototype},
	es.Float32:      {"Float32Array", es.Float32ArrayConstructor, es.Float32ArrayPrototype},
	es.Float64:      {"Float64Array", es.Float64ArrayConstructor, es.Float64ArrayPrototype},
}

type argumentRoles struct{ firstArgument, byteOffset, length string }

// Avoids joining a role at each construction.
var typedArrayRoles = func() [es.ElementTypeCount]argumentRoles {
	var roles [es.ElementTypeCount]argumentRoles
	for t, c := range typedArrayConstructors {
		roles[t] = argumentRoles{
			firstArgument: "the first argument of " + c.name,
			byteOffset:    "the byte offset of " + c.name,
			length:        "the length of " + c.name,
		}
	}
	return roles
}()

var int8ArrayBuiltin = es.BuiltinClass{
	Name: "Int8Array",
	Constructor: &es.BuiltinConstructor[typedArrayConstructor]{
		Intrinsic: es.Int8ArrayConstructor,
		Proto:     es.TypedArrayConstructor,
		Length:    3,
		Self:      typedArrayConstructor{es.Int8},
		Construct: typedArrayConstructor.construct,
		Properties: []es.Property[typedArrayConstructor]{
			{Name: "BYTES_PER_ELEMENT", Value: 1.0, Attrs: es.ConstantAttrs},
			{Name: "prototype", Value: es.Int8ArrayPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[struct{}]{
		Intrinsic: es.Int8ArrayPrototype,
		Proto:     es.TypedArrayPrototype,
		Properties: []es.Property[struct{}]{
			{Name: "BYTES_PER_ELEMENT", Value: 1.0, Attrs: es.ConstantAttrs},
			{Name: "constructor", Value: es.Int8ArrayConstructor},
		},
	},
}

var uint8ArrayBuiltin = es.BuiltinClass{
	Name: "Uint8Array",
	Constructor: &es.BuiltinConstructor[typedArrayConstructor]{
		Intrinsic: es.Uint8ArrayConstructor,
		Proto:     es.TypedArrayConstructor,
		Length:    3,
		Self:      typedArrayConstructor{es.Uint8},
		Construct: typedArrayConstructor.construct,
		Properties: []es.Property[typedArrayConstructor]{
			{Name: "BYTES_PER_ELEMENT", Value: 1.0, Attrs: es.ConstantAttrs},
			{Name: "fromBase64", Length: 1, Method: typedArrayConstructor.fromBase64},
			{Name: "fromHex", Length: 1, Method: typedArrayConstructor.fromHex},
			{Name: "prototype", Value: es.Uint8ArrayPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[struct{}]{
		Intrinsic: es.Uint8ArrayPrototype,
		Proto:     es.TypedArrayPrototype,
		Properties: []es.Property[struct{}]{
			{Name: "BYTES_PER_ELEMENT", Value: 1.0, Attrs: es.ConstantAttrs},
			{Name: "constructor", Value: es.Uint8ArrayConstructor},
		},
		Also: &uint8ArrayMethods,
	},
}

var uint8ClampedArrayBuiltin = es.BuiltinClass{
	Name: "Uint8ClampedArray",
	Constructor: &es.BuiltinConstructor[typedArrayConstructor]{
		Intrinsic: es.Uint8ClampedArrayConstructor,
		Proto:     es.TypedArrayConstructor,
		Length:    3,
		Self:      typedArrayConstructor{es.Uint8Clamped},
		Construct: typedArrayConstructor.construct,
		Properties: []es.Property[typedArrayConstructor]{
			{Name: "BYTES_PER_ELEMENT", Value: 1.0, Attrs: es.ConstantAttrs},
			{Name: "prototype", Value: es.Uint8ClampedArrayPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[struct{}]{
		Intrinsic: es.Uint8ClampedArrayPrototype,
		Proto:     es.TypedArrayPrototype,
		Properties: []es.Property[struct{}]{
			{Name: "BYTES_PER_ELEMENT", Value: 1.0, Attrs: es.ConstantAttrs},
			{Name: "constructor", Value: es.Uint8ClampedArrayConstructor},
		},
	},
}

var int16ArrayBuiltin = es.BuiltinClass{
	Name: "Int16Array",
	Constructor: &es.BuiltinConstructor[typedArrayConstructor]{
		Intrinsic: es.Int16ArrayConstructor,
		Proto:     es.TypedArrayConstructor,
		Length:    3,
		Self:      typedArrayConstructor{es.Int16},
		Construct: typedArrayConstructor.construct,
		Properties: []es.Property[typedArrayConstructor]{
			{Name: "BYTES_PER_ELEMENT", Value: 2.0, Attrs: es.ConstantAttrs},
			{Name: "prototype", Value: es.Int16ArrayPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[struct{}]{
		Intrinsic: es.Int16ArrayPrototype,
		Proto:     es.TypedArrayPrototype,
		Properties: []es.Property[struct{}]{
			{Name: "BYTES_PER_ELEMENT", Value: 2.0, Attrs: es.ConstantAttrs},
			{Name: "constructor", Value: es.Int16ArrayConstructor},
		},
	},
}

var uint16ArrayBuiltin = es.BuiltinClass{
	Name: "Uint16Array",
	Constructor: &es.BuiltinConstructor[typedArrayConstructor]{
		Intrinsic: es.Uint16ArrayConstructor,
		Proto:     es.TypedArrayConstructor,
		Length:    3,
		Self:      typedArrayConstructor{es.Uint16},
		Construct: typedArrayConstructor.construct,
		Properties: []es.Property[typedArrayConstructor]{
			{Name: "BYTES_PER_ELEMENT", Value: 2.0, Attrs: es.ConstantAttrs},
			{Name: "prototype", Value: es.Uint16ArrayPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[struct{}]{
		Intrinsic: es.Uint16ArrayPrototype,
		Proto:     es.TypedArrayPrototype,
		Properties: []es.Property[struct{}]{
			{Name: "BYTES_PER_ELEMENT", Value: 2.0, Attrs: es.ConstantAttrs},
			{Name: "constructor", Value: es.Uint16ArrayConstructor},
		},
	},
}

var int32ArrayBuiltin = es.BuiltinClass{
	Name: "Int32Array",
	Constructor: &es.BuiltinConstructor[typedArrayConstructor]{
		Intrinsic: es.Int32ArrayConstructor,
		Proto:     es.TypedArrayConstructor,
		Length:    3,
		Self:      typedArrayConstructor{es.Int32},
		Construct: typedArrayConstructor.construct,
		Properties: []es.Property[typedArrayConstructor]{
			{Name: "BYTES_PER_ELEMENT", Value: 4.0, Attrs: es.ConstantAttrs},
			{Name: "prototype", Value: es.Int32ArrayPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[struct{}]{
		Intrinsic: es.Int32ArrayPrototype,
		Proto:     es.TypedArrayPrototype,
		Properties: []es.Property[struct{}]{
			{Name: "BYTES_PER_ELEMENT", Value: 4.0, Attrs: es.ConstantAttrs},
			{Name: "constructor", Value: es.Int32ArrayConstructor},
		},
	},
}

var uint32ArrayBuiltin = es.BuiltinClass{
	Name: "Uint32Array",
	Constructor: &es.BuiltinConstructor[typedArrayConstructor]{
		Intrinsic: es.Uint32ArrayConstructor,
		Proto:     es.TypedArrayConstructor,
		Length:    3,
		Self:      typedArrayConstructor{es.Uint32},
		Construct: typedArrayConstructor.construct,
		Properties: []es.Property[typedArrayConstructor]{
			{Name: "BYTES_PER_ELEMENT", Value: 4.0, Attrs: es.ConstantAttrs},
			{Name: "prototype", Value: es.Uint32ArrayPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[struct{}]{
		Intrinsic: es.Uint32ArrayPrototype,
		Proto:     es.TypedArrayPrototype,
		Properties: []es.Property[struct{}]{
			{Name: "BYTES_PER_ELEMENT", Value: 4.0, Attrs: es.ConstantAttrs},
			{Name: "constructor", Value: es.Uint32ArrayConstructor},
		},
	},
}

var bigInt64ArrayBuiltin = es.BuiltinClass{
	Name: "BigInt64Array",
	Constructor: &es.BuiltinConstructor[typedArrayConstructor]{
		Intrinsic: es.BigInt64ArrayConstructor,
		Proto:     es.TypedArrayConstructor,
		Length:    3,
		Self:      typedArrayConstructor{es.BigInt64},
		Construct: typedArrayConstructor.construct,
		Properties: []es.Property[typedArrayConstructor]{
			{Name: "BYTES_PER_ELEMENT", Value: 8.0, Attrs: es.ConstantAttrs},
			{Name: "prototype", Value: es.BigInt64ArrayPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[struct{}]{
		Intrinsic: es.BigInt64ArrayPrototype,
		Proto:     es.TypedArrayPrototype,
		Properties: []es.Property[struct{}]{
			{Name: "BYTES_PER_ELEMENT", Value: 8.0, Attrs: es.ConstantAttrs},
			{Name: "constructor", Value: es.BigInt64ArrayConstructor},
		},
	},
}

var bigUint64ArrayBuiltin = es.BuiltinClass{
	Name: "BigUint64Array",
	Constructor: &es.BuiltinConstructor[typedArrayConstructor]{
		Intrinsic: es.BigUint64ArrayConstructor,
		Proto:     es.TypedArrayConstructor,
		Length:    3,
		Self:      typedArrayConstructor{es.BigUint64},
		Construct: typedArrayConstructor.construct,
		Properties: []es.Property[typedArrayConstructor]{
			{Name: "BYTES_PER_ELEMENT", Value: 8.0, Attrs: es.ConstantAttrs},
			{Name: "prototype", Value: es.BigUint64ArrayPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[struct{}]{
		Intrinsic: es.BigUint64ArrayPrototype,
		Proto:     es.TypedArrayPrototype,
		Properties: []es.Property[struct{}]{
			{Name: "BYTES_PER_ELEMENT", Value: 8.0, Attrs: es.ConstantAttrs},
			{Name: "constructor", Value: es.BigUint64ArrayConstructor},
		},
	},
}

var float16ArrayBuiltin = es.BuiltinClass{
	Name: "Float16Array",
	Constructor: &es.BuiltinConstructor[typedArrayConstructor]{
		Intrinsic: es.Float16ArrayConstructor,
		Proto:     es.TypedArrayConstructor,
		Length:    3,
		Self:      typedArrayConstructor{es.Float16},
		Construct: typedArrayConstructor.construct,
		Properties: []es.Property[typedArrayConstructor]{
			{Name: "BYTES_PER_ELEMENT", Value: 2.0, Attrs: es.ConstantAttrs},
			{Name: "prototype", Value: es.Float16ArrayPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[struct{}]{
		Intrinsic: es.Float16ArrayPrototype,
		Proto:     es.TypedArrayPrototype,
		Properties: []es.Property[struct{}]{
			{Name: "BYTES_PER_ELEMENT", Value: 2.0, Attrs: es.ConstantAttrs},
			{Name: "constructor", Value: es.Float16ArrayConstructor},
		},
	},
}

var float32ArrayBuiltin = es.BuiltinClass{
	Name: "Float32Array",
	Constructor: &es.BuiltinConstructor[typedArrayConstructor]{
		Intrinsic: es.Float32ArrayConstructor,
		Proto:     es.TypedArrayConstructor,
		Length:    3,
		Self:      typedArrayConstructor{es.Float32},
		Construct: typedArrayConstructor.construct,
		Properties: []es.Property[typedArrayConstructor]{
			{Name: "BYTES_PER_ELEMENT", Value: 4.0, Attrs: es.ConstantAttrs},
			{Name: "prototype", Value: es.Float32ArrayPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[struct{}]{
		Intrinsic: es.Float32ArrayPrototype,
		Proto:     es.TypedArrayPrototype,
		Properties: []es.Property[struct{}]{
			{Name: "BYTES_PER_ELEMENT", Value: 4.0, Attrs: es.ConstantAttrs},
			{Name: "constructor", Value: es.Float32ArrayConstructor},
		},
	},
}

var float64ArrayBuiltin = es.BuiltinClass{
	Name: "Float64Array",
	Constructor: &es.BuiltinConstructor[typedArrayConstructor]{
		Intrinsic: es.Float64ArrayConstructor,
		Proto:     es.TypedArrayConstructor,
		Length:    3,
		Self:      typedArrayConstructor{es.Float64},
		Construct: typedArrayConstructor.construct,
		Properties: []es.Property[typedArrayConstructor]{
			{Name: "BYTES_PER_ELEMENT", Value: 8.0, Attrs: es.ConstantAttrs},
			{Name: "prototype", Value: es.Float64ArrayPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[struct{}]{
		Intrinsic: es.Float64ArrayPrototype,
		Proto:     es.TypedArrayPrototype,
		Properties: []es.Property[struct{}]{
			{Name: "BYTES_PER_ELEMENT", Value: 8.0, Attrs: es.ConstantAttrs},
			{Name: "constructor", Value: es.Float64ArrayConstructor},
		},
	},
}

func (ctor typedArrayConstructor) construct(a *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	t := ctor.elementType
	if newTarget == nil {
		es.ThrowConstructorCall(a, typedArrayConstructors[t].name)
	}
	first := es.Argument(args, 0)
	if !first.IsObject() {
		length := es.ToIndex(a, first, typedArrayRoles[t].firstArgument)
		return allocateTypedArray(a, ctor.prototype(a, newTarget), t, length).Value()
	}
	proto := ctor.prototype(a, newTarget)
	if source, ok := es.AsTypedArray(a, first); ok {
		return typedArrayFromTypedArray(a, proto, t, typedArray{source}).Value()
	}
	if buffer, ok := es.AsArrayBuffer(a, first); ok {
		return typedArrayFromArrayBuffer(a, proto, t, buffer, es.Argument(args, 1), es.Argument(args, 2)).Value()
	}
	elements := elementsOf(a, first, typedArrayRoles[t].firstArgument)
	ta := allocateTypedArray(a, proto, t, elements.length)
	for k := 0; float64(k) < elements.length; k++ {
		a.Safepoint()
		ta.SetElement(a, k, elements.get(a, k))
	}
	return ta.Value()
}

func (ctor typedArrayConstructor) prototype(a *es.Agent, newTarget *es.Object) *es.Object {
	return es.GetPrototypeFromConstructor(a, newTarget, typedArrayConstructors[ctor.elementType].proto)
}

// allocateTypedArray is AllocateTypedArray with a length and a prototype.
func allocateTypedArray(a *es.Agent, proto *es.Object, t es.ElementType, length float64) *es.TypedArray {
	block := es.CreateByteDataBlock(a, length*float64(t.Size()))
	return es.NewTypedArray(a, proto, t, es.NewArrayBuffer(a, block), 0, int(length))
}

// typedArrayFromTypedArray is InitializeTypedArrayFromTypedArray.
func typedArrayFromTypedArray(a *es.Agent, proto *es.Object, t es.ElementType, source typedArray) *es.TypedArray {
	ta := allocateTypedArray(a, proto, t, float64(source.validate(a)))
	requireSameContent(a, t, source.ElementType())
	from, _ := source.Elements()
	to, _ := ta.Elements()
	copyElements(a, t, to, source.ElementType(), from)
	return ta
}

// copyElements stores the elements of type sourceType in source as elements of type t in target. The two may overlap
// only when their types are the same. The types are both of BigInts or both of Numbers.
func copyElements(a *es.Agent, t es.ElementType, target []byte, sourceType es.ElementType, source []byte) {
	if t == sourceType || t.IsBigInt() {
		copy(target, source) // Avoids a BigInt for each element, as both types of BigInts keep the same bits.
		return
	}
	size, sourceSize := t.Size(), sourceType.Size()
	for len(source) > 0 {
		a.Safepoint()
		t.Set(target, sourceType.Get(source))
		target, source = target[size:], source[sourceSize:]
	}
}

// typedArrayFromArrayBuffer is InitializeTypedArrayFromArrayBuffer.
func typedArrayFromArrayBuffer(a *es.Agent, proto *es.Object, t es.ElementType, buffer *es.ArrayBuffer,
	byteOffset, length value.Value,
) *es.TypedArray {
	size := float64(t.Size())
	offset := es.ToIndex(a, byteOffset, typedArrayRoles[t].byteOffset)
	requireAligned(a, t, offset, typedArrayRoles[t].byteOffset)
	newLength := float64(es.AutoLength)
	if !length.IsUndefined() {
		newLength = es.ToIndex(a, length, typedArrayRoles[t].length)
	}
	requireAttached(a, buffer)
	bufferByteLength := float64(len(buffer.Bytes()))
	if length.IsUndefined() && buffer.IsFixedLength() {
		requireAligned(a, t, bufferByteLength, "the length of the ArrayBuffer")
		newLength = max((bufferByteLength-offset)/size, 0)
	}
	if offset > bufferByteLength || newLength >= 0 && offset+newLength*size > bufferByteLength {
		a.ThrowRangeError("the TypedArray is out of the bounds of the ArrayBuffer")
	}
	return es.NewTypedArray(a, proto, t, buffer, int(offset), int(newLength))
}

// requireAligned throws RangeError when n, which a message calls by its role, is no multiple of the size of t.
func requireAligned(a *es.Agent, t es.ElementType, n float64, role string) {
	if t.Size() > 1 && int(n)%t.Size() != 0 {
		a.ThrowRangeError(role + " must be a multiple of the size of an element")
	}
}
