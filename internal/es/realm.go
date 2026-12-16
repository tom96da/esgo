// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/value"

// Intrinsic names an intrinsic object by its %name% in the specification, and a constructor by its name and
// Constructor, as a type of the package may have its name.
type Intrinsic int

const (
	NoIntrinsic Intrinsic = iota
	AggregateErrorPrototype
	ArrayConstructor
	ArrayIteratorPrototype
	ArrayPrototype
	ArrayPrototypeValues
	AsyncFromSyncIteratorPrototype
	AsyncFunctionPrototype
	AsyncGeneratorFunctionPrototype
	AsyncGeneratorPrototype
	AsyncIteratorPrototype
	BigIntPrototype
	BooleanConstructor
	BooleanPrototype
	DateConstructor
	DatePrototype
	ErrorConstructor
	ErrorPrototype
	Eval
	EvalErrorConstructor
	EvalErrorPrototype
	FunctionConstructor
	FunctionPrototype
	GeneratorFunctionPrototype
	GeneratorPrototype
	IsNaN
	IteratorPrototype
	MapConstructor
	MapIteratorPrototype
	MapPrototype
	Math
	NumberConstructor
	NumberPrototype
	ObjectConstructor
	ObjectPrototype
	PromiseConstructor
	PromisePrototype
	RangeErrorConstructor
	RangeErrorPrototype
	ReferenceErrorConstructor
	ReferenceErrorPrototype
	Reflect
	RegExpConstructor
	StringConstructor
	StringIteratorPrototype
	StringPrototype
	SuppressedErrorPrototype
	SymbolConstructor
	SymbolPrototype
	SyntaxErrorConstructor
	SyntaxErrorPrototype
	ThrowTypeError
	TypeErrorConstructor
	TypeErrorPrototype
	URIErrorConstructor
	URIErrorPrototype
	intrinsicCount
)

// NullProto stands for the [[Prototype]] null in a definition.
const NullProto Intrinsic = -1

// Realm is a realm with its intrinsics and its global object. It also stands in for the Global Environment Record of
// the realm, whose methods it has.
type Realm struct {
	intrinsics [intrinsicCount]*Object
	global     *Object
	lexical    map[*value.Atom]*GlobalLexical // The declarative record of the global environment.
	// The shape of the built-in functions, with their length and name.
	builtinShape *Shape
	hostDefined  any
}

// HostDefined is the [[HostDefined]] field of the realms of a host, which keeps a T with each.
type HostDefined[T any] struct{}

func (HostDefined[T]) Set(r *Realm, data *T) { r.hostDefined = data }

// Of returns what the host keeps with r, and nil when it keeps nothing.
func (HostDefined[T]) Of(r *Realm) *T {
	data, _ := r.hostDefined.(*T)
	return data
}

//nolint:gochecknoglobals // a kind is a fixed table that every agent shares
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

	r.setPrototype(PromisePrototype, NewObject(c, &objectProto.Object))
	r.setPrototype(BigIntPrototype, NewObject(c, &objectProto.Object))
	newIterationPrototypes(c, r)

	throwTypeErrorBuiltin.Create(c, r)
	r.global = NewObject(c, &objectProto.Object)
	return r
}

// throwTypeErrorFunction is the receiver of %ThrowTypeError%, which has no state.
type throwTypeErrorFunction struct{}

//nolint:gochecknoglobals // a definition, which every realm makes its function of
var throwTypeErrorBuiltin = BuiltinFunction[throwTypeErrorFunction]{
	Intrinsic: ThrowTypeError, Method: throwTypeErrorFunction.call, Fixed: true,
}

func (throwTypeErrorFunction) call(c *Agent, _ []value.Value) value.Value {
	c.ThrowTypeError(`"caller", "callee" and "arguments" cannot be accessed` +
		" on strict functions and their arguments objects")
	return value.Undefined()
}

func (r *Realm) Intrinsic(i Intrinsic) *Object       { return r.intrinsics[i] }
func (r *Realm) SetIntrinsic(i Intrinsic, o *Object) { r.intrinsics[i] = o }
func (r *Realm) Global() *Object                     { return r.global }

// newIterationPrototypes makes the prototypes that arrays, iterators, generators and async functions need. The
// library adds their methods.
func newIterationPrototypes(c *Agent, r *Realm) {
	objectProto, functionProto := r.Intrinsic(ObjectPrototype), r.Intrinsic(FunctionPrototype)
	r.setPrototype(IteratorPrototype, NewObject(c, objectProto))
	r.setPrototype(AsyncIteratorPrototype, NewObject(c, objectProto))
	r.setPrototype(GeneratorPrototype, NewObject(c, r.Intrinsic(IteratorPrototype)))
	r.setPrototype(AsyncGeneratorPrototype, NewObject(c, r.Intrinsic(AsyncIteratorPrototype)))
	r.setPrototype(GeneratorFunctionPrototype, NewObject(c, functionProto))
	r.setPrototype(AsyncGeneratorFunctionPrototype, NewObject(c, functionProto))
	r.setPrototype(AsyncFunctionPrototype, NewObject(c, functionProto))
	asyncFromSyncIteratorPrototypeBuiltin.Create(c, r)
}

func (r *Realm) setPrototype(i Intrinsic, o *Object) {
	o.MakePrototype()
	r.intrinsics[i] = o
}
