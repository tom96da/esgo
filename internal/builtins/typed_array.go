// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// TypedArray Objects (23.2).

// intrinsicTypedArrayConstructor is the this value of the functions of %TypedArray%, which construct what it is.
type intrinsicTypedArrayConstructor struct{ this value.Value }

func asIntrinsicTypedArrayConstructor(_ *es.Agent, v value.Value) (intrinsicTypedArrayConstructor, bool) {
	return intrinsicTypedArrayConstructor{v}, true
}

// typedArrayPrototype is the TypedArray that a method of %TypedArray.prototype% is called on.
type typedArrayPrototype struct{ *es.TypedArray }

func asTypedArrayPrototype(a *es.Agent, v value.Value) (typedArrayPrototype, bool) {
	ta, ok := es.AsTypedArray(a, v)
	return typedArrayPrototype{ta}, ok
}

var typedArrayBuiltin = es.BuiltinClass{
	Name: "TypedArray",
	Constructor: &es.BuiltinConstructor[intrinsicTypedArrayConstructor]{
		Intrinsic: es.TypedArrayConstructor,
		This:      asIntrinsicTypedArrayConstructor,
		Construct: intrinsicTypedArrayConstructor.construct,
		Properties: []es.Property[intrinsicTypedArrayConstructor]{
			{Name: "from", Length: 1, Method: intrinsicTypedArrayConstructor.from},
			{Name: "of", Method: intrinsicTypedArrayConstructor.of},
			{Name: "prototype", Value: es.TypedArrayPrototype, Attrs: es.ConstantAttrs},
			{Symbol: value.SymbolSpecies, Getter: intrinsicTypedArrayConstructor.species},
		},
	},
	Prototype: &es.BuiltinObject[typedArrayPrototype]{
		Name:      "%TypedArray%.prototype",
		Intrinsic: es.TypedArrayPrototype,
		This:      asTypedArrayPrototype,
		What:      "a TypedArray",
		Properties: []es.Property[typedArrayPrototype]{
			{Name: "at", Length: 1, Method: typedArrayPrototype.at},
			{Name: "buffer", Getter: typedArrayPrototype.buffer},
			{Name: "byteLength", Getter: typedArrayPrototype.byteLength},
			{Name: "byteOffset", Getter: typedArrayPrototype.byteOffset},
			{Name: "constructor", Value: es.TypedArrayConstructor},
			{Name: "copyWithin", Length: 2, Method: typedArrayPrototype.copyWithin},
			{Name: "entries", Method: typedArrayPrototype.entries},
			{Name: "every", Length: 1, Method: typedArrayPrototype.every},
			{Name: "fill", Length: 1, Method: typedArrayPrototype.fill},
			{Name: "filter", Length: 1, Method: typedArrayPrototype.filter},
			{Name: "find", Length: 1, Method: typedArrayPrototype.find},
			{Name: "findIndex", Length: 1, Method: typedArrayPrototype.findIndex},
			{Name: "findLast", Length: 1, Method: typedArrayPrototype.findLast},
			{Name: "findLastIndex", Length: 1, Method: typedArrayPrototype.findLastIndex},
			{Name: "forEach", Length: 1, Method: typedArrayPrototype.forEach},
			{Name: "includes", Length: 1, Method: typedArrayPrototype.includes},
			{Name: "indexOf", Length: 1, Method: typedArrayPrototype.indexOf},
			{Name: "join", Length: 1, Method: typedArrayPrototype.join},
			{Name: "keys", Method: typedArrayPrototype.keys},
			{Name: "lastIndexOf", Length: 1, Method: typedArrayPrototype.lastIndexOf},
			{Name: "length", Getter: typedArrayPrototype.length},
			{Name: "map", Length: 1, Method: typedArrayPrototype.mapElements},
			{Name: "reduce", Length: 1, Method: typedArrayPrototype.reduce},
			{Name: "reduceRight", Length: 1, Method: typedArrayPrototype.reduceRight},
			{Name: "reverse", Method: typedArrayPrototype.reverse},
			{Name: "set", Length: 1, Method: typedArrayPrototype.set},
			{Name: "slice", Length: 2, Method: typedArrayPrototype.slice},
			{Name: "some", Length: 1, Method: typedArrayPrototype.some},
			{Name: "sort", Length: 1, Method: typedArrayPrototype.sort},
			{Name: "subarray", Length: 2, Method: typedArrayPrototype.subarray},
			{Name: "toLocaleString", Method: typedArrayPrototype.toLocaleString},
			{Name: "toReversed", Method: typedArrayPrototype.toReversed},
			{Name: "toSorted", Length: 1, Method: typedArrayPrototype.toSorted},
			{Name: "toString", Value: es.ArrayPrototypeToString},
			{Name: "values", Method: typedArrayPrototype.values},
			{Name: "with", Length: 2, Method: typedArrayPrototype.with},
			{Symbol: value.SymbolIterator, Value: es.SameAs("values")},
		},
		Also: &es.Methods[anyValue]{
			This:       asAnyValue,
			Properties: []es.Property[anyValue]{{Symbol: value.SymbolToStringTag, Getter: anyValue.typedArrayName}},
		},
	},
}

