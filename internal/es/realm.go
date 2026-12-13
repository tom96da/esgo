// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/value"

// Intrinsic names an intrinsic object by its %name% in the specification. The library adds the rest as it grows.
type Intrinsic int

const (
	AggregateErrorPrototype Intrinsic = iota
	BigIntPrototype
	BooleanPrototype
	ErrorPrototype
	EvalErrorPrototype
	FunctionPrototype
	NumberPrototype
	ObjectPrototype
	Promise
	PromisePrototype
	RangeErrorPrototype
	ReferenceErrorPrototype
	StringPrototype
	SymbolPrototype
	SyntaxErrorPrototype
	ThrowTypeError
	TypeErrorPrototype
	URIErrorPrototype
	intrinsicCount
)

// Realm is a realm with its intrinsics and its global object.
type Realm struct {
	intrinsics [intrinsicCount]*Object
	global     *Object
}

//nolint:gochecknoglobals // A kind is a fixed table that every agent shares.
var objectPrototypeKind = &ObjectKind{Name: "Object", SetPrototypeOf: setImmutablePrototype}

// setImmutablePrototype is SetImmutablePrototype, which only accepts the current prototype.
func setImmutablePrototype(c *Agent, o, proto *Object) bool {
	return proto == o.GetPrototypeOf(c)
}

// NewRealm returns a realm with the intrinsics that the object model itself needs. The library installs their
// properties and adds the other intrinsics.
func NewRealm(c *Agent) *Realm {
	r := &Realm{}
	objectProto := &ordinary{}
	InitHeader(c, &objectProto.Object, nil, objectPrototypeKind)
	objectProto.slots = objectProto.inline[:0:inlineSlots]
	r.setPrototype(ObjectPrototype, &objectProto.Object)

	returnUndefined := &Code{CallN: func(*Agent, *Function, value.Value, []value.Value) value.Value {
		return value.Undefined()
	}}
	r.setPrototype(FunctionPrototype, &NewFunction(c, &objectProto.Object, returnUndefined, r).Object)

	errorProto := NewObject(c, &objectProto.Object)
	r.setPrototype(ErrorPrototype, errorProto)
	for _, i := range []Intrinsic{
		EvalErrorPrototype, RangeErrorPrototype, ReferenceErrorPrototype, SyntaxErrorPrototype,
		TypeErrorPrototype, URIErrorPrototype, AggregateErrorPrototype,
	} {
		r.setPrototype(i, NewObject(c, errorProto))
	}
	r.setPrototype(BooleanPrototype, newWrapper(c, &objectProto.Object, booleanKind, value.False()))
	r.setPrototype(NumberPrototype, newWrapper(c, &objectProto.Object, numberKind, value.Number(0)))
	r.setPrototype(StringPrototype, newStringObject(c, &objectProto.Object, value.Empty()))
	r.setPrototype(PromisePrototype, NewObject(c, &objectProto.Object))
	r.setPrototype(SymbolPrototype, NewObject(c, &objectProto.Object))
	r.setPrototype(BigIntPrototype, NewObject(c, &objectProto.Object))

	r.intrinsics[ThrowTypeError] = newThrowTypeError(c, r)
	r.global = NewObject(c, &objectProto.Object)
	return r
}

// newThrowTypeError returns %ThrowTypeError%, whose length and name are fixed and which is not extensible.
func newThrowTypeError(c *Agent, r *Realm) *Object {
	f := &NewNative(c, r, value.Empty().Value(), 0, throwTypeError).Object
	f.DefineOwnProperty(c, keyLength, PropertyDescriptor{Has: HasWritable | HasEnumerable | HasConfigurable})
	f.DefineOwnProperty(c, keyName, PropertyDescriptor{Has: HasWritable | HasEnumerable | HasConfigurable})
	f.PreventExtensions(c)
	return f
}

func throwTypeError(c *Agent, _ value.Value, _ []value.Value) value.Value {
	c.ThrowTypeError(`"caller", "callee" and "arguments" cannot be accessed` +
		" on strict functions and their arguments objects")
	return value.Undefined()
}

func (r *Realm) Intrinsic(i Intrinsic) *Object       { return r.intrinsics[i] }
func (r *Realm) SetIntrinsic(i Intrinsic, o *Object) { r.intrinsics[i] = o }
func (r *Realm) Global() *Object                     { return r.global }

func (r *Realm) setPrototype(i Intrinsic, o *Object) {
	o.MakePrototype()
	r.intrinsics[i] = o
}
