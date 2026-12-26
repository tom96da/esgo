// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/value"

// Intrinsic names an intrinsic object by its %name% in the specification, and a constructor by its name and
// Constructor, as a type of the package may have its name.
type Intrinsic int

const (
	NoIntrinsic Intrinsic = iota
	AggregateErrorConstructor
	AggregateErrorPrototype
	ArrayConstructor
	ArrayBufferConstructor
	ArrayBufferPrototype
	ArrayIteratorPrototype
	ArrayPrototype
	ArrayPrototypeToString
	ArrayPrototypeValues
	AsyncFromSyncIteratorPrototype
	AsyncFunctionConstructor
	AsyncFunctionPrototype
	AsyncGeneratorFunctionConstructor
	AsyncGeneratorFunctionPrototype
	AsyncGeneratorPrototype
	AsyncIteratorPrototype
	BigIntConstructor
	BigIntPrototype
	BigInt64ArrayConstructor
	BigInt64ArrayPrototype
	BigUint64ArrayConstructor
	BigUint64ArrayPrototype
	BooleanConstructor
	BooleanPrototype
	DataViewConstructor
	DataViewPrototype
	DateConstructor
	DatePrototype
	DecodeURI
	DecodeURIComponent
	EncodeURI
	EncodeURIComponent
	ErrorConstructor
	ErrorPrototype
	Escape
	Eval
	EvalErrorConstructor
	EvalErrorPrototype
	Float16ArrayConstructor
	Float16ArrayPrototype
	Float32ArrayConstructor
	Float32ArrayPrototype
	Float64ArrayConstructor
	Float64ArrayPrototype
	FunctionConstructor
	FunctionPrototype
	FunctionPrototypeHasInstance
	GeneratorFunctionConstructor
	GeneratorFunctionPrototype
	GeneratorPrototype
	Int8ArrayConstructor
	Int8ArrayPrototype
	Int16ArrayConstructor
	Int16ArrayPrototype
	Int32ArrayConstructor
	Int32ArrayPrototype
	IsFinite
	IsNaN
	IteratorConstructor
	IteratorHelperPrototype
	IteratorPrototype
	JSON
	MapConstructor
	MapIteratorPrototype
	MapPrototype
	Math
	NumberConstructor
	NumberPrototype
	ObjectConstructor
	ObjectPrototype
	ParseFloat
	ParseInt
	PromiseConstructor
	PromisePrototype
	ProxyConstructor
	RangeErrorConstructor
	RangeErrorPrototype
	ReferenceErrorConstructor
	ReferenceErrorPrototype
	Reflect
	RegExpConstructor
	RegExpPrototype
	RegExpPrototypeExec
	RegExpStringIteratorPrototype
	SetConstructor
	SetIteratorPrototype
	SetPrototype
	StringConstructor
	StringIteratorPrototype
	StringPrototype
	SuppressedErrorConstructor
	SuppressedErrorPrototype
	SymbolConstructor
	SymbolPrototype
	SyntaxErrorConstructor
	SyntaxErrorPrototype
	ThrowTypeError
	TypedArrayConstructor
	TypedArrayPrototype
	TypeErrorConstructor
	TypeErrorPrototype
	Uint8ArrayConstructor
	Uint8ArrayPrototype
	Uint8ClampedArrayConstructor
	Uint8ClampedArrayPrototype
	Uint16ArrayConstructor
	Uint16ArrayPrototype
	Uint32ArrayConstructor
	Uint32ArrayPrototype
	Unescape
	URIErrorConstructor
	URIErrorPrototype
	WeakMapConstructor
	WeakMapPrototype
	WeakSetConstructor
	WeakSetPrototype
	WrapForValidIteratorPrototype
	intrinsicCount
)

// NullProto stands for the [[Prototype]] null in a definition.
const NullProto Intrinsic = -1

// Realm is a realm with its intrinsics and its global object. It also stands in for the Global Environment Record of
// the realm, whose methods it has.
type Realm struct {
	agentSignifier *Agent
	intrinsics     [intrinsicCount]*Object
	globalObject   *Object
	lexical        map[*value.Atom]*GlobalLexical // The declarative record of the global environment.
	// The shape of the built-in functions, with their length and name.
	builtinShape *Shape
	hostDefined  any
}

// HostDefined is the [[HostDefined]] field of a realm, which holds one datum of any type T.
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
func setImmutablePrototype(a *Agent, o, proto *Object) bool {
	return proto == o.GetPrototypeOf(a)
}

// NewRealm returns a realm with a global object and only the intrinsics that no other object can be made without.
func NewRealm(a *Agent) *Realm {
	r := &Realm{agentSignifier: a}
	objectProto := &ordinary{}
	InitHeader(a, &objectProto.Object, nil, objectPrototypeKind)
	objectProto.slots = objectProto.inline[:0:inlineSlots]
	objectProto.MakePrototype()
	r.SetIntrinsic(ObjectPrototype, &objectProto.Object)

	returnUndefined := &Code{CallN: func(*Agent, *Function, value.Value, []value.Value) value.Value {
		return value.Undefined()
	}}
	functionProto := &NewFunction(a, &objectProto.Object, returnUndefined, r).Object
	functionProto.MakePrototype()
	r.SetIntrinsic(FunctionPrototype, functionProto)

	throwTypeErrorBuiltin.Create(a, r)
	r.globalObject = OrdinaryObjectCreate(a, &objectProto.Object)
	return r
}

// throwTypeErrorFunction is the receiver of %ThrowTypeError%, which has no state.
type throwTypeErrorFunction struct{}

//nolint:gochecknoglobals // a definition, which every realm makes its function of
var throwTypeErrorBuiltin = BuiltinFunction[throwTypeErrorFunction]{
	Intrinsic: ThrowTypeError, Method: throwTypeErrorFunction.call, Fixed: true,
}

func (throwTypeErrorFunction) call(a *Agent, _ []value.Value) value.Value {
	a.ThrowTypeError(`"caller", "callee" and "arguments" cannot be accessed` +
		" on strict functions and their arguments objects")
	return value.Undefined()
}

func (r *Realm) AgentSignifier() *Agent              { return r.agentSignifier }
func (r *Realm) Intrinsic(i Intrinsic) *Object       { return r.intrinsics[i] }
func (r *Realm) SetIntrinsic(i Intrinsic, o *Object) { r.intrinsics[i] = o }
func (r *Realm) GlobalObject() *Object               { return r.globalObject }