func (intrinsicTypedArrayConstructor) construct(a *es.Agent, _ []value.Value, _ *es.Object) value.Value {
	a.ThrowTypeError("%TypedArray% can be neither called nor constructed")
	return value.Undefined()
}

func (ctor intrinsicTypedArrayConstructor) from(a *es.Agent, args []value.Value) value.Value {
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
func (ctor intrinsicTypedArrayConstructor) constructor(a *es.Agent, name string) *es.Object {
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

func (ctor intrinsicTypedArrayConstructor) of(a *es.Agent, args []value.Value) value.Value {
	target := typedArrayCreateFromConstructor(a, ctor.constructor(a, "%TypedArray%.of"), value.Number(float64(len(args))))
	for k, v := range args {
		a.Safepoint()
		target.SetElement(a, k, v)
	}
	return target.Value()
}

func (ctor intrinsicTypedArrayConstructor) species(*es.Agent) value.Value { return ctor.this }

// Abstract Operations for TypedArray Objects (23.2.4).

// typedArrayCreateFromConstructor is TypedArrayCreateFromConstructor.
func typedArrayCreateFromConstructor(a *es.Agent, ctor *es.Object, args ...value.Value) typedArrayPrototype {
	result := es.Construct(a, ctor, args, nil)
	ta, ok := es.AsTypedArray(a, result)
	if !ok {
		a.ThrowTypeError(es.NotA("the result of the constructor", result, "a TypedArray"))
	}
	length := typedArrayPrototype{ta}.validateTypedArrayBounds(a)
	if len(args) == 1 && args[0].IsNumber() && float64(length) < args[0].Float() {
		a.ThrowTypeError("the TypedArray from the constructor is too short")
	}
	return typedArrayPrototype{ta}
}

func (ta typedArrayPrototype) typedArrayCreateSameType(a *es.Agent, length int) typedArrayPrototype {
	t := ta.ElementType()
	proto := a.Realm().Intrinsic(typedArrayConstructors[t].proto)
	return typedArrayPrototype{allocateTypedArray(a, proto, t, float64(length))}
}

func (ta typedArrayPrototype) typedArraySpeciesCreate(a *es.Agent, args ...value.Value) typedArrayPrototype {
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

// validateTypedArrayBounds is ValidateTypedArrayBounds, and returns the length.
func (ta typedArrayPrototype) validateTypedArrayBounds(a *es.Agent) int {
	length, ok := ta.Length()
	if !ok {
		a.ThrowTypeError("the ArrayBuffer of the TypedArray is detached or too small for it")
	}
	return length
}
