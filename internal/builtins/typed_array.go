// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// TypedArray Objects (23.2).

// typedArrayIntrinsic is the this value of the functions of %TypedArray%, which construct what it is.
type typedArrayIntrinsic struct{ this value.Value }

func asTypedArrayIntrinsic(_ *es.Agent, v value.Value) (typedArrayIntrinsic, bool) {
	return typedArrayIntrinsic{v}, true
}

// typedArray is the TypedArray that a method of %TypedArray.prototype% is called on.
type typedArray struct{ *es.TypedArray }

func asTypedArray(a *es.Agent, v value.Value) (typedArray, bool) {
	ta, ok := es.AsTypedArray(a, v)
	return typedArray{ta}, ok
}

var typedArrayBuiltin = es.BuiltinClass{
	Name: "TypedArray",
	Constructor: &es.BuiltinConstructor[typedArrayIntrinsic]{
		Intrinsic: es.TypedArrayConstructor,
		This:      asTypedArrayIntrinsic,
		Construct: typedArrayIntrinsic.construct,
		Properties: []es.Property[typedArrayIntrinsic]{
			{Name: "from", Length: 1, Method: typedArrayIntrinsic.from},
			{Name: "of", Method: typedArrayIntrinsic.of},
			{Name: "prototype", Value: es.TypedArrayPrototype, Attrs: es.ConstantAttrs},
			{Symbol: value.SymbolSpecies, Getter: typedArrayIntrinsic.species},
		},
	},
	Prototype: &es.BuiltinObject[typedArray]{
		Intrinsic: es.TypedArrayPrototype,
		This:      asTypedArray,
		What:      "a TypedArray",
		Properties: []es.Property[typedArray]{
			{Name: "at", Length: 1, Method: typedArray.at},
			{Name: "buffer", Getter: typedArray.buffer},
			{Name: "byteLength", Getter: typedArray.byteLength},
			{Name: "byteOffset", Getter: typedArray.byteOffset},
			{Name: "constructor", Value: es.TypedArrayConstructor},
			{Name: "copyWithin", Length: 2, Method: typedArray.copyWithin},
			{Name: "entries", Method: typedArray.entries},
			{Name: "every", Length: 1, Method: typedArray.every},
			{Name: "fill", Length: 1, Method: typedArray.fill},
			{Name: "filter", Length: 1, Method: typedArray.filter},
			{Name: "find", Length: 1, Method: typedArray.find},
			{Name: "findIndex", Length: 1, Method: typedArray.findIndex},
			{Name: "findLast", Length: 1, Method: typedArray.findLast},
			{Name: "findLastIndex", Length: 1, Method: typedArray.findLastIndex},
			{Name: "forEach", Length: 1, Method: typedArray.forEach},
			{Name: "includes", Length: 1, Method: typedArray.includes},
			{Name: "indexOf", Length: 1, Method: typedArray.indexOf},
			{Name: "join", Length: 1, Method: typedArray.join},
			{Name: "keys", Method: typedArray.keys},
			{Name: "lastIndexOf", Length: 1, Method: typedArray.lastIndexOf},
			{Name: "length", Getter: typedArray.length},
			{Name: "map", Length: 1, Method: typedArray.mapElements},
			{Name: "reduce", Length: 1, Method: typedArray.reduce},
			{Name: "reduceRight", Length: 1, Method: typedArray.reduceRight},
			{Name: "reverse", Method: typedArray.reverse},
			{Name: "set", Length: 1, Method: typedArray.set},
			{Name: "slice", Length: 2, Method: typedArray.slice},
			{Name: "some", Length: 1, Method: typedArray.some},
			{Name: "sort", Length: 1, Method: typedArray.sort},
			{Name: "subarray", Length: 2, Method: typedArray.subarray},
			{Name: "toLocaleString", Method: typedArray.toLocaleString},
			{Name: "toReversed", Method: typedArray.toReversed},
			{Name: "toSorted", Length: 1, Method: typedArray.toSorted},
			{Name: "toString", Value: es.ArrayPrototypeToString},
			{Name: "values", Method: typedArray.values},
			{Name: "with", Length: 2, Method: typedArray.with},
			{Symbol: value.SymbolIterator, Value: es.SameAs("values")},
		},
		Also: &es.Methods[anyValue]{
			This:       asAnyValue,
			Properties: []es.Property[anyValue]{{Symbol: value.SymbolToStringTag, Getter: anyValue.typedArrayName}},
		},
	},
}

func (typedArrayIntrinsic) construct(a *es.Agent, _ []value.Value, _ *es.Object) value.Value {
	a.ThrowTypeError("%TypedArray% can be neither called nor constructed")
	return value.Undefined()
}

func (ctor typedArrayIntrinsic) from(a *es.Agent, args []value.Value) value.Value {
	source, mapper, thisArg := es.Argument(args, 0), es.Argument(args, 1), es.Argument(args, 2)
	newTarget := ctor.constructor(a, "%TypedArray%.from")
	if !mapper.IsUndefined() {
		callable(a, mapper, "the mapper of %TypedArray%.from")
	}
	elements := elementsOf(a, source, "the source of %TypedArray%.from")
	target := typedArrayCreateFromConstructor(a, newTarget, value.Number(elements.length))
	for k := 0; float64(k) < elements.length; k++ {
		a.Safepoint()
		v := elements.get(a, k)
		if !mapper.IsUndefined() {
			v = es.Call(a, mapper, thisArg, v, value.Number(float64(k)))
		}
		target.SetElement(a, k, v)
	}
	return target.Value()
}

// constructor throws TypeError when the this value of the function called name is no constructor.
func (ctor typedArrayIntrinsic) constructor(a *es.Agent, name string) *es.Object {
	obj := es.ObjectOf(ctor.this)
	if obj == nil || !obj.IsConstructor() {
		es.ThrowNotConstructor(a, "", "the this value of "+name, ctor.this)
	}
	return obj
}

// sourceElements are the values that a TypedArray is made from, which are a list or the elements of an array-like
// object.
type sourceElements struct {
	list      []value.Value
	arrayLike *es.Object // Nil when there is a list.
	length    float64
}

// elementsOf reads the whole list when source is iterable. A message names source by role.
func elementsOf(a *es.Agent, source value.Value, role string) sourceElements {
	if usingIterator := es.GetMethod(a, source, keyIterator, "", role, nil); !usingIterator.IsUndefined() {
		list := es.IteratorToList(a, es.GetIteratorFromMethod(a, source, usingIterator))
		return sourceElements{list: list, length: float64(len(list))}
	}
	arrayLike := es.ToObject(a, source, "")
	return sourceElements{arrayLike: arrayLike, length: es.LengthOfArrayLike(a, arrayLike)}
}

func (e *sourceElements) get(a *es.Agent, k int) value.Value {
	if e.arrayLike == nil {
		return e.list[k]
	}
	return e.arrayLike.Get(a, value.KeyFromNumber(float64(k)), e.arrayLike.Value())
}

func (ctor typedArrayIntrinsic) of(a *es.Agent, args []value.Value) value.Value {
	target := typedArrayCreateFromConstructor(a, ctor.constructor(a, "%TypedArray%.of"), value.Number(float64(len(args))))
	for k, v := range args {
		a.Safepoint()
		target.SetElement(a, k, v)
	}
	return target.Value()
}

func (ctor typedArrayIntrinsic) species(*es.Agent) value.Value { return ctor.this }

// Abstract Operations for TypedArray Objects (23.2.4).

// typedArrayCreateFromConstructor is TypedArrayCreateFromConstructor.
func typedArrayCreateFromConstructor(a *es.Agent, ctor *es.Object, args ...value.Value) typedArray {
	result := es.Construct(a, ctor, args, nil)
	ta, ok := es.AsTypedArray(a, result)
	if !ok {
		a.ThrowTypeError(es.NotA("the result of the constructor", result, "a TypedArray"))
	}
	length := typedArray{ta}.validate(a)
	if len(args) == 1 && args[0].IsNumber() && float64(length) < args[0].Float() {
		a.ThrowTypeError("the TypedArray from the constructor is too short")
	}
	return typedArray{ta}
}

// createSameType is TypedArrayCreateSameType.
func (ta typedArray) createSameType(a *es.Agent, length int) typedArray {
	t := ta.ElementType()
	proto := a.Realm().Intrinsic(typedArrayConstructors[t].proto)
	return typedArray{allocateTypedArray(a, proto, t, float64(length))}
}

// speciesCreate is TypedArraySpeciesCreate.
func (ta typedArray) speciesCreate(a *es.Agent, args ...value.Value) typedArray {
	defaultCtor := a.Realm().Intrinsic(typedArrayConstructors[ta.ElementType()].ctor)
	result := typedArrayCreateFromConstructor(a, es.SpeciesConstructor(a, &ta.Object, defaultCtor), args...)
	requireSameContent(a, result.ElementType(), ta.ElementType())
	return result
}

// requireSameContent throws TypeError when only one of the types has BigInts.
func requireSameContent(a *es.Agent, t, other es.ElementType) {
	if t.IsBigInt() != other.IsBigInt() {
		a.ThrowTypeError("a TypedArray of BigInts and one of Numbers cannot be mixed")
	}
}

// validate is ValidateTypedArrayBounds, and returns the length.
func (ta typedArray) validate(a *es.Agent) int {
	length, ok := ta.Length()
	if !ok {
		a.ThrowTypeError("the ArrayBuffer of the TypedArray is detached or too small for it")
	}
	return length
}
